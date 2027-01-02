# SPDX-License-Identifier: Apache-2.0
"""Installs the chart into a throwaway k3s cluster with the images built from the branch.

The cluster is k3s in one container. It is k3s and not kind on purpose: k3s enforces NetworkPolicy
with kube-router, the controller of production, and a new pod waits about two seconds before
kube-router lets it through a policy. The default network of kind (kindnet) enforces no policy at
all, so a start-up that fails in that gap passes on kind and fails in production. The check waits
for what k3s creates after it starts, the node and the default ServiceAccount of each namespace,
before it uses them, so a slow start does not fail it.

The check loads the images that `task image` built, starts a Valkey pod from a fixture in the
namespace `burnlink-valkey` behind a NetworkPolicy that allows only the namespace `burnlink`, proves
that the policy blocks a pod of another namespace, creates the password Secret the chart reads, and
installs the chart with the NetworkPolicy and the Ingress on, and the docs on a host of their own.
The password is generated for the run and travels in files, so no command line and no log line
holds it. The install runs with `--wait`, `--wait-for-jobs` and `--rollback-on-failure` (the new
name of `--atomic` in Helm 4). The check then runs `helm test`, loads the three components through
their Services, creates a secret through the API, reads it once and sees the second read fail, and
upgrades three times: with a changed log level, with the container hardening switched off
(`ci/hardening-off.yaml`) and with a host of its own for the API, which then answers below `/v1`.
`helm test` and the round trip run after each upgrade. A test that did not run, or did not pass,
fails the check. The cluster is deleted at the end, also after a failure. A failure prints the pods,
the events and the logs of the API and of Valkey.

Usage:
    python scripts/chart_install.py "<compose command>"

The container engine is the first word of the Compose command.
"""

from __future__ import annotations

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
from itertools import pairwise
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHART = ROOT / "charts" / "burnlink"
NAMESPACE = "burnlink"
VALKEY_NAMESPACE = "burnlink-valkey"
RELEASE = "burnlink"
# The Secret of the chart (`valkey.existingSecret`) and the one of the fixture. Both have the key
# `password`.
PASSWORD_SECRET = "burnlink-valkey"
FIXTURE_SECRET = "valkey-auth"
# The hosts of the Ingresses. The cluster has no ingress controller, so the check calls the
# Services.
HOST = "example.test"
DOCS_HOST = "docs.example.test"
API_HOST = "api.example.test"
# The cluster image, by tag and digest. The tag is the Kubernetes version of `kubectl` in mise.toml.
K3S_IMAGE = (
    "rancher/k3s:v1.37.4-k3s1@"
    "sha256:df13d70f3ae9f8b4fc60516ef6c78d6f7da7367e41016611ed9a7f2e9b804f9a"
)
# Compose builds these. The engines name them differently (Podman adds localhost/), so the
# check tags each one as localhost/<name>:local and loads that name into the cluster.
BUILT_IMAGES = (
    "burnlink-api:local",
    "burnlink-app:local",
    "burnlink-docs:local",
)
# The fixture always uses this local alias, even when the Compose pin changes.
VALKEY_IMAGE = "burnlink-ci-valkey:local"
IMAGES = tuple(f"localhost/{name}" for name in (*BUILT_IMAGES, VALKEY_IMAGE))
# The policy probe. It decides on what Valkey answered, not on how the call ended. Valkey has a
# password, so a connection that gets through answers `NOAUTH` (or `PONG`) and valkey-cli exits
# non-zero for the error reply. That is "reachable" and fails the step. kube-router rejects denied
# packets, so a blocked call ends at once with "Connection refused". A policy that drops packets
# ends in the timeout (exit 124). Both count as blocked. Anything else is unknown and fails.
# The output is printed, so the job log shows which case it was.
PROBE_SCRIPT = (
    f"out=$(timeout 5 valkey-cli -h valkey.{VALKEY_NAMESPACE} -p 6379 ping 2>&1); code=$?; "
    'echo "probe answer: $out (exit $code)"; '
    'case "$out" in *NOAUTH*|*PONG*) echo reachable;; '
    '*) if [ "$code" -eq 124 ] || printf "%s" "$out" | grep -qiE '
    "'could not connect|connection refused'; "
    "then echo blocked; else echo unknown; fi;; esac"
)
# A ciphertext the API accepts: any non empty standard base64.
CIPHERTEXT = "AQIDBAUGBwg="

