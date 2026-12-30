# SPDX-License-Identifier: Elastic-2.0
"""Tests of the image run check, with the container engine replaced."""

import ast
import io
import json
import os
import subprocess
import sys
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import Mock, call, patch

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import image_run  # noqa: E402

GOOD_CONFIG = {
    "User": "65532:65532",
    "Entrypoint": ["/solobill"],
    "Labels": {name: "x" for name in image_run.REQUIRED_LABELS},
}
GOOD_ANSWERS = {
    "health": (200, '{"status":"ok"}'),
    "ready": (200, '{"status":"ready"}'),
    "anonymous": (401, '{"code":"unauthenticated"}'),
    "post": 405,
    "metrics": (200, "http_server_request_duration_seconds_count 1"),
    "request_id": "abc",
}


class EngineTest(unittest.TestCase):
    def test_docker_gets_no_podman_flag(self):
        command = image_run.hardened_run_command("docker", "c", "img")
        self.assertNotIn("--read-only-tmpfs=false", command)
        self.assertIn("--read-only", command)

    def test_the_engine_is_the_first_word(self) -> None:
        self.assertEqual(image_run.engine_of("podman compose"), "podman")
        self.assertEqual(image_run.engine_of("docker compose"), "docker")

    def test_the_build_uses_the_containerfile_of_the_repository(self) -> None:
        command = image_run.build_command("podman")
        self.assertIn("build/api/Containerfile", command)
        self.assertTrue((ROOT / "build" / "api" / "Containerfile").is_file())
        self.assertEqual(command[-1], ".")


class RunCommandTest(unittest.TestCase):
    def test_the_run_is_hardened_and_binds_both_ports_to_the_loopback_address(self) -> None:
        command = image_run.hardened_run_command("podman", "c", "img", ["migrate"])
        for flag in ("--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges"):
            self.assertIn(flag, command)
        self.assertEqual(command.count("--publish"), 2)
        self.assertIn("127.0.0.1::8080", command)
        self.assertIn("127.0.0.1::9090", command)
        self.assertEqual(command[-2:], ["img", "migrate"])

    def test_database_follows_compose_updates(self) -> None:
        """Both engines start the database pinned in Compose."""
        compose = (ROOT / "compose.yaml").read_text(encoding="utf-8")
        pin = compose.split("\n  postgres:\n", 1)[1].split("    image: ", 1)[1].splitlines()[0]
        path = Path(self.enterContext(TemporaryDirectory())) / "compose.yaml"
        for image in (pin, "postgres:next@sha256:" + "ab" * 32):
            path.write_text(compose.replace(pin, image, 1), encoding="utf-8")
            source = "docker.io/library/" + image
            for engine in ("docker", "podman"):
                with (
                    self.subTest(engine=engine, source=source),
                    patch.object(image_run, "ROOT", path.parent),
                    patch.object(image_run, "run") as run,
                    patch.object(image_run, "inspect_json", return_value={"Config": GOOD_CONFIG}),
                    patch.object(image_run, "wait_healthy"),
                    patch.object(image_run, "container_findings", return_value=[]),
                    patch.object(image_run, "check_published", return_value=[]),
                    patch.object(image_run, "stop_and_check_exit", return_value=[]),
                ):
                    run.return_value.returncode = 1  # No shell in the API image.
                    run.return_value.stdout = "0"
                    self.assertEqual(image_run.main([engine + " compose"]), 0)
                    run.assert_any_call(
                        [
                            engine,
                            "run",
                            "--detach",
                            "--name",
                            "solobill-check-postgres",
                            "--network",
                            "solobill-check",
                            "--env",
                            "POSTGRES_USER=solobill",
                            "--env",
                            "POSTGRES_PASSWORD=solobill",
                            "--env",
                            "POSTGRES_DB=solobill",
                            "--volume",
                            f"{image_run.ROLES}:/docker-entrypoint-initdb.d/roles.sql:ro",
                            source,
                        ]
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
                patch.object(image_run, "ROOT", path.parent),
                patch.object(image_run.subprocess, "run") as run,
                redirect_stderr(io.StringIO()) as errors,
            ):
                self.assertEqual(image_run.main(["docker compose"]), 1)
                run.assert_not_called()
                self.assertIn(str(path), errors.getvalue())
                self.assertEqual(len(errors.getvalue().splitlines()), 1)

    def test_the_database_creates_the_role_of_the_server(self) -> None:
        self.assertTrue(image_run.ROLES.is_file())
        self.assertIn(
            f"{image_run.ROLES}:/docker-entrypoint-initdb.d/roles.sql:ro",
            image_run.database_command("podman", "db"),
        )
        self.assertIn("solobill_app:", image_run.SETTINGS["SOLOBILL_DATABASE_URL"])

    def test_the_migration_can_get_settings_of_its_own(self) -> None:
        command = image_run.hardened_run_command("podman", "c", "img", ["migrate"], {"A": "b"})
        self.assertIn("A=b", command)
        self.assertFalse(any(part.startswith("SOLOBILL_") for part in command))


