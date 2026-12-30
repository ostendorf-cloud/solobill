# SPDX-License-Identifier: Elastic-2.0
"""Builds the API image and runs it as hardened as a user can.

The check fails when the image has a shell, runs as root, lacks a label, does not start with a
read-only file system and all capabilities dropped, does not answer its health check, or does not
stop with exit code 0 on SIGTERM. The server needs a database, so the check starts a PostgreSQL in
a network of its own, migrates it with the image and then runs the server with its ports published
on the loopback address. It reads real answers: the probes, that the API refuses a request without
a sign-in, the metrics and the request ID header. The server also refuses to start without the Typst
of the image, or with a database role that owns tables.

The image is built from the root of the repository with the Containerfile that ships.

Usage:
    python scripts/image_run.py "<compose command>"
    python scripts/image_run.py --compose-smoke "docker compose"
    python scripts/image_run.py --sign-in "<compose command>" [--reuse]

Only the API check takes the first word as the engine. The smoke check runs the full stack.
"""

from __future__ import annotations

import json
import os
import shlex
import signal
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
import uuid
from collections.abc import Callable, Mapping, Sequence
from pathlib import Path

from compose_images import postgres_image

ROOT = Path(__file__).resolve().parent.parent
PROGRAM = "solobill"
IMAGE = f"localhost/{PROGRAM}-api:check"
HTTP_PORT = 8080
METRICS_PORT = 9090
REQUIRED_LABELS = (
    "org.opencontainers.image.title",
    "org.opencontainers.image.source",
    "org.opencontainers.image.licenses",
    "org.opencontainers.image.version",
    "org.opencontainers.image.revision",
)
HEALTH_WAIT_SECONDS = 20
SERVICES = {
    "postgres", "oidc-stub", "bank-stub", "api", "web", "local-proxy", "docs", "landing",
}  # fmt: skip
SMOKE_ERRORS = (RuntimeError, OSError, subprocess.SubprocessError, ValueError, KeyError)
NETWORK = f"{PROGRAM}-check"
DATABASE = f"{PROGRAM}-check-postgres"
# The role solobill_app, which PostgreSQL creates from this file when it starts.
ROLES = ROOT / "build" / "postgres" / "roles.sql"
# The migration runs as the owner of the schema, the server as a role of its own.
OWNER_URL = f"postgres://solobill:solobill@{DATABASE}:5432/solobill?sslmode=disable"
# The settings the server needs to start. The values are made up: the check signs nobody in.
SETTINGS = {
    "SOLOBILL_DATABASE_URL": (
        f"postgres://solobill_app:solobill_app@{DATABASE}:5432/solobill?sslmode=disable"
    ),
    "SOLOBILL_APP_URL": "http://localhost:3000",
    "SOLOBILL_ALLOWED_HOSTS": "127.0.0.1",
    "SOLOBILL_OIDC_ISSUER": "https://localhost:1",
    "SOLOBILL_OIDC_CLIENT_ID": "check",
    "SOLOBILL_OIDC_CLIENT_SECRET": "check",
    "SOLOBILL_ALLOWED_EMAILS": "user@example.com",
    # 32 bytes of zeros: this server keeps no second factor.
    "SOLOBILL_ACCOUNT_KEYS": "1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
}


def engine_of(compose: str) -> str:
    """Returns the container engine, the first word of the Compose command."""
    return shlex.split(compose)[0]


def build_command(engine: str) -> list[str]:
    """The build of the image, from the root of the repository."""
    return [engine, "build", "--file", "build/api/Containerfile", "--tag", IMAGE, "."]


def hardened_run_command(
    engine: str,
    container: str,
    image: str,
    arguments: Sequence[str] = (),
    settings: Mapping[str, str] = SETTINGS,
) -> list[str]:
    """Runs the image detached, read-only and without capabilities, with its ports published."""
    command = [
        engine, "run", "--detach", "--name", container, "--read-only",
        "--cap-drop=ALL", "--security-opt=no-new-privileges", "--network", NETWORK,
    ]  # fmt: skip
    if engine.endswith("podman"):
        # Podman mounts a tmpfs under a read-only root by default. Docker does not.
        command.insert(command.index("--read-only") + 1, "--read-only-tmpfs=false")
    for key, value in settings.items():
        command += ["--env", f"{key}={value}"]
    command += [
        "--publish",
        f"127.0.0.1::{HTTP_PORT}",
        "--publish",
        f"127.0.0.1::{METRICS_PORT}",
    ]
    return [*command, image, *arguments]