Runner = Callable[[Sequence[str]], int]
Capture = Callable[[Sequence[str]], tuple[int, str]]
Writer = Callable[[str, str], None]


@dataclass(frozen=True)
class Step:
    """One command. With expect the output of the command must equal it, with contains it must
    hold it. With retries a failing command runs again after a pause. With write_to the output
    goes to that file, after the text of replace (old, new) is swapped."""

    label: str
    command: list[str]
    expect: str | None = None
    contains: str | None = None
    retries: int = 0
    write_to: str | None = None
    replace: tuple[str, str] | None = None


# The components load through their Services, with the path the ingress would send. The first
# column is the component, the second the path below the Service, the third text of the answer.
ADDRESSES = (
    ("app", "/de-DE/security", "<html"),
    ("api", "/api/v1/version", "version"),
    ("docs", "/en-US/", "en-US"),
)
# What changes when the API has a host of its own: its path, and the app that names the host.
SPLIT_ADDRESSES = (
    ("app", "/config.json", f"https://{API_HOST}"),
    ("api", "/v1/version", "version"),
)


@dataclass(frozen=True)
class TestImages:
    valkey: str
    curl: str


# Only the block mappings on the paths to the two pins need to be traversed.
type Lines = list[tuple[int, str]]


def source_lines(path: Path, key: str) -> Lines:
    try:
        text = path.read_text(encoding="utf-8")
    except (OSError, UnicodeError) as error:
        raise ValueError(f"{path}: cannot read {key}") from error
    return [
        (number, line.rstrip())
        for number, line in enumerate(text.splitlines(), 1)
        if line.strip() and not line.lstrip().startswith("#")
    ]


def field(path: Path, lines: Lines, key: str, pattern: str = "") -> tuple[str, Lines]:
    """Select one direct child, returning its scalar and the lines in its block."""
    name = key.split(".")[-1]
    indent = 0
    if lines and "." in key:
        first = lines[0][1]
        indent = len(first) - len(first.lstrip(" "))
    # Each direct field ends at the next sibling, regardless of nested keys.
    starts = [i for i, (_, line) in enumerate(lines) if not line.startswith(" " * (indent + 1))]
    found = None
    for start, end in pairwise([*starts, len(lines)]):
        number, line = lines[start]
        label, colon, rest = line.partition(":")
        if label.strip() not in (name, f"'{name}'", f'"{name}"'):
            continue
        if found is not None:
            raise ValueError(f"{path}:{number}: duplicate {key}")
        if not colon or (rest and not rest[0].isspace()) or not line.startswith(" " * indent):
            raise ValueError(f"{path}:{number}: invalid {key}")
        value = re.split(r"\s+#", rest, maxsplit=1)[0].strip()
        children = lines[start + 1 : end]
        if pattern and len(value) >= 2 and value[0] in "\"'" and value[-1] == value[0]:
            value = value[1:-1]
        if not re.fullmatch(pattern, value) or (pattern and children):
            raise ValueError(f"{path}:{number}: invalid {key}")
        found = value, children

    if found is None:
        raise ValueError(f"{path}: missing {key}")
    return found


# A port belongs to the registry before the slash. The final component needs its own tag.
COMPONENT = r"[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*"
HOST_LABEL = r"[a-z0-9](?:[a-z0-9-]*[a-z0-9])?"
REPOSITORY = rf"(?:{HOST_LABEL}(?:\.{HOST_LABEL})*:[0-9]+/)?{COMPONENT}(?:/{COMPONENT})*"
TAG = r"[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}"
DIGEST = r"sha256:[0-9a-fA-F]{64}"


