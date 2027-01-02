# SPDX-License-Identifier: Apache-2.0
"""Tests of the image run check, with the container engine replaced."""

import socket
import sys
import unittest
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import image_run  # noqa: E402


class FakeClock:
    def __init__(self) -> None:
        self.now = 0.0
        self.sleeps: list[float] = []

    def clock(self) -> float:
        return self.now

    def sleep(self, seconds: float) -> None:
        self.sleeps.append(seconds)
        self.now += seconds


class FakeSteps:
    """Records the calls of check_image."""

    def __init__(self, up: int = 0, healthy: bool = True, ready: bool = True) -> None:
        self.calls: list[str] = []
        self._up, self._healthy, self._ready = up, healthy, ready

    def steps(self) -> image_run.Steps:
        return image_run.Steps(
            up=self.up,
            healthy=lambda: self.record("healthy", self._healthy),
            ready=lambda: self.record("ready", self._ready),
            logs=lambda: self.calls.append("logs"),
            down=lambda: self.calls.append("down"),
        )

    def up(self) -> int:
        self.calls.append("up")
        return self._up

    def record(self, name: str, value: bool) -> bool:
        self.calls.append(name)
        return value


class WaitUntilTest(unittest.TestCase):
    def test_returns_true_when_the_check_passes_later(self) -> None:
        fake = FakeClock()
        answers = iter([False, False, True])
        result = image_run.wait_until(lambda: next(answers), 10, 2, fake.clock, fake.sleep)
        self.assertTrue(result)
        self.assertEqual(fake.sleeps, [2, 2])

    def test_returns_false_after_the_timeout(self) -> None:
        fake = FakeClock()
        result = image_run.wait_until(lambda: False, 5, 2, fake.clock, fake.sleep)
        self.assertFalse(result)
        self.assertGreaterEqual(fake.now, 5)

    def test_checks_once_when_it_passes_at_once(self) -> None:
        fake = FakeClock()
        self.assertTrue(image_run.wait_until(lambda: True, 5, 2, fake.clock, fake.sleep))
        self.assertEqual(fake.sleeps, [])


class CheckImageTest(unittest.TestCase):
    def run_check(self, fake: FakeSteps) -> int:
        clock = FakeClock()
        return image_run.check_image(fake.steps(), 6, 2, clock.clock, clock.sleep)

    def test_success_stops_the_project(self) -> None:
        fake = FakeSteps()
        self.assertEqual(self.run_check(fake), 0)
        self.assertEqual(fake.calls, ["up", "healthy", "ready", "down"])

    def test_a_browser_problem_fails_and_stops_the_project(self) -> None:
        fake = FakeSteps()
        steps = fake.steps()
        steps.browser = lambda: fake.record("browser", False)
        clock = FakeClock()
        self.assertEqual(image_run.check_image(steps, 6, 2, clock.clock, clock.sleep), 1)
        self.assertEqual(fake.calls[-3:], ["browser", "logs", "down"])

    def test_failed_up_stops_the_project_and_never_waits(self) -> None:
        fake = FakeSteps(up=1)
        self.assertEqual(self.run_check(fake), 1)
        self.assertEqual(fake.calls, ["up", "logs", "down"])

    def test_never_healthy_prints_the_logs_and_stops_the_project(self) -> None:
        fake = FakeSteps(healthy=False)
        self.assertEqual(self.run_check(fake), 1)
        self.assertNotIn("ready", fake.calls)
        self.assertEqual(fake.calls[-2:], ["logs", "down"])

    def test_healthy_but_never_ready_fails(self) -> None:
        fake = FakeSteps(ready=False)
        self.assertEqual(self.run_check(fake), 1)
        self.assertEqual(fake.calls[-2:], ["logs", "down"])


