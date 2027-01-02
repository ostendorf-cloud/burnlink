# SPDX-License-Identifier: Apache-2.0
"""Starts the built image the way it ships and waits until it is healthy.

Runs the Compose profile `app` in a project of its own on free ports, waits until the health checks
of the api, app and docs images succeed inside their containers, until `/readyz` answers on the
host, until the API gives its one 404 with `no-store`, until the settings and the policy of the app
name the origin of the API, until the app answers `/healthz`, `/en-US/`, `/de-DE/security` and
`/en-US/imprint/` with the app shell, `/` with the start page, all with its security headers and
until the docs answer `/healthz`, `/en-US/` and `/de-DE/` with the same headers and `/` with a page
that leads to `/en-US` without a script. Then Chromium loads the share page and switches languages
in the docs without a policy violation, a failed request or a request to another origin. At the end
it stops everything and removes the volumes. It runs next to `task dev` and `task up`.

Usage:
    python scripts/image_run.py "<compose command>"
"""

from __future__ import annotations

import json
import os
import shlex
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request
from collections.abc import Callable
from dataclasses import dataclass, field

TIMEOUT_SECONDS = 180.0
INTERVAL_SECONDS = 2.0


def compose_command(compose: str, project: str) -> list[str]:
    """Returns the Compose command with the project and the profile of the check."""
    return [*shlex.split(compose), "--project-name", project, "--profile", "app"]


def free_port() -> int:
    """Asks the system for a port nothing listens on."""
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def wait_until(
    check: Callable[[], bool],
    timeout: float,
    interval: float,
    clock: Callable[[], float] = time.monotonic,
    sleep: Callable[[float], None] = time.sleep,
) -> bool:
    """Calls check until it returns True or the timeout passed."""
    deadline = clock() + timeout
    while True:
        if check():
            return True
        if clock() >= deadline:
            return False
        sleep(interval)


# What an answer of the app has to show: (header, a part of its value).
APP_HEADERS = (
    ("Content-Security-Policy", "script-src 'self'"),
    ("Content-Security-Policy", "connect-src"),
    ("Content-Security-Policy", "frame-ancestors 'none'"),
    ("X-Content-Type-Options", "nosniff"),
    ("Referrer-Policy", "same-origin"),
    ("Cross-Origin-Opener-Policy", "same-origin"),
)

Fetch = Callable[[str], tuple[int, dict[str, str], str]]


def app_problems(fetch: Fetch) -> list[str]:
    """Calls the app and returns what is wrong with its answers, empty when all is well."""
    problems: list[str] = []
    for path, body_part in (
        ("/healthz", '"ok"'),
        ("/en-US/", "__nuxt"),
        ("/de-DE/security", "__nuxt"),
        # An address without a language has the start page, which sends the visitor on.
        ("/", "location.replace"),
        ("/en-US/imprint/", "__nuxt"),
    ):
        try:
            status, headers, body = fetch(path)
        except OSError as error:
            problems.append(f"{path}: {error}")
            continue
        lowered = {key.lower(): value for key, value in headers.items()}
        if status != 200:
            problems.append(f"{path}: status {status}")
        if body_part not in body:
            problems.append(f"{path}: the body lacks {body_part}")
        for name, part in APP_HEADERS:
            if part not in lowered.get(name.lower(), ""):
                problems.append(f"{path}: the header {name} lacks {part}")
        csp = lowered.get("content-security-policy", "")
        if allows_unsafe_code(csp):
            problems.append(f"{path}: the policy allows unsafe code")
    return problems


def settings_problems(fetch: Fetch, api_origin: str) -> list[str]:
    """Returns what is wrong when the page is not told to call the API at api_origin."""
    try:
        _, _, settings = fetch("/config.json")
        _, headers, _ = fetch("/en-US/")
    except OSError as error:
        return [f"/config.json: {error}"]
    problems: list[str] = []
    try:
        named = json.loads(settings).get("api_url")
    except ValueError, AttributeError:
        named = None
    if named != api_origin:
        problems.append(f"/config.json: api_url is not {api_origin}")
    policy = {key.lower(): value for key, value in headers.items()}.get(
        "content-security-policy", ""
    )
    connect = next(
        (part.split() for part in policy.split(";") if part.split()[:1] == ["connect-src"]), []
    )
    if api_origin not in connect:
        problems.append(f"/en-US/: connect-src lacks {api_origin}")
    return problems