def read_images(compose: Path, values: Path) -> TestImages:
    """Compose pins the fixture source and the Helm hook pins the round-trip client."""
    image_key = "services.valkey.image"
    root = source_lines(compose, image_key)
    _, services = field(compose, root, "services")
    _, valkey = field(compose, services, "services.valkey")
    image, _ = field(compose, valkey, image_key, rf"{REPOSITORY}:{TAG}@{DIGEST}")

    root = source_lines(values, "testImage")
    _, hook = field(values, root, "testImage")
    repository, _ = field(values, hook, "testImage.repository", REPOSITORY)
    tag, _ = field(values, hook, "testImage.tag", TAG)
    digest, _ = field(values, hook, "testImage.digest", DIGEST)
    return TestImages(image, f"{repository}:{tag}@{digest}")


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
    return f"burnlink-chart-{pid}"


def free_port() -> int:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def install_arguments() -> list[str]:
    """The values that point the chart at the local images and at Valkey, and switch on what
    production has: the NetworkPolicy and the Ingress."""
    values = {
        "api.image.repository": "localhost/burnlink-api",
        "api.image.tag": "local",
        "api.imagePullPolicy": "Never",
        "app.image.repository": "localhost/burnlink-app",
        "app.image.tag": "local",
        "app.imagePullPolicy": "Never",
        "docs.enabled": "true",
        "docs.host": DOCS_HOST,
        "docs.image.repository": "localhost/burnlink-docs",
        "docs.image.tag": "local",
        "docs.imagePullPolicy": "Never",
        "valkey.address": f"valkey.{VALKEY_NAMESPACE}:6379",
        "valkey.existingSecret": PASSWORD_SECRET,
        "networkPolicyEnabled": "true",
        "ingressEnabled": "true",
        "host": HOST,
    }
    arguments: list[str] = []
    for key, value in values.items():
        arguments += ["--set", f"{key}={value}"]
    # The one namespace the API may reach on the port of Valkey.
    peers = '[{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"%s"}}}]'
    arguments += ["--set-json", "networkPolicyValkeyTo=" + peers % VALKEY_NAMESPACE]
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


def password_file(archive_dir: str) -> str:
    return str(Path(archive_dir) / "valkey-password")


def service_account_step(kubectl: list[str], namespace: str) -> Step:
    """Waits for the default ServiceAccount, which the controller creates shortly after the
    namespace. A pod created before it exists is rejected."""
    return Step(
        f"wait for the service account of {namespace}",
        [
            *kubectl,
            "--namespace",
            namespace,
            "get",
            "serviceaccount",
            "default",
            "--output",
            "name",
        ],
        retries=30,
    )


