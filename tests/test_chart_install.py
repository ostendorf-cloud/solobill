# SPDX-License-Identifier: Elastic-2.0
"""Tests of the chart install check, with every command replaced."""

import io
import json
import sys
import unittest
from collections.abc import Sequence
from contextlib import redirect_stderr
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import chart_install  # noqa: E402

PASSWORDS = chart_install.Passwords("super-pw", "owner-pw", "app-pw")


class Recorder:
    """Records commands. A capture answers with what the step looks for."""

    def __init__(
        self, failing: str | None = None, phase: str = "Succeeded", blocked: bool = True
    ) -> None:
        self.commands: list[list[str]] = []
        self.inputs: list[str] = []
        self.written: dict[str, str] = {}
        self.pauses: list[float] = []
        self.failing = failing
        self.phase = phase
        self.blocked = blocked

    def __call__(self, command: Sequence[str], stdin: str | None = None) -> int:
        self.commands.append(list(command))
        if stdin is not None:
            self.inputs.append(stdin)
        if self.failing and self.failing in command:
            return 1
        if "policy-blocked" in command or "database-blocked" in command:
            return 1 if self.blocked else 0
        return 0

    def capture(self, command: Sequence[str]) -> tuple[int, str]:
        self.commands.append(list(command))
        if "--raw" in command:
            # An answer that holds the text every address is checked for.
            return 0, " ".join(text for _, _, text in chart_install.ADDRESSES)
        if "curl" in command:
            return 0, "https://oidc-stub.test/authorize?state=x"
        if "cat" in command:
            return 0, "server: https://127.0.0.1:6443"
        return 0, self.phase

    def write(self, path: str, text: str) -> None:
        self.written[path] = text

    def go(self, engine: str = "docker", compose: Path = ROOT / "compose.yaml") -> int:
        return chart_install.run_install(
            engine,
            "c1",
            "/tmp/x",
            40000,
            self,
            self.capture,
            self.write,
            chart_install.postgres_image(compose),
            self.pauses.append,
            PASSWORDS,
        )

    def flat(self) -> list[str]:
        return [" ".join(c) for c in self.commands]


class EngineTest(unittest.TestCase):
    def test_database_follows_compose_updates(self) -> None:
        """The fixture keeps its local tag when the Compose pin changes."""
        compose = (ROOT / "compose.yaml").read_text(encoding="utf-8")
        pin = compose.split("\n  postgres:\n", 1)[1].split("    image: ", 1)[1].splitlines()[0]
        path = Path(self.enterContext(TemporaryDirectory())) / "compose.yaml"
        for image in (pin, "postgres:next@sha256:" + "ab" * 32):
            path.write_text(compose.replace(pin, image, 1), encoding="utf-8")
            source = "docker.io/library/" + image
            for engine in ("docker", "podman"):
                with self.subTest(engine=engine, source=source):
                    run = Recorder()
                    self.assertEqual(run.go(engine, path), 0)
                    self.assertIn([engine, "pull", source], run.commands)
                    self.assertIn(
                        [engine, "tag", source, "localhost/solobill-ci-postgres:local"],
                        run.commands,
                    )

    def test_bad_compose_starts_no_commands(self) -> None:
        path = Path(self.enterContext(TemporaryDirectory())) / "compose.yaml"
        compose = (ROOT / "compose.yaml").read_text(encoding="utf-8")
        for text in (
            None,
            b"\xff",
            "",
            compose + "\nservices:",
            "services:\n  postgres:\n    image: bad",
        ):
            if isinstance(text, bytes):
                path.write_bytes(text)
            elif text is not None:
                path.write_text(text, encoding="utf-8")
            with (
                self.subTest(text=text),
                patch.object(chart_install, "ROOT", path.parent),
                patch.object(chart_install.subprocess, "run") as run,
                redirect_stderr(io.StringIO()) as errors,
            ):
                self.assertEqual(chart_install.main(["chart_install.py", "docker compose"]), 1)
                run.assert_not_called()
                self.assertIn(str(path), errors.getvalue())
                self.assertEqual(len(errors.getvalue().splitlines()), 1)

    def test_the_engine_is_the_first_word(self) -> None:
        self.assertEqual(chart_install.engine_of("podman compose"), "podman")
        self.assertEqual(chart_install.engine_of("docker compose"), "docker")