GOOD_HEADERS = {
    "Content-Security-Policy": (
        "default-src 'self'; script-src 'self' 'sha256-x'; connect-src 'self'; "
        "frame-ancestors 'none'"
    ),
    "X-Content-Type-Options": "nosniff",
    "Referrer-Policy": "same-origin",
    "Cross-Origin-Opener-Policy": "same-origin",
}


def good_fetch(path: str) -> tuple[int, dict[str, str], str]:
    bodies = {
        "/healthz": '{"status":"ok"}',
        "/en-US/": '<div id="__nuxt"></div>',
        "/de-DE/security": '<div id="__nuxt"></div>',
        "/": "<script>location.replace(pages[target])</script>",
        "/en-US/imprint/": '<div id="__nuxt"></div>',
    }
    return 200, dict(GOOD_HEADERS), bodies[path]


class AppProblemsTest(unittest.TestCase):
    def test_a_good_app_has_no_problems(self) -> None:
        self.assertEqual(image_run.app_problems(good_fetch), [])

    def test_a_wrong_status_is_reported(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            status, headers, body = good_fetch(path)
            return (404 if path == "/en-US/" else status), headers, body

        self.assertEqual(image_run.app_problems(fetch), ["/en-US/: status 404"])

    def test_a_missing_header_is_reported(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            status, headers, body = good_fetch(path)
            headers.pop("Referrer-Policy")
            return status, headers, body

        problems = image_run.app_problems(fetch)
        self.assertEqual(len(problems), 5)
        self.assertIn("Referrer-Policy", problems[0])

    def test_unsafe_code_in_the_policy_is_reported(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            status, headers, body = good_fetch(path)
            headers["Content-Security-Policy"] += "; script-src 'self' 'unsafe-inline'"
            return status, headers, body

        self.assertEqual(len(image_run.app_problems(fetch)), 5)

    def test_a_connection_error_is_reported(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            raise ConnectionRefusedError("refused")

        self.assertEqual(len(image_run.app_problems(fetch)), 5)


class SettingsProblemsTest(unittest.TestCase):
    API = "http://localhost:8080"

    def problems(self, settings: str, connect: str) -> list[str]:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            policy = f"default-src 'self'; connect-src {connect}; frame-ancestors 'none'"
            body = settings if path == "/config.json" else ""
            return 200, {"Content-Security-Policy": policy}, body

        return image_run.settings_problems(fetch, self.API)

    def test_the_api_in_the_settings_and_in_the_policy_has_no_problems(self) -> None:
        self.assertEqual(
            self.problems('{"api_url":"http://localhost:8080"}', f"'self' {self.API}"), []
        )

    def test_another_api_is_reported(self) -> None:
        for settings in ('{"api_url":"http://localhost:1"}', "{}", "[]", "<html>"):
            self.assertEqual(
                self.problems(settings, f"'self' {self.API}"),
                ["/config.json: api_url is not http://localhost:8080"],
            )

    def test_a_policy_without_the_api_is_reported(self) -> None:
        for connect in ("'self'", "'self' http://localhost:80801"):
            self.assertEqual(
                self.problems('{"api_url":"http://localhost:8080"}', connect),
                ["/en-US/: connect-src lacks http://localhost:8080"],
            )


def good_docs_fetch(path: str) -> tuple[int, dict[str, str], str]:
    bodies = {
        "/healthz": '{"status":"ok"}',
        "/en-US/": '<html lang="en-US">',
        "/de-DE/": '<html lang="de-DE">',
        "/": '<meta http-equiv="refresh" content="0; url=en-US/getting-started/what-is-burnlink">',
    }
    return 200, dict(GOOD_HEADERS), bodies[path]


class DocsProblemsTest(unittest.TestCase):
    def test_good_docs_have_no_problems(self) -> None:
        self.assertEqual(image_run.docs_problems(good_docs_fetch), [])

    def test_the_wasm_source_of_the_search_is_not_unsafe_code(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            status, headers, body = good_docs_fetch(path)
            headers["Content-Security-Policy"] += "; script-src 'self' 'wasm-unsafe-eval'"
            return status, headers, body

        self.assertEqual(image_run.docs_problems(fetch), [])

    def test_unsafe_eval_in_the_policy_is_reported(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            status, headers, body = good_docs_fetch(path)
            headers["Content-Security-Policy"] += (
                "; script-src 'self' 'wasm-unsafe-eval' 'unsafe-eval'"
            )
            return status, headers, body

        self.assertEqual(len(image_run.docs_problems(fetch)), 4)

    def test_a_root_that_does_not_lead_to_the_default_language_is_reported(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            status, headers, body = good_docs_fetch(path)
            return status, headers, ("<html></html>" if path == "/" else body)

        self.assertEqual(image_run.docs_problems(fetch), ["/: the body lacks url=en-US/"])

    def test_a_root_with_a_script_is_reported(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            status, headers, body = good_docs_fetch(path)
            return status, headers, (body + "<script>x()</script>" if path == "/" else body)

        self.assertEqual(image_run.docs_problems(fetch), ["/: the page has a script"])

    def test_a_missing_language_page_is_reported(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            status, headers, body = good_docs_fetch(path)
            return (404 if path == "/de-DE/" else status), headers, body

        self.assertEqual(image_run.docs_problems(fetch), ["/de-DE/: status 404"])

    def test_a_connection_error_is_reported(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            raise ConnectionRefusedError("refused")

        self.assertEqual(len(image_run.docs_problems(fetch)), 4)


GOOD_API_HEADERS = {"Cache-Control": "no-store", "Referrer-Policy": "no-referrer"}


class ApiProblemsTest(unittest.TestCase):
    def test_the_one_404_has_no_problems(self) -> None:
        self.assertEqual(image_run.api_problems(lambda _: (404, GOOD_API_HEADERS, "gone")), [])

    def test_a_different_status_header_or_body_is_reported(self) -> None:
        self.assertTrue(image_run.api_problems(lambda _: (200, GOOD_API_HEADERS, "gone")))
        self.assertTrue(image_run.api_problems(lambda _: (404, {}, "gone")))

        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            return 404, GOOD_API_HEADERS, path

        self.assertIn("the two 404 answers have different bodies", image_run.api_problems(fetch))

    def test_a_connection_error_is_reported(self) -> None:
        def fetch(path: str) -> tuple[int, dict[str, str], str]:
            raise ConnectionRefusedError("refused")

        self.assertEqual(len(image_run.api_problems(fetch)), 2)


class ComposeCommandTest(unittest.TestCase):
    def test_build_and_both_browser_checks_share_the_release(self) -> None:
        steps = image_run.real_steps("podman compose")
        with patch("image_run.subprocess.run") as run:
            run.return_value.returncode = 0
            self.assertEqual(steps.up(), 0)
            self.assertTrue(steps.browser())
        build, app, docs = run.call_args_list
        self.assertIn("--build", build.args[0])
        self.assertIn("e2e/image-csp.ts", app.args[0])
        self.assertIn("scripts/image-csp.ts", docs.args[0])
        version = build.kwargs["env"]["VERSION"]
        self.assertRegex(version, r"^\d+\.\d+\.\d+-rc\.\d+$")
        for check in (app, docs):
            self.assertEqual(check.kwargs["env"]["VERSION"], version)

    def test_splits_the_command_and_adds_project_and_profile(self) -> None:
        self.assertEqual(
            image_run.compose_command("podman compose", "p1"),
            ["podman", "compose", "--project-name", "p1", "--profile", "app"],
        )


class FreePortTest(unittest.TestCase):
    def test_the_port_can_be_bound(self) -> None:
        port = image_run.free_port()
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
            sock.bind(("127.0.0.1", port))


class MainTest(unittest.TestCase):
    def test_wrong_usage_returns_two(self) -> None:
        self.assertEqual(image_run.main(["image_run.py"]), 2)


if __name__ == "__main__":
    unittest.main()