def database_command(engine: str, source: str) -> list[str]:
    return [
        engine, "run", "--detach", "--name", DATABASE, "--network", NETWORK,
        "--env", "POSTGRES_USER=solobill", "--env", "POSTGRES_PASSWORD=solobill",
        "--env", "POSTGRES_DB=solobill",
        "--volume", f"{ROLES}:/docker-entrypoint-initdb.d/roles.sql:ro", source,
    ]  # fmt: skip


def image_findings(config: Mapping[str, object]) -> list[str]:
    """Findings in the configuration of an image, as `podman image inspect` shows it."""
    findings = []
    if config.get("User") != "65532:65532":
        findings.append(f"the image runs as {config.get('User')!r}, want '65532:65532'")
    if config.get("Entrypoint") != [f"/{PROGRAM}"]:
        findings.append(f"the entrypoint is {config.get('Entrypoint')!r}, want ['/{PROGRAM}']")
    labels = config.get("Labels") or {}
    if not isinstance(labels, dict):
        labels = {}
    findings += [f"the label {name} is missing" for name in REQUIRED_LABELS if not labels.get(name)]
    return findings


def container_findings(inspect: Mapping[str, object]) -> list[str]:
    """Findings in the way a container was started. Dropped capabilities leave none in the sets."""
    host = inspect.get("HostConfig")
    if not isinstance(host, dict):
        return ["the container has no HostConfig"]
    findings = []
    if host.get("ReadonlyRootfs") is not True:
        findings.append("the root file system is writable")
    if inspect.get("EffectiveCaps") or inspect.get("BoundingCaps"):
        findings.append("the container holds capabilities")
    if "no-new-privileges" not in [
        str(option).split(":")[0].split("=")[0] for option in host.get("SecurityOpt") or []
    ]:
        findings.append("the container may gain privileges")
    return findings


def answer_findings(
    health: tuple[int, str],
    ready: tuple[int, str],
    anonymous: tuple[int, str],
    post: int,
    metrics: tuple[int, str],
    request_id: str | None,
) -> list[str]:
    """Findings in the answers of a published container."""
    findings = []
    if health[0] != 200 or '"ok"' not in health[1]:
        findings.append(f"/healthz answers {health[0]} {health[1]!r}")
    if ready[0] != 200 or '"ready"' not in ready[1]:
        findings.append(f"/readyz answers {ready[0]} {ready[1]!r}")
    if anonymous[0] != 401 or "unauthenticated" not in anonymous[1]:
        findings.append(f"/v1/me without a sign-in answers {anonymous[0]} {anonymous[1]!r}")
    if post != 405:
        findings.append(f"POST /healthz answers {post}, want 405")
    if metrics[0] != 200 or "http_server_request_duration_seconds_count" not in metrics[1]:
        findings.append(f"/metrics answers {metrics[0]} without the request counter")
    if not request_id:
        findings.append("the answer has no X-Request-ID header")
    return findings


def run(command: Sequence[str], check: bool = True) -> subprocess.CompletedProcess[str]:
    """Runs a command in the repository and returns its output."""
    print("+", " ".join(command), flush=True)
    result = subprocess.run(  # noqa: S603
        list(command), cwd=ROOT, check=False, text=True, capture_output=True
    )
    if check and result.returncode != 0:
        raise RuntimeError(f"{command[0]} failed ({result.returncode}): {result.stderr.strip()}")
    return result


def inspect_json(engine: str, kind: str, name: str) -> dict[str, object]:
    data = json.loads(run([engine, kind, "inspect", name]).stdout)
    if not isinstance(data, list) or not data:
        raise RuntimeError(f"{kind} inspect {name} returned no data")
    return data[0]


def wait_healthy(engine: str, container: str) -> None:
    """Polls the health command of the binary inside the container."""
    deadline = time.monotonic() + HEALTH_WAIT_SECONDS
    while time.monotonic() < deadline:
        if (
            run([engine, "exec", container, f"/{PROGRAM}", "healthcheck"], check=False).returncode
            == 0
        ):
            return
        time.sleep(0.5)
    logs = run([engine, "logs", container], check=False)
    raise RuntimeError(
        f"{container} is not healthy after {HEALTH_WAIT_SECONDS}s\n{logs.stdout}{logs.stderr}"
    )


