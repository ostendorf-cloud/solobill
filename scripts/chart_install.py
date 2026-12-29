# SPDX-License-Identifier: Elastic-2.0
"""Installs the chart into a throwaway k3s cluster with the images built from the branch.

The cluster is k3s in one container. It is k3s and not kind on purpose: k3s enforces NetworkPolicy
with kube-router, the controller of production, and a new pod waits about two seconds before
kube-router lets it through a policy. The default network of kind (kindnet) enforces no policy at
all, so a start-up that fails in that gap passes on kind and fails in production.

The check loads the images that the task built and starts a PostgreSQL and the sign-in stub from
`ci/backing-fixture.yaml`. PostgreSQL runs in a namespace of its own behind a NetworkPolicy that
admits only the namespace of the chart, and the check proves that a pod of a third namespace is
blocked. PostgreSQL starts with its superuser and nothing else: the check creates the two roles and
the database with the statements of the documentation and passwords it makes up. Then it creates
the four Secrets and installs the chart with the NetworkPolicy, the landing page, the documentation
site, all four Ingresses and two API pods.
The install runs with `--wait`, `--wait-for-jobs` and `--rollback-on-failure`, so a failed
migration fails it. The check proves that a pod of the namespace of the chart reaches the API and a
pod of another namespace does not, runs `helm test`, loads the probes of the API, the settings
of the web app, the imprint of the landing page and a page of the documentation through the
Services, starts a sign-in, and upgrades twice, with a changed log level
and with the container hardening switched off. `helm test` runs after each upgrade. A test that did
not run, or did not pass, fails the check. The cluster is deleted at the end, also after a failure.
A failure prints the pods, the events and the logs.

No printed command holds a password: the Secrets and the statements go to standard input.

Usage:
    python scripts/chart_install.py "<compose command>"

The container engine is the first word of the Compose command.
"""

from __future__ import annotations

import base64
import json
import os
import platform
import re
import secrets
import shlex
import socket
import subprocess
import sys
import tempfile
import time
from collections.abc import Callable, Sequence
from dataclasses import dataclass
from pathlib import Path

from compose_images import postgres_image

ROOT = Path(__file__).resolve().parent.parent
CHART = ROOT / "charts" / "solobill"
NAMESPACE = "solobill"
# The database has a namespace of its own, behind a policy.
DATABASE_NAMESPACE = "solobill-db"
RELEASE = "solobill"
API = f"{RELEASE}-api"
APP = f"{RELEASE}-app"
LANDING = f"{RELEASE}-landing"
DOCS = f"{RELEASE}-docs"
DATABASE_HOST = f"postgres.{DATABASE_NAMESPACE}"
# The page of the documentation with the statements an operator runs.
ROLES_PAGE = ROOT / "docs" / "05.operations" / "1.database-roles.md"
# The placeholders of those statements.
OWNER_PLACEHOLDER, APP_PLACEHOLDER = "'change-me'", "'change-me-too'"
# The cluster image, by tag and digest. The tag is the Kubernetes version of `kubectl` in mise.toml.
K3S_IMAGE = (
    "rancher/k3s:v1.37.4-k3s1@sha256:"
    "df13d70f3ae9f8b4fc60516ef6c78d6f7da7367e41016611ed9a7f2e9b804f9a"
)
# Compose builds these images. The engines name them differently (Podman adds localhost/), so the
# check tags each as localhost/<name>:local and loads that name into the cluster.
BUILT_IMAGES = (
    "solobill-api:local",
    "solobill-app:local",
    "solobill-landing:local",
    "solobill-docs:local",
    "solobill-oidc-stub:local",
)
IMAGE, APP_IMAGE, LANDING_IMAGE, DOCS_IMAGE, STUB_IMAGE = (
    f"localhost/{built}" for built in BUILT_IMAGES
)
# Tag the Compose image locally so the backing fixture can use it without a registry.
POSTGRES_IMAGE = "localhost/solobill-ci-postgres:local"
CURL_SOURCE = (
    "docker.io/curlimages/curl:8.24.0@sha256:"
    "7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c"
)
CURL_IMAGE = "localhost/solobill-ci-curl:local"
# The public address of the API in this installation. The server answers requests for its host only.
PUBLIC_HOST = "localhost:3000"
APP_URL = "http://localhost:3000"
IMPRINT_URL = "https://example.com/imprint"
PRIVACY_URL = "https://example.com/privacy"
# An invented operator of the landing page. Its imprint shows the name.
OPERATOR = {
    "name": "Erika Beispiel",
    "street": "Beispielweg 1",
    "postalCode": "12345",
    "city": "Beispielstadt",
    "email": "mail@example.com",
}