def allows_unsafe_code(csp: str) -> bool:
    """Tells whether a policy has the source 'unsafe-inline' or 'unsafe-eval'.

    The source 'wasm-unsafe-eval' is another source: it lets the page compile WebAssembly, which
    the search of the docs needs, and it does not allow eval."""
    sources = csp.replace(";", " ").split()
    return "'unsafe-inline'" in sources or "'unsafe-eval'" in sources


def docs_problems(fetch: Fetch) -> list[str]:
    """Calls the docs and returns what is wrong with its answers, empty when all is well."""
    problems: list[str] = []
    for path, body_part in (
        ("/healthz", '"ok"'),
        ("/en-US/", "en-US"),
        ("/de-DE/", "de-DE"),
        ("/", "url=en-US/"),
    ):
        try:
            status, headers, body = fetch(path)
        except OSError as error:
            problems.append(f"{path}: {error}")
            continue
        lowered = {key.lower(): value for key, value in headers.items()}
        if status != 200:
            problems.append(f"{path}: status {status}")
        if body_part not in body:
            problems.append(f"{path}: the body lacks {body_part}")
        for name, part in APP_HEADERS:
            if part not in lowered.get(name.lower(), ""):
                problems.append(f"{path}: the header {name} lacks {part}")
        csp = lowered.get("content-security-policy", "")
        if allows_unsafe_code(csp):
            problems.append(f"{path}: the policy allows unsafe code")
        # The root of the site leads to the default language with a meta refresh, not a script.
        if path == "/" and "<script" in body:
            problems.append("/: the page has a script")
    return problems


def api_problems(fetch: Fetch) -> list[str]:
    """Calls the API and returns what is wrong with its answers: the one 404 and its headers."""
    problems: list[str] = []
    bodies: set[str] = set()
    for path in ("/v1/secrets/AAAAAAAAAAAAAAAAAAAAAA", "/v1/secrets/x"):
        try:
            status, headers, body = fetch(path)
        except OSError as error:
            problems.append(f"{path}: {error}")
            continue
        lowered = {key.lower(): value for key, value in headers.items()}
        if status != 404:
            problems.append(f"{path}: status {status}, want 404")
        if lowered.get("cache-control") != "no-store":
            problems.append(f"{path}: Cache-Control is not no-store")
        if lowered.get("referrer-policy") != "no-referrer":
            problems.append(f"{path}: Referrer-Policy is not no-referrer")
        bodies.add(body)
    if len(bodies) > 1:
        problems.append("the two 404 answers have different bodies")
    return problems


@dataclass
class Steps:
    """What the check does to the outside world, replaceable in a test."""

    up: Callable[[], int]
    healthy: Callable[[], bool]
    ready: Callable[[], bool]
    logs: Callable[[], None]
    down: Callable[[], None]
    # Loads the app in a browser. True when it saw no policy violation.
    browser: Callable[[], bool] = field(default=lambda: True)


def check_image(
    steps: Steps,
    timeout: float = TIMEOUT_SECONDS,
    interval: float = INTERVAL_SECONDS,
    clock: Callable[[], float] = time.monotonic,
    sleep: Callable[[float], None] = time.sleep,
) -> int:
    """Runs the steps and always stops the project. Returns the exit code."""
    try:
        if steps.up() != 0:
            print("image_run: compose up failed", file=sys.stderr)
            steps.logs()
            return 1
        healthy = wait_until(steps.healthy, timeout, interval, clock, sleep)
        if not healthy or not wait_until(steps.ready, timeout, interval, clock, sleep):
            print("image_run: the server did not become healthy", file=sys.stderr)
            steps.logs()
            return 1
        if not steps.browser():
            print("image_run: the browser found a problem with the app", file=sys.stderr)
            steps.logs()
            return 1
        print("image_run: the image is healthy and ready")
        return 0
    finally:
        steps.down()