class ImageFindingsTest(unittest.TestCase):
    def test_a_good_image_has_none(self) -> None:
        self.assertEqual(image_run.image_findings(GOOD_CONFIG), [])

    def test_root_a_wrong_entrypoint_and_a_missing_label_are_found(self) -> None:
        config = {"User": "", "Entrypoint": ["/bin/sh"], "Labels": {}}
        findings = image_run.image_findings(config)
        self.assertEqual(len(findings), 2 + len(image_run.REQUIRED_LABELS))
        self.assertTrue(any("runs as" in f for f in findings))
        self.assertTrue(any("entrypoint" in f for f in findings))

    def test_labels_that_are_no_mapping_are_missing_labels(self) -> None:
        config = {**GOOD_CONFIG, "Labels": None}
        self.assertEqual(len(image_run.image_findings(config)), len(image_run.REQUIRED_LABELS))


class ContainerFindingsTest(unittest.TestCase):
    GOOD = {"HostConfig": {"ReadonlyRootfs": True, "SecurityOpt": ["no-new-privileges"]}}

    def test_a_hardened_container_has_none(self) -> None:
        self.assertEqual(image_run.container_findings(self.GOOD), [])

    def test_the_docker_spelling_of_the_option_counts(self) -> None:
        inspect = {
            "HostConfig": {"ReadonlyRootfs": True, "SecurityOpt": ["no-new-privileges=true"]}
        }
        self.assertEqual(image_run.container_findings(inspect), [])

    def test_a_writable_root_capabilities_and_privileges_are_found(self) -> None:
        inspect = {
            "HostConfig": {"ReadonlyRootfs": False, "SecurityOpt": []},
            "EffectiveCaps": ["x"],
        }
        self.assertEqual(len(image_run.container_findings(inspect)), 3)

    def test_a_container_without_host_config_is_a_finding(self) -> None:
        self.assertEqual(len(image_run.container_findings({})), 1)


class AnswerFindingsTest(unittest.TestCase):
    def findings(self, **changes: object) -> list[str]:
        answers = {**GOOD_ANSWERS, **changes}
        return image_run.answer_findings(**answers)  # type: ignore[arg-type]

    def test_good_answers_have_none(self) -> None:
        self.assertEqual(self.findings(), [])

    def test_every_wrong_answer_is_found(self) -> None:
        cases = {
            "health": (500, ""),
            "ready": (503, ""),
            "anonymous": (200, "{}"),
            "post": 200,
            "metrics": (200, "nothing"),
            "request_id": None,
        }
        for name, value in cases.items():
            with self.subTest(name):
                self.assertEqual(len(self.findings(**{name: value})), 1)