def fetch(url: str, method: str = "GET") -> tuple[int, dict[str, str], str]:
    request = urllib.request.Request(url, method=method)  # noqa: S310
    try:
        with urllib.request.urlopen(request, timeout=5) as response:  # noqa: S310
            return response.status, dict(response.headers), response.read().decode()
    except urllib.error.HTTPError as error:
        return error.code, dict(error.headers), error.read().decode()


def published_address(engine: str, container: str, port: int) -> str:
    return run([engine, "port", container, f"{port}/tcp"]).stdout.split()[0]


def stop_and_check_exit(engine: str, container: str) -> list[str]:
    run([engine, "stop", "--time", "15", container])
    state = inspect_json(engine, "container", container).get("State")
    code = state.get("ExitCode") if isinstance(state, dict) else None
    return [] if code == 0 else [f"{container} exited with {code} on SIGTERM"]


def check_published(engine: str, container: str) -> list[str]:
    """Reads real answers from an image that publishes its ports."""
    base = f"http://{published_address(engine, container, HTTP_PORT)}"
    metrics_base = f"http://{published_address(engine, container, METRICS_PORT)}"
    health = fetch(base + "/healthz")
    return answer_findings(
        (health[0], health[2]),
        fetch(base + "/readyz")[::2],
        fetch(base + "/v1/me")[::2],
        fetch(base + "/healthz", "POST")[0],
        fetch(metrics_base + "/metrics")[::2],
        {k.lower(): v for k, v in health[1].items()}.get("x-request-id"),
    )


def check_image(engine: str, image: str, source: str) -> list[str]:
    """Runs the image against a private database using the Compose pin."""
    findings = image_findings(_config(inspect_json(engine, "image", image)))
    shell = run(
        [engine, "run", "--rm", "--entrypoint", "/bin/sh", image, "-c", "true"], check=False
    )
    if shell.returncode == 0:
        findings.append("the image has a shell")
    container = f"{PROGRAM}-check-api"
    migration = f"{PROGRAM}-check-migrate"
    cleanup = [
        [engine, "rm", "--force", "--volumes", container, migration, DATABASE],
        [engine, "network", "rm", NETWORK],
    ]
    for command in cleanup:
        run(command, check=False)
    try:
        run([engine, "network", "create", NETWORK])
        run(database_command(engine, source))
        # The migration waits for the database itself.
        owner = {"SOLOBILL_DATABASE_URL": OWNER_URL}
        run(hardened_run_command(engine, migration, image, ["migrate"], owner))
        if run([engine, "wait", migration]).stdout.strip() != "0":
            logs = run([engine, "logs", migration], check=False)
            raise RuntimeError(f"the migration failed\n{logs.stdout}{logs.stderr}")
        run(hardened_run_command(engine, container, image))
        wait_healthy(engine, container)
        findings += container_findings(inspect_json(engine, "container", container))
        findings += check_published(engine, container)
        findings += stop_and_check_exit(engine, container)
    finally:
        for command in cleanup:
            run(command, check=False)
    return findings


def _config(inspected: Mapping[str, object]) -> Mapping[str, object]:
    config = inspected.get("Config")
    return config if isinstance(config, dict) else {}


def stack_ready(output: str) -> bool:
    """Compose ps --all includes the stopped migration and emits one JSON object per line."""
    healthy = set()
    migrated = False
    for line in output.splitlines():
        row = json.loads(line)
        service = row["Service"]
        state = row["State"]
        if service == "migrate" and state == "exited":
            if row["ExitCode"] != 0:
                raise RuntimeError(f"migrate exited with {row['ExitCode']}")
            migrated = True
        elif service in SERVICES:
            if state in {"dead", "exited"} or row["Health"] == "unhealthy":
                raise RuntimeError(f"{service} is {state}, health {row['Health']}")
            if state == "running" and row["Health"] == "healthy":
                healthy.add(service)
    return migrated and healthy == SERVICES


def wait_stack(
    status: Callable[[], str], clock: Callable[[], float], sleep: Callable[[float], None]
) -> None:
    deadline = clock() + 180
    while clock() < deadline:
        if stack_ready(status()):
            return
        sleep(2)
    raise RuntimeError("Compose services did not become ready within 180 seconds")