class SaveCommandTest(unittest.TestCase):
    def test_docker_saves_one_platform(self) -> None:
        self.assertEqual(
            chart_install.save_command("docker", "img", "a.tar", "x86_64"),
            ["docker", "save", "--output", "a.tar", "--platform", "linux/amd64", "img"],
        )
        self.assertIn("linux/arm64", chart_install.save_command("docker", "i", "a", "aarch64"))

    def test_podman_has_no_platform_flag(self) -> None:
        self.assertEqual(
            chart_install.save_command("podman", "img", "a.tar", "arm64"),
            ["podman", "save", "--output", "a.tar", "img"],
        )


class ClusterTest(unittest.TestCase):
    def test_k3s_is_pinned_by_tag_and_digest(self) -> None:
        self.assertRegex(
            chart_install.K3S_IMAGE, r"^rancher/k3s:v[\d.]+-k3s\d@sha256:[0-9a-f]{64}$"
        )

    def test_the_cluster_keeps_the_network_policy_controller(self) -> None:
        command = " ".join(chart_install.cluster_command("docker", "c1", 40000))
        self.assertIn("--privileged", command)
        self.assertIn("127.0.0.1:40000:6443", command)
        self.assertNotIn("disable-network-policy", command)
        self.assertNotIn("flannel-backend=none", command)

    def test_the_chart_is_in_the_repository(self) -> None:
        self.assertTrue((chart_install.CHART / "Chart.yaml").is_file())
        self.assertTrue((chart_install.CHART / "ci" / "backing-fixture.yaml").is_file())


class InstallArgumentsTest(unittest.TestCase):
    def test_points_the_chart_at_the_local_images_and_never_pulls(self) -> None:
        joined = " ".join(chart_install.install_arguments())
        for component in ("api", "app", "landing", "docs"):
            self.assertIn(f"{component}.imageRepository=localhost/solobill-{component}", joined)
            self.assertIn(f"{component}.imageTag=local", joined)
            self.assertIn(f"{component}.imagePullPolicy=Never", joined)

    def test_switches_on_what_production_has(self) -> None:
        joined = " ".join(chart_install.install_arguments())
        for part in (
            "networkPolicyEnabled=true",
            "api.ingressEnabled=true",
            "app.ingressEnabled=true",
            "landing.enabled=true",
            "landing.ingressEnabled=true",
            "docs.enabled=true",
            "docs.ingressEnabled=true",
            "api.replicaCount=2",
        ):
            self.assertIn(part, joined)

    def test_passes_the_operator_as_text(self) -> None:
        arguments = chart_install.install_arguments()
        strings = [arguments[i + 1] for i, a in enumerate(arguments) if a == "--set-string"]
        self.assertIn("landing.operator.postalCode=12345", strings)
        operator = [text for text in strings if text.startswith("landing.operator.")]
        self.assertEqual(len(operator), len(chart_install.OPERATOR))

    def test_the_policy_admits_the_own_namespace_only(self) -> None:
        arguments = chart_install.install_arguments()
        value = arguments[arguments.index("--set-json") + 1]
        self.assertEqual(value, 'networkPolicyIngressFrom=[{"podSelector":{}}]')

    def test_compose_builds_the_images_the_check_loads(self) -> None:
        compose = (ROOT / "compose.yaml").read_text(encoding="utf-8")
        for image in chart_install.BUILT_IMAGES:
            self.assertIn(f"image: {image}\n", compose)