class ComposeTest(unittest.TestCase):
    def setUp(self) -> None:
        self.rows = [
            {"Service": name, "State": "running", "Health": "healthy"}
            for name in sorted(image_run.SERVICES)
        ]
        self.rows.append({"Service": "migrate", "State": "exited", "ExitCode": 0})
        self.run = self.enterContext(patch("image_run.subprocess.run"))
        self.fetch = self.enterContext(
            patch("image_run.fetch", return_value=(200, {}, '{"id":"oidc"}'))
        )
        self.command = ["docker", "compose", "--profile", "app"]

    def output(self) -> str:
        return "\n".join(map(json.dumps, self.rows))

    def smoke(self, expected: int) -> str:
        self.run.return_value.stdout = self.output()
        with redirect_stderr(io.StringIO()) as errors:
            result = image_run.main(["--compose-smoke", "docker compose"])
        self.assertEqual(result, expected, errors.getvalue())
        calls = self.run.call_args_list
        self.assertEqual(calls[0].args[0], [*self.command, "up", "--build", "--detach"])
        if expected:
            self.assertEqual(calls[-2].args[0], [*self.command, "ps", "--all"])
        self.assertEqual(calls[-1].args[0], [*self.command, "down", "--volumes"])
        projects = {c.kwargs["env"]["COMPOSE_PROJECT_NAME"] for c in calls}
        self.assertEqual(len(projects), 1)
        self.assertRegex(projects.pop(), r"^solobill-smoke-[0-9a-f]{32}$")
        return errors.getvalue()

    def test_quick_start_probes_all_sites_and_removes_only_its_volumes(self) -> None:
        self.smoke(0)
        self.assertEqual(
            self.run.call_args_list[1].args[0], [*self.command, "ps", "--all", "--format", "json"]
        )
        self.assertEqual(
            self.fetch.call_args_list,
            [
                call("http://localhost:3000/"),
                call("http://localhost:3100/"),
                call("http://localhost:3200/"),
                call("http://localhost:3000/v1/sign-in-methods"),
            ],
        )

    def test_partial_startup_still_runs_cleanup(self) -> None:
        self.run.side_effect = [
            subprocess.CalledProcessError(1, "up"),
            Mock(stdout="api exited"),
            Mock(),
        ]
        self.assertIn("api exited", self.smoke(1))
        self.fetch.assert_not_called()

    def test_failed_migration(self) -> None:
        self.rows[-1]["ExitCode"] = 2
        self.assertIn("migrate exited with 2", self.smoke(1))
        self.fetch.assert_not_called()

    def test_unhealthy_service(self) -> None:
        self.rows[0]["Health"] = "unhealthy"
        self.assertIn(self.rows[0]["Service"], self.smoke(1))
        self.fetch.assert_not_called()

    def test_wait_requires_every_service_and_completed_migration(self) -> None:
        for i in range(len(self.rows)):
            with self.subTest(missing=self.rows[i]["Service"]):
                incomplete = self.rows[:i] + self.rows[i + 1 :]
                self.assertFalse(image_run.stack_ready("\n".join(map(json.dumps, incomplete))))
        ready = self.output()
        self.rows[-1]["State"] = "running"
        sleep = Mock()
        image_run.wait_stack(Mock(side_effect=[self.output(), ready]), lambda: 0, sleep)
        sleep.assert_called_once_with(2)

    def test_readiness_timeout(self) -> None:
        self.rows[0]["Health"] = "starting"
        with (
            patch("image_run.time.monotonic", side_effect=[0, 0, 180]),
            patch("image_run.time.sleep"),
        ):
            self.assertIn("180 seconds", self.smoke(1))
        self.fetch.assert_not_called()

    def test_failed_probe(self) -> None:
        self.fetch.return_value = (503, {}, "")
        self.assertIn("http://localhost:3000/ returned HTTP 503", self.smoke(1))

    def test_a_web_app_without_the_provider_fails(self) -> None:
        self.fetch.return_value = (200, {}, "{}")
        self.assertIn("offers no provider", self.smoke(1))


class DeadlineTest(unittest.TestCase):
    def test_quick_start_parses_before_mise(self) -> None:
        ast.parse(Path(image_run.__file__).read_text(encoding="utf-8"), feature_version=(3, 12))

    def test_sigterm_stops_browser_and_removes_project_and_files(self) -> None:
        self.check_sigterm("browser")

    def test_sigterm_during_teardown_finishes_volume_removal(self) -> None:
        self.check_sigterm("down")

    def check_sigterm(self, stage: str) -> None:
        with TemporaryDirectory() as directory:
            root = Path(directory)
            stub = root / "pnpm"
            stub.write_text(
                f"#!{sys.executable}\n"
                """import os, signal, sys, time
from pathlib import Path

root = Path(__file__).parent
if "test" in sys.argv:
    stack = Path(os.environ["IMAGE_TEST_DIR"])
    (root / "browser").write_text(f"{os.getpid()} {stack}")
    if os.environ["SIGNAL_STAGE"] == "browser":
        os.kill(os.getppid(), signal.SIGTERM)
        time.sleep(8)
elif "down" in sys.argv and "--volumes" in sys.argv:
    if os.environ["SIGNAL_STAGE"] == "down":
        os.kill(os.getppid(), signal.SIGTERM)
        time.sleep(0.2)
    (root / "down").write_text(sys.argv[2])
elif "up" in sys.argv:
    (root / "up").write_text(sys.argv[2])
""",
                encoding="utf-8",
            )
            stub.chmod(0o700)
            (root / "docker").symlink_to(stub)
            result = subprocess.run(
                [sys.executable, image_run.__file__, "--sign-in", str(root / "docker"), "--reuse"],
                env={
                    **os.environ,
                    "SIGNAL_STAGE": stage,
                    "PATH": directory + os.pathsep + os.environ["PATH"],
                },
                capture_output=True,
                timeout=15,
            )
            self.assertEqual(result.returncode, 143, result.stderr)
            pid, stack = (root / "browser").read_text(encoding="utf-8").split(" ", 1)
            with self.assertRaises(ProcessLookupError):
                os.kill(int(pid), 0)
            self.assertEqual((root / "up").read_bytes(), (root / "down").read_bytes())
            self.assertFalse(Path(stack).exists())

    def test_timeout_stops_the_process_group(self) -> None:
        with (
            patch("image_run.subprocess.Popen") as popen,
            patch("image_run.time.monotonic", return_value=8),
            patch("image_run.os.killpg") as kill,
            self.assertRaises(subprocess.TimeoutExpired),
        ):
            process = popen.return_value.__enter__.return_value
            process.wait.side_effect = subprocess.TimeoutExpired("pnpm", 2)
            process.returncode = None
            image_run.timed_command(["pnpm"], {}, 10)
        process.wait.assert_called_once_with(timeout=2)
        kill.assert_called_once_with(process.pid, image_run.signal.SIGKILL)