def smoke_stack(compose: str) -> None:
    command = [*shlex.split(compose), "--profile", "app"]
    env = {**os.environ, "COMPOSE_PROJECT_NAME": f"solobill-smoke-{uuid.uuid4().hex}"}

    def invoke(*args: str, timeout: int = 30) -> str:
        result = subprocess.run(
            [*command, *args],
            cwd=ROOT,
            env=env,
            text=True,
            check=True,
            timeout=timeout,
            stdout=subprocess.PIPE if args[0] == "ps" else None,
        )
        return result.stdout or ""

    try:
        invoke("up", "--build", "--detach", timeout=2400)
        wait_stack(lambda: invoke("ps", "--all", "--format", "json"), time.monotonic, time.sleep)
        for port in (3000, 3100, 3200):
            url = f"http://localhost:{port}/"
            code, _, _ = fetch(url)
            if code != 200:
                raise RuntimeError(f"{url} returned HTTP {code}")
        # The proxy reaches the API, and the API has read the provider.
        if '"oidc"' not in fetch("http://localhost:3000/v1/sign-in-methods")[2]:
            raise RuntimeError("the sign-in of the web app offers no provider")
    except SMOKE_ERRORS:
        print(invoke("ps", "--all"), file=sys.stderr)
        raise
    finally:
        invoke("down", "--volumes", timeout=120)


# HTTPS enables passkeys. The relying party ID must be a domain, even on loopback.
BROWSER_HOST = "localhost"


def browser_origin(port: int) -> str:
    return f"https://{BROWSER_HOST}:{port}"


def browser_override(port: int, directory: Path, engine: str) -> str:
    origin = browser_origin(port)
    issuer = "https://local-proxy:8080/local-provider"
    # Rootless Podman maps container root to the owner of the private key.
    uid, gid = (0, 0) if engine == "podman" else (os.getuid(), os.getgid())
    return f"""services:
  postgres:
    ports: !reset []
  bank-stub:
    ports: !reset []
  oidc-stub:
    ports: !reset []
    environment:
      STUB_ISSUER: {issuer}
      STUB_BROWSER_URL: {origin}/local-provider
      STUB_REDIRECT_URLS: {origin}/v1/oidc/oidc/callback
  api:
    ports: !reset []
    depends_on:
      local-proxy:
        condition: service_healthy
    volumes:
      - "{directory}/proxy.crt:/proxy.crt:ro"
    environment:
      SOLOBILL_APP_URL: {origin}
      SOLOBILL_ALLOWED_HOSTS: {BROWSER_HOST}:{port}
      SOLOBILL_OIDC_ISSUER: {issuer}
      SOLOBILL_OIDC_PLAIN_HTTP: "false"
      SOLOBILL_ENABLEBANKING_URL: https://bank-stub:8091
      SSL_CERT_FILE: /proxy.crt
  local-proxy:
    user: "{uid}:{gid}"
    depends_on: !override
      oidc-stub:
        condition: service_healthy
    environment:
      PROXY_TLS: "true"
    volumes:
      - "{directory}/proxy.crt:/proxy.crt:ro"
      - "{directory}/proxy.key:/proxy.key:ro"
"""


def free_port() -> int:
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def timed_command(command: list[str], env: Mapping[str, str], deadline: float) -> None:
    remaining = deadline - time.monotonic()
    if remaining <= 0:
        raise RuntimeError("sign-in time budget exhausted")
    with subprocess.Popen(command, cwd=ROOT, env=env, start_new_session=True) as process:
        try:
            if process.wait(timeout=remaining):
                raise RuntimeError(f"{command[0]} failed during image sign-in")
        finally:
            if process.returncode is None:
                os.killpg(process.pid, signal.SIGKILL)