Runner = Callable[[Sequence[str], str | None], int]
Capture = Callable[[Sequence[str]], tuple[int, str]]
Writer = Callable[[str, str], None]


@dataclass(frozen=True)
class Step:
    """One command. With expect the output of the command must equal it, with contains it must
    hold it. With blocked the command must fail. With retries a failing command runs again after
    a pause. With write_to the output goes to that file, after the text of replace (old, new) is
    swapped. The text of stdin goes to the command and is never printed."""

    label: str
    command: list[str]
    expect: str | None = None
    contains: str | None = None
    blocked: bool = False
    retries: int = 0
    write_to: str | None = None
    replace: tuple[str, str] | None = None
    stdin: str | None = None


# The Service, the path below it and the text the answer must hold.
ADDRESSES = (
    (API, "/healthz", "ok"),
    (API, "/readyz", "ready"),
    (APP, "/config.json", IMPRINT_URL),
    (APP, "/config.json", PRIVACY_URL),
    (LANDING, "/de-DE/imprint/", OPERATOR["name"]),
    # The root of the documentation only redirects, so the check loads the first page.
    (DOCS, "/getting-started/run-solobill/", IMPRINT_URL),
)


@dataclass(frozen=True)
class Passwords:
    """The made up passwords of one run."""

    superuser: str
    owner: str
    app: str

    @staticmethod
    def make() -> Passwords:
        return Passwords(secrets.token_hex(16), secrets.token_hex(16), secrets.token_hex(16))


def database_url(role: str, password: str) -> str:
    return f"postgres://{role}:{password}@{DATABASE_HOST}:5432/solobill?sslmode=disable"


def role_statements(page: str, passwords: Passwords) -> str:
    """The SQL block of the documentation page, with the placeholders replaced."""
    blocks = re.findall(r"^```sql\n(.*?)^```", page, re.M | re.S)
    if len(blocks) != 1:
        raise ValueError(f"the page of the database roles has {len(blocks)} SQL blocks, not one")
    sql: str = blocks[0]
    for placeholder, password in (
        (OWNER_PLACEHOLDER, passwords.owner),
        (APP_PLACEHOLDER, passwords.app),
    ):
        if sql.count(placeholder) != 1:
            raise ValueError(f"the statements do not hold {placeholder} once")
        sql = sql.replace(placeholder, f"'{password}'")
    return sql


def secret_manifest(namespace: str, name: str, data: dict[str, str]) -> str:
    return json.dumps(
        {
            "apiVersion": "v1",
            "kind": "Secret",
            "metadata": {"name": name, "namespace": namespace},
            "stringData": data,
        }
    )


def engine_of(compose: str) -> str:
    """Returns the container engine, the first word of the Compose command."""
    return shlex.split(compose)[0]


def save_command(engine: str, image: str, archive: str, machine: str) -> list[str]:
    """Saves one image to an archive. Docker saves only the platform of the cluster: an image
    pulled by digest has no content for the other platforms, and the import would fail."""
    command = [engine, "save", "--output", archive]
    if engine == "docker":
        arch = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64", "aarch64": "arm64"}.get(
            machine.lower(), machine
        )
        command += ["--platform", f"linux/{arch}"]
    return [*command, image]


def cluster_name(pid: int) -> str:
    return f"{RELEASE}-chart-{pid}"