class DatabaseTest(unittest.TestCase):
    def page(self) -> str:
        return chart_install.ROLES_PAGE.read_text(encoding="utf-8")

    def test_runs_the_statements_of_the_documentation_with_its_own_passwords(self) -> None:
        sql = chart_install.role_statements(self.page(), PASSWORDS)
        self.assertIn(
            "CREATE ROLE solobill_owner LOGIN PASSWORD 'owner-pw' NOSUPERUSER BYPASSRLS;", sql
        )
        self.assertIn("CREATE ROLE solobill_app LOGIN PASSWORD 'app-pw'", sql)
        self.assertIn("CREATE DATABASE solobill OWNER solobill_owner;", sql)
        self.assertNotIn("change-me", sql)

    def test_refuses_a_page_it_does_not_understand(self) -> None:
        for page in ("no block", "```sql\nSELECT 1;\n```\n"):
            with self.assertRaises(ValueError):
                chart_install.role_statements(page, PASSWORDS)

    def test_makes_new_passwords_for_every_run(self) -> None:
        first, second = chart_install.Passwords.make(), chart_install.Passwords.make()
        self.assertNotEqual(first.app, second.app)
        self.assertNotEqual(first.owner, first.app)

    def test_no_printed_command_holds_a_password(self) -> None:
        run = Recorder()
        run.go()
        flat = " ".join(run.flat())
        for password in (PASSWORDS.superuser, PASSWORDS.owner, PASSWORDS.app):
            self.assertNotIn(password, flat)
            self.assertTrue(any(password in text for text in run.inputs))

    def test_each_role_has_a_secret_of_its_own(self) -> None:
        run = Recorder()
        run.go()
        manifests = [json.loads(text) for text in run.inputs if text.startswith("{")]
        data = {m["metadata"]["name"]: m["stringData"] for m in manifests}
        self.assertIn("solobill_app:app-pw@", data["solobill-database"]["url"])
        self.assertIn("solobill_owner:owner-pw@", data["solobill-database-owner"]["url"])

    def test_the_database_policy_is_proven_before_the_install(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        allowed = next(c for c in flat if "database-allowed" in c)
        blocked = next(c for c in flat if "database-blocked" in c)
        self.assertIn("--namespace solobill ", allowed)
        self.assertIn("--namespace default", blocked)
        # The same script for both, so the blocked one does not fail only because it is new.
        self.assertEqual(allowed.split(" -c ")[1], blocked.split(" -c ")[1])
        install = next(i for i, c in enumerate(flat) if c.startswith("helm install"))
        self.assertLess(flat.index(blocked), install)

    def test_a_database_that_everyone_reaches_fails_the_check(self) -> None:
        run = Recorder(blocked=False)
        self.assertEqual(run.go(), 1)
        self.assertFalse(any(c.startswith("helm install") for c in run.flat()))


class RunInstallTest(unittest.TestCase):
    def test_runs_every_step_and_removes_the_cluster(self) -> None:
        run = Recorder()
        self.assertEqual(run.go(), 0)
        self.assertEqual(sum(c.startswith("helm test") for c in run.flat()), 3)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])

    def test_the_kubeconfig_points_at_the_published_port(self) -> None:
        run = Recorder()
        run.go()
        self.assertEqual(run.written["/tmp/x/kubeconfig"], "server: https://127.0.0.1:40000")

    def test_imports_the_image_before_the_install(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        imports = [i for i, c in enumerate(flat) if " images import " in c]
        install = next(i for i, c in enumerate(flat) if c.startswith("helm install"))
        self.assertEqual(len(imports), 7)
        self.assertLess(max(imports), install)

    def test_saves_only_names_that_a_step_before_has_tagged(self) -> None:
        # Compose names what it builds without a registry. Docker does not add localhost/ to
        # such a name, so an image that no step tagged does not exist under that name.
        compose = (ROOT / "compose.yaml").read_text(encoding="utf-8")
        run = Recorder()
        run.go()
        tagged: set[str] = set()
        for command in run.commands:
            if command[1] == "tag":
                source, target = command[2], command[3]
                if "@sha256:" not in source:
                    self.assertIn(f"image: {source}\n", compose)
                tagged.add(target)
            elif command[1] == "save":
                self.assertIn(command[-1], tagged)

    def test_installs_with_the_flags_that_roll_back_a_failure(self) -> None:
        run = Recorder()
        run.go()
        install = next(c for c in run.flat() if c.startswith("helm install"))
        for flag in ("--wait", "--wait-for-jobs", "--rollback-on-failure"):
            self.assertIn(flag, install)

    def test_waits_for_the_cluster_with_pauses(self) -> None:
        class Late(Recorder):
            def capture(self, command: Sequence[str]) -> tuple[int, str]:
                if "cat" in command and not self.pauses:
                    self.commands.append(list(command))
                    return 1, ""
                return super().capture(command)

        run = Late()
        self.assertEqual(run.go(), 0)
        self.assertEqual(run.pauses[:1], [2])

    def test_a_failed_install_prints_the_diagnosis_and_removes_the_cluster(self) -> None:
        run = Recorder(failing="install")
        self.assertEqual(run.go(), 1)
        flat = run.flat()
        self.assertFalse(any(c.startswith("helm test") for c in flat))
        for needle in (
            "describe pods",
            "get events",
            "component=api",
            "component=migrate",
            "component=landing",
            "component=docs",
            "get pods,networkpolicies --all-namespaces",
        ):
            self.assertTrue(any(needle in c for c in flat), needle)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])