class SignInTest(unittest.TestCase):
    def setUp(self) -> None:
        self.invoke = self.enterContext(patch("image_run.timed_command"))
        self.build = self.enterContext(patch("image_run.subprocess.run"))
        self.enterContext(patch("image_run.free_port", return_value=45555))
        self.output = self.enterContext(redirect_stdout(io.StringIO()))

    def test_local_build_and_ci_reuse(self) -> None:
        compose = (ROOT / "compose.yaml").read_text(encoding="utf-8")
        for engine, prefix in (("docker", ""), ("podman", "localhost/")):
            with self.subTest(engine=engine):
                self.invoke.reset_mock()
                self.build.reset_mock()
                image_run.sign_in(engine + " compose", True)
                self.build.assert_not_called()
                install, chromium, cert, up, browser, down = self.invoke.call_args_list
                self.assertEqual(install.args[0], ["pnpm", "install", "--frozen-lockfile"])
                self.assertEqual(chromium.args[0][-2:], ["install", "chromium"])
                self.assertEqual(cert.args[0][0], "openssl")
                self.assertIn("subjectAltName=DNS:localhost,DNS:local-proxy", cert.args[0])
                self.assertEqual(browser.args[1]["IMAGE_TEST_ORIGIN"], "https://localhost:45555")
                self.assertEqual(up.args[0][:3], [engine, "compose", "-p"])
                self.assertEqual(
                    up.args[0][-6:], ["up", "--no-build", "--wait", "--wait-timeout", "120", "web"]
                )
                self.assertEqual(up.args[1]["WEB_PORT"], "45555")
                self.assertEqual(
                    browser.args[0][-3:], ["test", "--config", "playwright.images.config.ts"]
                )
                self.assertEqual(browser.args[1], up.args[1])
                self.assertEqual(down.args[0][:-5], up.args[0][:-6])
                self.assertEqual(
                    down.args[0][-5:], ["down", "--volumes", "--remove-orphans", "--timeout", "5"]
                )
                for name in ("solobill-api:local", "solobill-app:local"):
                    self.assertIn("image: " + name, compose)
                    self.assertIn(prefix + name, self.output.getvalue())
                image_run.sign_in(engine + " compose", False)
                self.build.assert_called_once_with(
                    [
                        engine,
                        "compose",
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

    def test_browser_and_provider_share_one_origin(self) -> None:
        override = image_run.browser_override(45555, Path("/tmp/test"), "docker")
        origin = "https://localhost:45555"
        self.assertIn("SOLOBILL_APP_URL: " + origin, override)
        self.assertIn("SOLOBILL_ALLOWED_HOSTS: localhost:45555", override)
        self.assertIn(f"STUB_BROWSER_URL: {origin}/local-provider", override)
        self.assertIn(f"STUB_REDIRECT_URLS: {origin}/v1/oidc/oidc/callback", override)
        self.assertEqual(override.count("https://local-proxy:8080/local-provider"), 2)
        self.assertNotIn("image:", override)

    def test_readiness_timeout_and_browser_failure_remove_project_and_files(self) -> None:
        for index, error in (
            (3, subprocess.TimeoutExpired("up", 120)),
            (4, RuntimeError("browser failed")),
        ):
            with self.subTest(index=index), redirect_stderr(io.StringIO()):
                self.invoke.reset_mock()
                self.invoke.side_effect = [None] * index + [error, None]
                self.assertEqual(image_run.main(["--sign-in", "docker compose", "--reuse"]), 1)
                self.assertEqual(self.invoke.call_count, index + 2)
                command, env, _ = self.invoke.call_args.args
                self.assertIn("down", command)
                self.assertIn("--volumes", command)
                self.assertFalse(Path(env["IMAGE_TEST_DIR"]).exists())
                self.assertIn("including setup and cleanup", self.output.getvalue())

    def test_budget_counts_teardown(self) -> None:
        with (
            patch("image_run.time.monotonic", side_effect=[10, 290, 310]),
            self.assertRaisesRegex(RuntimeError, "five minutes"),
        ):
            image_run.sign_in("docker compose", True)
        self.assertIn("300.00 seconds", self.output.getvalue())


class MainTest(unittest.TestCase):
    def test_wrong_usage_returns_two(self) -> None:
        self.assertEqual(image_run.main([]), 2)


if __name__ == "__main__":
    unittest.main()