def free_port() -> int:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def install_arguments() -> list[str]:
    """The values that point the chart at the local images, and switch on what production has: the
    NetworkPolicy, which admits the pods of the own namespace only, the landing page, the
    documentation site, all four Ingresses and two API pods."""
    values = {
        "api.imageRepository": IMAGE.rsplit(":", 1)[0],
        "api.imageTag": "local",
        "api.imagePullPolicy": "Never",
        "app.imageRepository": APP_IMAGE.rsplit(":", 1)[0],
        "app.imageTag": "local",
        "app.imagePullPolicy": "Never",
        "api.replicaCount": "2",
        "networkPolicyEnabled": "true",
        "api.ingressEnabled": "true",
        "app.ingressEnabled": "true",
        "app.host": "app.example.test",
        # The stub has no TLS, which the server accepts with a public address on loopback only.
        "api.extraEnv[0].name": "SOLOBILL_OIDC_PLAIN_HTTP",
        "app.publicUrl": APP_URL,
        "app.imprintUrl": IMPRINT_URL,
        "app.privacyUrl": PRIVACY_URL,
        "landing.enabled": "true",
        "landing.imageRepository": LANDING_IMAGE.rsplit(":", 1)[0],
        "landing.imageTag": "local",
        "landing.imagePullPolicy": "Never",
        "landing.ingressEnabled": "true",
        "landing.host": "www.example.test",
        "docs.enabled": "true",
        "docs.imageRepository": DOCS_IMAGE.rsplit(":", 1)[0],
        "docs.imageTag": "local",
        "docs.imagePullPolicy": "Never",
        "docs.ingressEnabled": "true",
        "docs.host": "docs.example.test",
        "docs.imprintUrl": IMPRINT_URL,
        "docs.privacyUrl": PRIVACY_URL,
        "api.oidcIssuer": "https://oidc-stub:8090",
        "api.oidcClientId": "solobill-local",
        "api.allowedEmails[0]": "user@example.com",
        "api.databaseUrlSecretName": "solobill-database",
        "migrate.databaseUrlSecretName": "solobill-database-owner",
        "api.oidcClientSecretName": "solobill-oidc",
        "api.accountKeysSecretName": "solobill-accounts",
    }
    arguments: list[str] = ["--set-string", "api.extraEnv[0].value=true"]
    for key, value in values.items():
        arguments += ["--set", f"{key}={value}"]
    # As text: the schema refuses a postal code that is a number.
    for key, value in OPERATOR.items():
        arguments += ["--set-string", f"landing.operator.{key}={value}"]
    # A pod selector without a namespace selector means the namespace of the policy.
    return [*arguments, "--set-json", 'networkPolicyIngressFrom=[{"podSelector":{}}]']


def hardening_off_arguments() -> list[str]:
    """The hardening of every component off, with contexts of the operator."""
    arguments: list[str] = []
    for component in ("api", "app", "landing", "docs"):
        arguments += [
            "--set",
            f"{component}.hardeningEnabled=false",
            "--set-json",
            f'{component}.podSecurityContext={{"runAsNonRoot":true,"runAsUser":65532}}',
            "--set-json",
            f'{component}.securityContext={{"readOnlyRootFilesystem":true}}',
        ]
    return arguments


def cluster_command(engine: str, name: str, port: int) -> list[str]:
    """Starts k3s. Traefik, the load balancer and the metrics server are off: the check needs none
    of them. The network policy controller, the storage class and the DNS stay on."""
    return [
        engine, "run", "--detach", "--name", name, "--privileged",
        "--tmpfs", "/run", "--tmpfs", "/var/run",
        "--publish", f"127.0.0.1:{port}:6443",
        K3S_IMAGE, "server",
        "--disable=traefik", "--disable=servicelb", "--disable=metrics-server",
        "--tls-san=127.0.0.1", "--write-kubeconfig-mode=644",
    ]  # fmt: skip


def probe_command(kubeconfig: str, name: str, namespace: str) -> list[str]:
    """A pod that runs the health check of the image against the Service and ends with its exit
    code. It runs in `namespace`, so the policy sees the namespace it comes from."""
    return [
        "kubectl", "--kubeconfig", kubeconfig, "run", name, "--namespace", namespace,
        "--rm", "--stdin", "--restart=Never", "--image", IMAGE, "--image-pull-policy=Never",
        "--env", f"SOLOBILL_LISTEN_ADDR={API}.{NAMESPACE}:8080",
        # A new pod waits a moment before the policy lets it through, so the check tries again.
        "--env", "SOLOBILL_HEALTHCHECK_WAIT=20s", "--", "healthcheck",
    ]  # fmt: skip


def image_steps(engine: str, name: str, archive_dir: str, image: str) -> list[Step]:
    """Loads one image of the host into the cluster."""
    file = image.split("/")[-1].split(":")[0] + ".tar"
    archive = str(Path(archive_dir) / file)
    return [
        Step(f"save {image}", save_command(engine, image, archive, platform.machine())),
        Step(f"copy {image}", [engine, "cp", archive, f"{name}:/tmp/{file}"]),
        Step(
            f"import {image}",
            [engine, "exec", name, "ctr", "--namespace", "k8s.io", "images", "import",
             f"/tmp/{file}"],
        ),
    ]  # fmt: skip