def setup_steps(
    engine: str, name: str, archive_dir: str, port: int, valkey_image: str
) -> list[Step]:
    """The cluster, the images, Valkey behind its policy and the Secrets."""
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    kubectl = ["kubectl", "--kubeconfig", kubeconfig]
    valkey = [*kubectl, "--namespace", VALKEY_NAMESPACE]
    namespaced = [*kubectl, "--namespace", NAMESPACE]
    from_file = f"--from-file=password={password_file(archive_dir)}"
    plan = [
        Step("pull the Valkey image", [engine, "pull", valkey_image]),
        Step("start the cluster", cluster_command(engine, name, port)),
        Step(
            "read the kubeconfig",
            [engine, "exec", name, "cat", "/etc/rancher/k3s/k3s.yaml"],
            retries=60,
            write_to=kubeconfig,
            replace=("https://127.0.0.1:6443", f"https://127.0.0.1:{port}"),
        ),
        # While no node exists, `kubectl get nodes` exits 0 with an empty answer, so the output
        # decides. It fails too while the API server is not up yet.
        Step(
            "wait for the node to register",
            [*kubectl, "get", "nodes", "--output", "name"],
            contains="node/",
            retries=60,
        ),
        Step(
            "wait for the node to be Ready",
            [*kubectl, "wait", "--for=condition=Ready", "node", "--all", "--timeout=180s"],
            retries=2,
        ),
        service_account_step(kubectl, "default"),
    ]
    sources = (*BUILT_IMAGES, valkey_image)
    for source, target in zip(sources, IMAGES, strict=True):
        plan.append(Step(f"tag {target}", [engine, "tag", source, target]))
    for image in IMAGES:
        stem = image.split("/")[-1].split(":")[0]
        archive = str(Path(archive_dir) / (stem + ".tar"))
        plan += [
            Step(f"save {image}", save_command(engine, image, archive, platform.machine())),
            Step(f"copy {image}", [engine, "cp", archive, f"{name}:/tmp/{stem}.tar"]),
            Step(
                f"import {image}",
                [engine, "exec", name, "ctr", "--namespace", "k8s.io", "images", "import",
                 f"/tmp/{stem}.tar"],
            ),
        ]  # fmt: skip
    plan += [
        Step("create the Valkey namespace", [*kubectl, "create", "namespace", VALKEY_NAMESPACE]),
        Step("create the namespace", [*kubectl, "create", "namespace", NAMESPACE]),
        service_account_step(kubectl, VALKEY_NAMESPACE),
        service_account_step(kubectl, NAMESPACE),
        # The password goes in from a file, so no command line and no log line holds it.
        Step(
            "create the password Secret of Valkey",
            [*valkey, "create", "secret", "generic", FIXTURE_SECRET, from_file],
        ),
        Step(
            "create the password Secret of the chart",
            [*namespaced, "create", "secret", "generic", PASSWORD_SECRET, from_file],
        ),
        Step(
            "start Valkey behind its NetworkPolicy",
            [*valkey, "apply", "--filename", str(CHART / "ci" / "valkey-fixture.yaml")],
        ),
        Step(
            "wait for Valkey",
            [*valkey, "wait", "--for=condition=Ready", "pod/valkey", "--timeout=180s"],
        ),
        # The policy must hold, or the install proves nothing about it. A pod of another
        # namespace may not reach Valkey, in a cluster that enforces policies.
        Step(
            "see the policy block a pod of another namespace",
            [
                *kubectl,
                "run",
                "policy-probe",
                "--namespace",
                "default",
                "--rm",
                "--stdin",
                "--restart=Never",
                "--image",
                IMAGES[-1],
                "--image-pull-policy=Never",
                "--command",
                "--",
                "sh",
                "-c",
                PROBE_SCRIPT,
            ],
            contains="blocked",
        ),  # fmt: skip
    ]
    return plan


def address_steps(
    kubeconfig: str, addresses: Sequence[tuple[str, str, str]] = ADDRESSES
) -> list[Step]:
    """Loads the components through their Services and looks for a text in the answers."""
    steps_: list[Step] = []
    for component, path, text in addresses:
        service = f"{RELEASE}-{component}"
        raw = f"/api/v1/namespaces/{NAMESPACE}/services/{service}:http/proxy{path}"
        steps_.append(
            Step(
                f"load {component} {path}",
                ["kubectl", "--kubeconfig", kubeconfig, "get", "--raw", raw],
                contains=text,
            )
        )
    return steps_


# Runs in a pod of the namespace of the release, as a client of the Service of the API: it creates
# a secret, checks it, opens it once and sees the second open fail with the one answer. The API
# answers below /api/v1 on the host of the app, and below /v1 on a host of its own.
def round_trip(path: str) -> str:
    return f"""
set -eu
base=http://{RELEASE}-api:8080{path}
json='Content-Type: application/json'
body='{{"ciphertext":"{CIPHERTEXT}"}}'
created=$(curl -sS -f -H "$json" -d "$body" "$base/secrets")
id=$(printf '%s' "$created" | sed -n 's/.*"id":"\\([^"]*\\)".*/\\1/p')
test -n "$id"
curl -sS -f -I "$base/secrets/$id" >/dev/null
opened=$(curl -sS -f -X POST -H "$json" "$base/secrets/$id/open")
printf '%s' "$opened" | grep -q '{CIPHERTEXT}'
code=$(curl -sS -o /dev/null -w '%{{http_code}}' -X POST -H "$json" "$base/secrets/$id/open")
test "$code" = 404
echo round-trip-ok
"""