def real_steps(compose: str) -> Steps:
    """The steps against a real container engine, on free ports."""
    base = compose_command(compose, f"burnlink-image-run-{os.getpid()}")
    api_port = free_port()
    metrics_port = free_port()
    app_port = free_port()
    docs_port = free_port()
    env = {
        **os.environ,
        "API_PORT": str(api_port),
        "METRICS_PORT": str(metrics_port),
        "APP_PORT": str(app_port),
        "VERSION": "7.8.9-rc.42",
        "IMPRINT_URL": f"http://localhost:{app_port}/imprint/",
        "PRIVACY_URL": f"http://localhost:{app_port}/privacy/",
        "DOCS_PORT": str(docs_port),
        "VALKEY_PORT": str(free_port()),
        "MAILPIT_SMTP_PORT": str(free_port()),
        "MAILPIT_HTTP_PORT": str(free_port()),
    }
    ready_url = f"http://127.0.0.1:{metrics_port}/readyz"

    def run(arguments: list[str]) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            [*base, *arguments], check=False, capture_output=True, text=True, env=env
        )

    def fetch_url(url: str) -> tuple[int, dict[str, str], str]:
        try:
            with urllib.request.urlopen(url, timeout=3) as response:  # noqa: S310
                return response.status, dict(response.headers), response.read().decode()
        except urllib.error.HTTPError as error:
            return error.code, dict(error.headers), error.read().decode()

    def fetch_app(path: str) -> tuple[int, dict[str, str], str]:
        return fetch_url(f"http://127.0.0.1:{app_port}{path}")

    def fetch_api(path: str) -> tuple[int, dict[str, str], str]:
        return fetch_url(f"http://127.0.0.1:{api_port}{path}")

    def fetch_docs(path: str) -> tuple[int, dict[str, str], str]:
        return fetch_url(f"http://127.0.0.1:{docs_port}{path}")

    def host_ready() -> bool:
        try:
            with urllib.request.urlopen(ready_url, timeout=3) as response:  # noqa: S310
                if response.status != 200:
                    return False
        except OSError:
            return False
        problems = [
            *api_problems(fetch_api),
            *app_problems(fetch_app),
            *settings_problems(fetch_app, f"http://localhost:{api_port}"),
            *docs_problems(fetch_docs),
        ]
        for problem in problems:
            print(f"image_run: {problem}", file=sys.stderr)
        return not problems

    def browser() -> bool:
        # Chromium loads the share page and reports policy violations and console errors.
        command = [
            "pnpm", "--filter", "@burnlink/app", "exec",
            "node", "e2e/image-csp.ts", f"http://localhost:{app_port}",
        ]  # fmt: skip
        if subprocess.run(command, check=False, env=env).returncode != 0:
            return False
        # The docs load in both languages, search and show the footer links of the settings.
        command = [
            "pnpm", "--filter", "@burnlink/docs", "exec",
            "node", "scripts/image-csp.ts", f"http://localhost:{docs_port}",
        ]  # fmt: skip
        return subprocess.run(command, check=False, env=env).returncode == 0

    return Steps(
        up=lambda: (
            subprocess.run([*base, "up", "--build", "--detach"], check=False, env=env).returncode
        ),
        # The health check of the image, run inside the container.
        healthy=lambda: (
            run(["exec", "-T", "api", "/server", "healthcheck"]).returncode == 0
            and run(["exec", "-T", "app", "/static-server", "healthcheck"]).returncode == 0
            and run(["exec", "-T", "docs", "/static-server", "healthcheck"]).returncode == 0
        ),
        ready=host_ready,
        browser=browser,
        logs=lambda: subprocess.run([*base, "logs"], check=False, env=env),
        down=lambda: subprocess.run([*base, "down", "--volumes"], check=False, env=env),
    )


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: image_run.py <compose command>", file=sys.stderr)
        return 2
    return check_image(real_steps(argv[1]))


if __name__ == "__main__":
    sys.exit(main(sys.argv))