def database_probe_command(kubeconfig: str, name: str, namespace: str) -> list[str]:
    """A pod that asks PostgreSQL whether it is ready, for the same bounded time wherever it
    runs."""
    script = (
        "for i in $(seq 10); do "
        f"pg_isready -h {DATABASE_HOST} -t 2 && exit 0; sleep 1; done; exit 1"
    )
    return [
        "kubectl", "--kubeconfig", kubeconfig, "run", name, "--namespace", namespace,
        "--rm", "--stdin", "--restart=Never", "--image", POSTGRES_IMAGE,
        "--image-pull-policy=Never", "--command", "--", "sh", "-c", script,
    ]  # fmt: skip


def setup_steps(
    engine: str, name: str, archive_dir: str, port: int, passwords: Passwords, source: str
) -> list[Step]:
    """The cluster, the images, the namespaces, the database with its roles, the stub and the
    Secrets."""
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    kubectl = ["kubectl", "--kubeconfig", kubeconfig]
    database = [*kubectl, "--namespace", DATABASE_NAMESPACE]
    apply = [*kubectl, "apply", "--filename", "-"]
    images: list[Step] = [
        *(
            Step(f"tag localhost/{built}", [engine, "tag", built, f"localhost/{built}"])
            for built in BUILT_IMAGES
        ),
        Step("pull the database", [engine, "pull", source]),
        Step("tag the database", [engine, "tag", source, POSTGRES_IMAGE]),
        Step("pull curl", [engine, "pull", CURL_SOURCE]),
        Step("tag curl", [engine, "tag", CURL_SOURCE, CURL_IMAGE]),
    ]
    for image in (
        IMAGE,
        APP_IMAGE,
        LANDING_IMAGE,
        DOCS_IMAGE,
        STUB_IMAGE,
        POSTGRES_IMAGE,
        CURL_IMAGE,
    ):
        images += image_steps(engine, name, archive_dir, image)
    chart_secrets = {
        "solobill-database": {"url": database_url("solobill_app", passwords.app)},
        "solobill-database-owner": {"url": database_url("solobill_owner", passwords.owner)},
        # The secret of the client that the stub knows.
        "solobill-oidc": {"clientSecret": "solobill-local-secret"},
        "solobill-accounts": {
            "keys": f"1:{base64.b64encode(secrets.token_bytes(32)).decode()}",
        },
    }
    return [
        Step("start the cluster", cluster_command(engine, name, port)),
        Step(
            "read the kubeconfig",
            [engine, "exec", name, "cat", "/etc/rancher/k3s/k3s.yaml"],
            retries=60,
            write_to=kubeconfig,
            replace=("https://127.0.0.1:6443", f"https://127.0.0.1:{port}"),
        ),
        Step(
            "wait for the node",
            [*kubectl, "wait", "--for=condition=Ready", "node", "--all", "--timeout=10s"],
            retries=30,
        ),
        *images,
        *(
            Step(f"create the namespace {namespace}", [*kubectl, "create", "namespace", namespace])
            for namespace in (NAMESPACE, DATABASE_NAMESPACE)
        ),
        Step(
            "create the Secret of the superuser",
            apply,
            stdin=secret_manifest(
                DATABASE_NAMESPACE, "postgres-superuser", {"password": passwords.superuser}
            ),
        ),
        Step(
            "start the database and the stub",
            [*kubectl, "apply", "--filename", str(CHART / "ci" / "backing-fixture.yaml")],
        ),
        Step(
            "wait for the database",
            [*database, "wait", "--for=condition=Ready", "pod/postgres", "--timeout=180s"],
        ),
        Step(
            "wait for the stub",
            [*kubectl, "--namespace", NAMESPACE, "wait", "--for=condition=Ready", "pod/oidc-stub",
             "--timeout=180s"],
        ),
        Step(
            "create the roles and the database",
            [*database, "exec", "--stdin", "postgres", "--", "psql", "--username", "postgres",
             "--set", "ON_ERROR_STOP=1", "--set", "VERBOSITY=terse"],
            stdin=role_statements(ROLES_PAGE.read_text(encoding="utf-8"), passwords),
        ),
        Step(
            "reach the database from the namespace of the chart",
            database_probe_command(kubeconfig, "database-allowed", NAMESPACE),
        ),
        Step(
            "see the policy block the database from another namespace",
            database_probe_command(kubeconfig, "database-blocked", "default"),
            blocked=True,
        ),
        *(
            Step(f"create the Secret {secret}", apply,
                 stdin=secret_manifest(NAMESPACE, secret, data))
            for secret, data in chart_secrets.items()
        ),
    ]  # fmt: skip