def browser_stack(compose: str, directory: Path, deadline: float) -> None:
    port = free_port()
    override = directory / "override.yaml"
    override.write_text(browser_override(port, directory, engine_of(compose)), encoding="utf-8")
    env = {
        **os.environ,
        "WEB_PORT": str(port),
        "IMAGE_TEST_DIR": str(directory),
        "IMAGE_TEST_ORIGIN": browser_origin(port),
    }
    command = [
        *shlex.split(compose),
        "-p",
        f"signin-{uuid.uuid4().hex}",
        "-f",
        "compose.yaml",
        "-f",
        str(override),
        "--profile",
        "app",
    ]
    timed_command(
        [
            "openssl",
            "req",
            "-new",
            "-x509",
            "-newkey",
            "ec",
            "-pkeyopt",
            "ec_paramgen_curve:prime256v1",
            "-nodes",
            "-subj",
            "/CN=localhost",
            "-addext",
            f"subjectAltName=DNS:{BROWSER_HOST},DNS:local-proxy",
            "-days",
            "1",
            "-keyout",
            str(directory / "proxy.key"),
            "-out",
            str(directory / "proxy.crt"),
        ],
        env,
        deadline,
    )
    try:
        timed_command(
            [*command, "up", "--no-build", "--wait", "--wait-timeout", "120", "web"], env, deadline
        )
        timed_command(
            [*PLAYWRIGHT, "test", "--config", "playwright.images.config.ts"], env, deadline
        )
    finally:
        teardown_browser_stack(command, env)


def teardown_browser_stack(command: list[str], env: Mapping[str, str]) -> None:
    terminated = False

    def defer_termination(_signum: int, _frame: object) -> None:
        nonlocal terminated
        terminated = True

    previous = signal.signal(signal.SIGTERM, defer_termination)
    try:
        timed_command(
            [*command, "down", "--volumes", "--remove-orphans", "--timeout", "5"],
            env,
            time.monotonic() + 30,
        )
    finally:
        signal.signal(signal.SIGTERM, previous)
    if terminated:
        raise SystemExit(128 + signal.SIGTERM)


PLAYWRIGHT = ["pnpm", "--filter", "@solobill/app", "exec", "playwright"]


def sign_in(compose: str, reuse: bool) -> None:
    if not reuse:
        subprocess.run(
            [
                *shlex.split(compose),
                "--profile",
                "app",
                "build",
                "api",
                "web",
                "bank-stub",
                "oidc-stub",
            ],
            cwd=ROOT,
            check=True,
            timeout=2400,
        )
    prefix = "localhost/" if engine_of(compose) == "podman" else ""
    print("Using", prefix + "solobill-api:local", prefix + "solobill-app:local", flush=True)
    start = time.monotonic()
    deadline = start + 300
    try:
        timed_command(["pnpm", "install", "--frozen-lockfile"], os.environ, deadline)
        timed_command([*PLAYWRIGHT, "install", "chromium"], os.environ, deadline)
        with tempfile.TemporaryDirectory() as directory:
            browser_stack(compose, Path(directory), deadline)
    finally:
        elapsed = time.monotonic() - start
        print(f"Image sign-in including setup and cleanup took {elapsed:.2f} seconds")
    if elapsed >= 300:
        raise RuntimeError("image sign-in took at least five minutes")


def terminate_sign_in(signum: int, _frame: object) -> None:
    # Let the bounded Compose teardown finish even on a second termination request.
    signal.signal(signum, signal.SIG_IGN)
    raise SystemExit(128 + signum)


def main(argv: Sequence[str]) -> int:
    if len(argv) >= 2 and argv[0] == "--sign-in" and list(argv[2:]) in ([], ["--reuse"]):
        previous = signal.signal(signal.SIGTERM, terminate_sign_in)
        try:
            sign_in(argv[1], len(argv) == 3)
        except SMOKE_ERRORS as error:
            print(f"Image sign-in: {error}", file=sys.stderr)
            return 1
        finally:
            signal.signal(signal.SIGTERM, previous)
        return 0
    if len(argv) == 2 and argv[0] == "--compose-smoke":
        try:
            smoke_stack(argv[1])
        except SMOKE_ERRORS as error:
            print(f"Compose smoke check: {error}", file=sys.stderr)
            return 1
        return 0
    if len(argv) != 1:
        print(
            "usage: image_run.py [--compose-smoke | --sign-in] <compose command> [--reuse]",
            file=sys.stderr,
        )
        return 2
    engine = engine_of(argv[0])
    try:
        source = postgres_image(ROOT / "compose.yaml")
    except ValueError as error:
        print(error, file=sys.stderr)
        return 1
    run(build_command(engine))
    findings = check_image(engine, IMAGE, source)
    for finding in findings:
        print(f"image run: {finding}", file=sys.stderr)
    print("image run:", "failed" if findings else "ok")
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