class PolicyTest(unittest.TestCase):
    def test_a_pod_of_the_own_namespace_is_admitted_and_another_is_blocked(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        allowed = next(c for c in flat if "policy-allowed" in c)
        blocked = next(c for c in flat if "policy-blocked" in c)
        self.assertIn("--namespace solobill", allowed)
        self.assertIn("--namespace default", blocked)
        self.assertIn("healthcheck", blocked)

    def test_the_policy_is_proven_after_the_install_and_before_the_tests(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        install = next(i for i, c in enumerate(flat) if c.startswith("helm install"))
        probe = next(i for i, c in enumerate(flat) if "policy-blocked" in c)
        first_test = next(i for i, c in enumerate(flat) if c.startswith("helm test"))
        self.assertLess(install, probe)
        self.assertLess(probe, first_test)

    def test_a_policy_that_blocks_nothing_fails_the_check(self) -> None:

        class Open(Recorder):
            def __call__(self, command: Sequence[str], stdin: str | None = None) -> int:
                code = super().__call__(command, stdin)
                return 0 if "policy-blocked" in command else code

        run = Open()
        self.assertEqual(run.go(), 1)
        self.assertFalse(any(c.startswith("helm test") for c in run.flat()))
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])


class SignInTest(unittest.TestCase):
    def test_sends_the_host_that_the_server_answers_to(self) -> None:
        # The server answers the host of app.publicUrl with its port only, else with 421.
        arguments = chart_install.install_arguments()
        public = next(a for a in arguments if a.startswith("app.publicUrl=")).split("=", 1)[1]
        command = chart_install.sign_in_step("kubeconfig").command
        self.assertIn(f"Host: {urlsplit(public).netloc}", command)


class AddressesTest(unittest.TestCase):
    def test_reads_the_imprint_and_the_documentation(self) -> None:
        self.assertIn(
            ("solobill-landing", "/de-DE/imprint/", "Erika Beispiel"), chart_install.ADDRESSES
        )
        self.assertIn(
            ("solobill-docs", "/getting-started/run-solobill/", chart_install.IMPRINT_URL),
            chart_install.ADDRESSES,
        )

    def test_loads_every_address_through_the_service(self) -> None:
        run = Recorder()
        run.go()
        loads = [c for c in run.flat() if "get --raw" in c]
        self.assertEqual(len(loads), len(chart_install.ADDRESSES))
        for service, path, _ in chart_install.ADDRESSES:
            self.assertTrue(any(f"services/{service}:http/proxy{path}" in c for c in loads), path)

    def test_a_page_without_the_text_fails_the_check(self) -> None:
        class Silent(Recorder):
            def capture(self, command: Sequence[str]) -> tuple[int, str]:
                if "--raw" in command:
                    self.commands.append(list(command))
                    return 0, ""
                return super().capture(command)

        run = Silent()
        self.assertEqual(run.go(), 1)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])


class UpgradeAndTestPodTest(unittest.TestCase):
    def test_upgrades_twice_and_tests_after_each(self) -> None:
        run = Recorder()
        run.go()
        upgrades = [c for c in run.flat() if c.startswith("helm upgrade")]
        self.assertEqual(len(upgrades), 2)
        self.assertIn("api.logLevel=debug", upgrades[0])
        for component in ("api", "app", "landing", "docs"):
            self.assertIn(f"{component}.hardeningEnabled=false", upgrades[1])
        for upgrade in upgrades:
            self.assertIn("--wait", upgrade)

    def test_a_test_that_never_ran_fails_the_check(self) -> None:
        run = Recorder(phase="")
        self.assertEqual(run.go(), 1)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])
        self.assertFalse(any(c.startswith("helm upgrade") for c in run.flat()))

    def test_a_test_pod_that_failed_fails_the_check(self) -> None:
        self.assertEqual(Recorder(phase="Failed").go(), 1)


class MainTest(unittest.TestCase):
    def test_wrong_usage_returns_two(self) -> None:
        self.assertEqual(chart_install.main(["chart_install.py"]), 2)


if __name__ == "__main__":
    unittest.main()