def sign_in_step(kubeconfig: str) -> Step:
    """Starts a sign-in from a pod of the namespace. The API answers with the address of the
    stub only when it could read the configuration of the provider."""
    return Step(
        "start a sign-in",
        [
            "kubectl", "--kubeconfig", kubeconfig, "run", "sign-in", "--namespace", NAMESPACE,
            "--rm", "--stdin", "--restart=Never", "--image", CURL_IMAGE,
            "--image-pull-policy=Never", "--command", "--", "curl", "--silent", "--show-error",
            "--retry", "10", "--retry-all-errors", "--fail", "--header", f"Host: {PUBLIC_HOST}",
            "--header", f"Origin: {APP_URL}", "--json", '{"provider":"oidc"}',
            f"http://{API}:8080/v1/sessions/oidc/start",
        ],
        contains="https://oidc-stub.test/authorize",
    )  # fmt: skip


def address_steps(kubeconfig: str) -> list[Step]:
    """Loads the probes, the settings of the web app and the pages of the two sites through the
    Services."""
    steps_: list[Step] = []
    for service, path, text in ADDRESSES:
        raw = f"/api/v1/namespaces/{NAMESPACE}/services/{service}:http/proxy{path}"
        steps_.append(
            Step(
                f"load {path}",
                ["kubectl", "--kubeconfig", kubeconfig, "get", "--raw", raw],
                contains=text,
                retries=15,
            )
        )
    return steps_


def policy_steps(kubeconfig: str) -> list[Step]:
    """A pod of the own namespace reaches the API, a pod of another namespace does not. The second
    step alone would pass with a broken image, so the first one is its control."""
    return [
        Step(
            "reach the API from a pod of its namespace",
            probe_command(kubeconfig, "policy-allowed", NAMESPACE),
            retries=10,
        ),
        Step(
            "see the policy block a pod of another namespace",
            probe_command(kubeconfig, "policy-blocked", "default"),
            blocked=True,
        ),
    ]


def helm_steps(kubeconfig: str) -> list[Step]:
    """Install, the policy proof, then two upgrades, each followed by the chart tests and a look
    at their pod."""
    kubectl = ["kubectl", "--kubeconfig", kubeconfig, "--namespace", NAMESPACE]
    base = ["--kubeconfig", kubeconfig, "--namespace", NAMESPACE]
    wait = ["--wait", "--wait-for-jobs", "--rollback-on-failure", "--timeout", "5m"]
    chart_test = ["helm", "test", RELEASE, *base, "--timeout", "3m", "--logs"]
    # The pod of the test hook stays after a pass, so a test that never ran is noticed.
    test_pod = [
        *kubectl,
        "get",
        "pods",
        "--selector",
        "app.kubernetes.io/component=test",
        "--output",
        "jsonpath={.items[*].status.phase}",
    ]
    upgrade = ["helm", "upgrade", RELEASE, str(CHART), *base, *wait, "--reuse-values"]
    return [
        Step(
            "install the chart",
            ["helm", "install", RELEASE, str(CHART), *base, *wait] + install_arguments(),
        ),
        *policy_steps(kubeconfig),
        Step("run the chart tests", chart_test),
        Step("see the chart test pod pass", test_pod, "Succeeded"),
        *address_steps(kubeconfig),
        sign_in_step(kubeconfig),
        Step("upgrade with a changed log level", [*upgrade, "--set", "api.logLevel=debug"]),
        Step("run the chart tests after the upgrade", chart_test),
        Step("see the chart test pod pass after the upgrade", test_pod, "Succeeded"),
        Step(
            "upgrade with the hardening switched off",
            [*upgrade, *hardening_off_arguments()],
        ),
        Step("run the chart tests with the hardening off", chart_test),
        Step("see the chart test pod pass with the hardening off", test_pod, "Succeeded"),
    ]


def steps(
    engine: str, name: str, archive_dir: str, port: int, passwords: Passwords, source: str
) -> list[Step]:
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    return [
        *setup_steps(engine, name, archive_dir, port, passwords, source),
        *helm_steps(kubeconfig),
    ]