def round_trip_step(kubeconfig: str, curl_image: str, path: str = "/api/v1") -> Step:
    """Creates a secret through the API Service and reads it once."""
    return Step(
        "create a secret and read it once through the API",
        [
            "kubectl", "--kubeconfig", kubeconfig, "--namespace", NAMESPACE,
            "run", "round-trip", "--rm", "--stdin", "--restart=Never",
            "--image", curl_image, "--command", "--", "sh", "-c", round_trip(path),
        ],
        contains="round-trip-ok",
        retries=5,
    )  # fmt: skip


def helm_steps(kubeconfig: str, curl_image: str) -> list[Step]:
    """Install, then three upgrades, each followed by the chart tests and a look at their pod."""
    kubectl = ["kubectl", "--kubeconfig", kubeconfig, "--namespace", NAMESPACE]
    base = ["--kubeconfig", kubeconfig, "--namespace", NAMESPACE]
    wait = ["--wait", "--rollback-on-failure", "--timeout", "5m"]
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
    upgrade = [
        "helm",
        "upgrade",
        RELEASE,
        str(CHART),
        *base,
        *wait,
        "--wait-for-jobs",
        "--reuse-values",
    ]
    return [
        Step(
            "install the chart",
            ["helm", "install", RELEASE, str(CHART), *base, *wait, "--wait-for-jobs"]
            + install_arguments(),
        ),
        Step("run the chart tests", chart_test),
        Step("see the chart test pod pass", test_pod, "Succeeded"),
        *address_steps(kubeconfig),
        round_trip_step(kubeconfig, curl_image),
        Step("upgrade with a changed log level", [*upgrade, "--set", "api.logLevel=debug"]),
        Step("run the chart tests after the upgrade", chart_test),
        Step("see the chart test pod pass after the upgrade", test_pod, "Succeeded"),
        round_trip_step(kubeconfig, curl_image),
        Step(
            "upgrade with the hardening switched off",
            [*upgrade, "--values", str(CHART / "ci" / "hardening-off.yaml")],
        ),
        Step("run the chart tests with the hardening off", chart_test),
        Step("see the chart test pod pass with the hardening off", test_pod, "Succeeded"),
        round_trip_step(kubeconfig, curl_image),
        Step(
            "upgrade with a host of its own for the API",
            [*upgrade, "--set", f"api.host={API_HOST}"],
        ),
        Step("run the chart tests with two hosts", chart_test),
        Step("see the chart test pod pass with two hosts", test_pod, "Succeeded"),
        *address_steps(kubeconfig, SPLIT_ADDRESSES),
        round_trip_step(kubeconfig, curl_image, "/v1"),
    ]


def steps(engine: str, name: str, archive_dir: str, port: int, images: TestImages) -> list[Step]:
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    return [
        *setup_steps(engine, name, archive_dir, port, images.valkey),
        *helm_steps(kubeconfig, images.curl),
    ]


def diagnose_commands(engine: str, name: str, archive_dir: str) -> list[list[str]]:
    """What a person needs after a failure: the pods, the events, the description of the pods, and
    the logs of the API, the app, the docs and Valkey."""
    kubectl = ["kubectl", "--kubeconfig", str(Path(archive_dir) / "kubeconfig")]
    mine = [*kubectl, "--namespace", NAMESPACE]
    valkey = [*kubectl, "--namespace", VALKEY_NAMESPACE]
    return [
        [*kubectl, "get", "pods,networkpolicies", "--all-namespaces", "--output", "wide"],
        [*mine, "get", "events", "--sort-by", ".lastTimestamp"],
        [*valkey, "get", "events", "--sort-by", ".lastTimestamp"],
        [*mine, "logs", "--selector", "app.kubernetes.io/component=api", "--prefix",
         "--all-containers", "--ignore-errors", "--tail=50"],
        [*mine, "logs", "--selector", "app.kubernetes.io/component=app", "--prefix",
         "--all-containers", "--ignore-errors", "--tail=50"],
        [*mine, "logs", "--selector", "app.kubernetes.io/component=docs", "--prefix",
         "--all-containers", "--ignore-errors", "--tail=50"],
        [*valkey, "logs", "pod/valkey", "--tail=30"],
        [*mine, "describe", "pods"],
        ["helm", "history", RELEASE, "--kubeconfig", str(Path(archive_dir) / "kubeconfig"),
         "--namespace", NAMESPACE],
        [engine, "logs", "--tail", "40", name],
    ]  # fmt: skip