def diagnose_commands(engine: str, name: str, archive_dir: str) -> list[list[str]]:
    """What a person needs after a failure: the pods, the events, the description of the pods and
    the logs of the migration Job, the workloads and the database."""
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    kubectl = ["kubectl", "--kubeconfig", kubeconfig]
    mine = [*kubectl, "--namespace", NAMESPACE]
    logs = ["--prefix", "--all-containers", "--ignore-errors", "--tail=50"]
    return [
        [*kubectl, "get", "pods,networkpolicies", "--all-namespaces", "--output", "wide"],
        [*kubectl, "get", "events", "--all-namespaces", "--sort-by", ".lastTimestamp"],
        *(
            [*mine, "logs", "--selector", f"app.kubernetes.io/component={component}", *logs]
            for component in ("migrate", "api", "app", "landing", "docs", "test")
        ),
        [*kubectl, "--namespace", DATABASE_NAMESPACE, "logs", "postgres", "--tail=50"],
        [*mine, "describe", "pods"],
        ["helm", "history", RELEASE, "--kubeconfig", kubeconfig, "--namespace", NAMESPACE],
        [engine, "logs", "--tail", "40", name],
    ]  # fmt: skip


def run_step(
    step: Step,
    run: Runner,
    capture: Capture,
    write: Writer,
    pause: Callable[[float], None],
) -> bool:
    """Runs one step, again after a pause when it has retries. Returns whether it passed."""
    attempts = step.retries + 1
    ok = False
    for attempt in range(attempts):
        if attempt:
            pause(2)
        last = attempt == attempts - 1
        if step.write_to is not None:
            code, output = capture(step.command)
            ok = code == 0 and output != ""
            if ok:
                text = output
                if step.replace is not None:
                    text = text.replace(*step.replace)
                write(step.write_to, text)
        elif step.blocked:
            ok = run(step.command, step.stdin) != 0
            if ok is False and last:
                print(
                    "chart_install: the command succeeded, it should have failed", file=sys.stderr
                )
        elif step.contains is not None:
            code, output = capture(step.command)
            ok = code == 0 and step.contains in output
            if not ok and last:
                print(f"chart_install: {step.contains!r} is not in the answer", file=sys.stderr)
        elif step.expect is None:
            ok = run(step.command, step.stdin) == 0
        else:
            code, output = capture(step.command)
            ok = code == 0 and output.strip() == step.expect
            if not ok and last:
                print(
                    f"chart_install: expected {step.expect!r}, got {output.strip()!r}",
                    file=sys.stderr,
                )
        if ok:
            break
    return ok


def run_install(
    engine: str,
    name: str,
    archive_dir: str,
    port: int,
    run: Runner,
    capture: Capture,
    write: Writer,
    source: str,
    pause: Callable[[float], None] = time.sleep,
    passwords: Passwords | None = None,
) -> int:
    """Runs the plan and always deletes the cluster. Returns the exit code."""
    try:
        for step in steps(engine, name, archive_dir, port, passwords or Passwords.make(), source):
            if not run_step(step, run, capture, write, pause):
                print(f"chart_install: failed to {step.label}", file=sys.stderr)
                for diagnose in diagnose_commands(engine, name, archive_dir):
                    print("== diagnosis:", " ".join(diagnose), flush=True)
                    run(diagnose, None)
                return 1
        print("chart_install: the chart installed, upgraded twice and its tests passed")
        return 0
    finally:
        run([engine, "rm", "--force", "--volumes", name], None)


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: chart_install.py <compose command>", file=sys.stderr)
        return 2
    try:
        source = postgres_image(ROOT / "compose.yaml")
    except ValueError as error:
        print(error, file=sys.stderr)
        return 1
    engine = engine_of(argv[1])

    def run(command: Sequence[str], stdin: str | None) -> int:
        print("+", " ".join(command), flush=True)
        return subprocess.run(list(command), check=False, input=stdin, text=True).returncode  # noqa: S603

    def capture(command: Sequence[str]) -> tuple[int, str]:
        result = subprocess.run(  # noqa: S603
            list(command), check=False, capture_output=True, text=True
        )
        return result.returncode, result.stdout

    def write(path: str, text: str) -> None:
        Path(path).write_text(text, encoding="utf-8")

    with tempfile.TemporaryDirectory() as archive_dir:
        return run_install(
            engine, cluster_name(os.getpid()), archive_dir, free_port(), run, capture, write, source
        )


if __name__ == "__main__":
    sys.exit(main(sys.argv))