ANSWER_LIMIT = 400


def show_answer(output: str) -> None:
    """Prints the tail of the answer of a step that passed, so the job log shows what it proved.
    It is never called for the step that reads the kubeconfig, which holds the client key. The
    steps that use it answer with a probe result, a page, a phase or `round-trip-ok`, and none of
    them prints a secret or an id."""
    text = output.strip()
    if len(text) > ANSWER_LIMIT:
        text = "..." + text[-ANSWER_LIMIT:]
    print(f"answer: {text}", flush=True)


def run_install(
    engine: str,
    name: str,
    archive_dir: str,
    port: int,
    run: Runner,
    capture: Capture,
    write: Writer,
    pause: Callable[[float], None] = time.sleep,
    password: str | None = None,
    *,
    compose: Path = ROOT / "compose.yaml",
    values: Path = CHART / "values.yaml",
) -> int:
    """Runs the plan and always deletes the cluster. Returns the exit code. The password of
    Valkey is generated for the run unless one is given, and goes to a file in archive_dir."""
    try:
        images = read_images(compose, values)
    except ValueError as error:
        print(error, file=sys.stderr)
        return 1

    try:
        write(password_file(archive_dir), password or secrets.token_hex(24))
        for step in steps(engine, name, archive_dir, port, images):
            attempts = step.retries + 1
            ok = False
            print(f"== {step.label}", flush=True)
            for attempt in range(attempts):
                if attempt:
                    pause(2)
                if step.write_to is not None:
                    code, output = capture(step.command)
                    ok = code == 0 and output != ""
                    if ok:
                        text = output
                        if step.replace is not None:
                            text = text.replace(*step.replace)
                        write(step.write_to, text)
                elif step.contains is not None:
                    code, output = capture(step.command)
                    ok = code == 0 and step.contains in output
                    if ok:
                        show_answer(output)
                    if not ok and attempt == attempts - 1:
                        print(
                            f"chart_install: {step.contains!r} is not in the answer",
                            file=sys.stderr,
                        )
                        print(f"chart_install: the answer was:\n{output[-2000:]}", file=sys.stderr)
                elif step.expect is None:
                    ok = run(step.command) == 0
                else:
                    code, output = capture(step.command)
                    ok = code == 0 and output.strip() == step.expect
                    if ok:
                        show_answer(output)
                    if not ok and attempt == attempts - 1:
                        print(
                            f"chart_install: expected {step.expect!r}, got {output.strip()!r}",
                            file=sys.stderr,
                        )
                if ok:
                    break
            if not ok:
                print(f"chart_install: failed to {step.label}", file=sys.stderr)
                for diagnose in diagnose_commands(engine, name, archive_dir):
                    print("== diagnosis:", " ".join(diagnose), flush=True)
                    run(diagnose)
                return 1
        print("chart_install: the chart installed, upgraded three times and its tests passed")
        return 0
    finally:
        run([engine, "rm", "--force", "--volumes", name])


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: chart_install.py <compose command>", file=sys.stderr)
        return 2
    engine = engine_of(argv[1])

    def run(command: Sequence[str]) -> int:
        print("+", " ".join(command), flush=True)
        return subprocess.run(list(command), check=False).returncode  # noqa: S603

    def capture(command: Sequence[str]) -> tuple[int, str]:
        result = subprocess.run(  # noqa: S603
            list(command), check=False, capture_output=True, text=True
        )
        return result.returncode, result.stdout

    def write(path: str, text: str) -> None:
        Path(path).write_text(text, encoding="utf-8")

    with tempfile.TemporaryDirectory() as archive_dir:
        return run_install(
            engine, cluster_name(os.getpid()), archive_dir, free_port(), run, capture, write
        )


if __name__ == "__main__":
    sys.exit(main(sys.argv))
