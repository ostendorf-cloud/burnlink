# SPDX-License-Identifier: Apache-2.0
"""Tests of the chart install check, with every command replaced."""

import contextlib
import io
import re
import subprocess
import sys
import tempfile
import unittest
from collections.abc import Sequence
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import chart_install  # noqa: E402

CHART = ROOT / "charts" / "burnlink"
FIXTURE = (CHART / "ci" / "valkey-fixture.yaml").read_text()
VALUES = CHART / "values.yaml"
COMPOSE = ROOT / "compose.yaml"


class Recorder:
    """Records commands. A capture answers with what the step looks for."""

    def __init__(self, failing: str | None = None, phase: str = "Succeeded") -> None:
        self.commands: list[list[str]] = []
        self.written: dict[str, str] = {}
        self.pauses: list[float] = []
        self.failing = failing
        self.phase = phase

    def __call__(self, command: Sequence[str]) -> int:
        self.commands.append(list(command))
        if self.failing and self.failing in command:
            return 1
        return 0

    def capture(self, command: Sequence[str]) -> tuple[int, str]:
        self.commands.append(list(command))
        if "--raw" in command:
            # An answer that holds the text every address is checked for.
            return 0, " ".join(
                text for _, _, text in (*chart_install.ADDRESSES, *chart_install.SPLIT_ADDRESSES)
            )
        if "round-trip" in command:
            return 0, "round-trip-ok\n"
        if "cat" in command:
            return 0, "server: https://127.0.0.1:6443"
        if "policy-probe" in command:
            return 0, "probe answer: Connection refused (exit 1)\nblocked\n"
        if "nodes" in command:
            return 0, "node/c1\n"
        return 0, self.phase

    def write(self, path: str, text: str) -> None:
        self.written[path] = text

    def go(self, engine: str = "docker", compose: Path = COMPOSE, values: Path = VALUES) -> int:
        return chart_install.run_install(
            engine,
            "c1",
            "/tmp/x",
            40000,
            self,
            self.capture,
            self.write,
            self.pauses.append,
            compose=compose,
            values=values,
        )

    def flat(self) -> list[str]:
        return [" ".join(c) for c in self.commands]


class EngineTest(unittest.TestCase):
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

    def test_valkey_sits_in_its_own_namespace_behind_a_policy(self) -> None:
        self.assertIn("kind: NetworkPolicy", FIXTURE)
        self.assertIn("kubernetes.io/metadata.name: burnlink\n", FIXTURE)
        self.assertIn("port: 6379", FIXTURE)
        self.assertNotIn("namespace:", FIXTURE)

    def test_the_fixture_reads_its_password_from_the_secret_of_the_check(self) -> None:
        self.assertIn(f"secretName: {chart_install.FIXTURE_SECRET}", FIXTURE)
        self.assertNotIn("password: ", FIXTURE.replace("/password", ""))


class ImageTest(unittest.TestCase):
    def assert_images(self, compose: Path, values: Path, valkey: str, curl: str) -> None:
        # Only the sources follow updates. The imported alias belongs to the fixture.
        alias = "localhost/burnlink-ci-valkey:local"
        self.assertIn(alias, FIXTURE)
        for engine in ("docker", "podman"):
            run = Recorder()
            self.assertEqual(run.go(engine, compose, values), 0)
            pulls = [c for c in run.commands if c[:2] == [engine, "pull"]]
            self.assertEqual(pulls, [[engine, "pull", valkey]])
            tags = [c for c in run.commands if c[:2] == [engine, "tag"] and c[-1] == alias]
            self.assertEqual(tags, [[engine, "tag", valkey, alias]])
            pods = [c for c in run.commands if "round-trip" in c]
            self.assertEqual([c[c.index("--image") + 1] for c in pods], [curl] * 4)

    def test_checked_in_sources(self) -> None:
        # Independently read the direct fields in the current layout.
        services = COMPOSE.read_text(encoding="utf-8").split("\nservices:")[1]
        fixture = services.split("\n  valkey:\n")[1]
        valkey = self.fields(fixture, 4)["image"]
        hook = VALUES.read_text(encoding="utf-8").split("\ntestImage:\n")[1]
        image = self.fields(hook, 2)
        curl = "{repository}:{tag}@{digest}".format_map(image)
        self.assert_images(COMPOSE, VALUES, valkey, curl)

    @staticmethod
    def fields(block: str, indent: int) -> dict[str, str]:
        result = {}
        for line in block.splitlines():
            if not line.strip() or line.lstrip().startswith("#"):
                continue
            if not line.startswith(" " * indent):
                break
            if not line[indent].isspace():
                key, _, value = line.partition(":")
                result[key.strip()] = value.split(" #")[0].strip().strip("\"'")
        return result

    def test_each_pin_follows_independent_source_changes(self) -> None:
        first = "sha256:" + "a" * 64
        second = "sha256:" + "b" * 64
        with tempfile.TemporaryDirectory() as tmp:
            compose, values = Path(tmp) / "compose.yaml", Path(tmp) / "values.yaml"
            for vt, vd, ct, cd in (
                ("1", first, "2", first),
                ("1", second, "2", first),
                ("3", first, "2", first),
                ("1", first, "4", first),
                ("1", first, "2", second),
            ):
                valkey = f"example.org:5000/cache/valkey:{vt}@{vd}"
                compose.write_text(
                    f"""other:
  services:
    valkey:
      image: unrelated
services: # fixture
  worker:
    image: unrelated
  valkey:
    build:
      image: nested
    # image: ignored

    image: '{valkey}' # pulled
  app:
    image: unrelated
""",
                    encoding="utf-8",
                )
                values.write_text(
                    f"""api:
  testImage:
    repository: unrelated
testImage:
    nested:
        tag: decoy
    repository: example.org:443/tools/curl
    tag: "{ct}"
    digest: {cd} # pinned
other:
    digest: ignored
""",
                    encoding="utf-8",
                )
                self.assert_images(compose, values, valkey, f"example.org:443/tools/curl:{ct}@{cd}")

    def test_invalid_sources_do_nothing(self) -> None:
        digest = "sha256:" + "a" * 64
        service = "services:\n  valkey:\n"
        fixture = f"{service}    image: cache:1@{digest}\n"
        hook = f"testImage:\n  repository: tools/curl\n  tag: '2'\n  digest: {digest}\n"
        bad_digests = ("", digest[:-1], digest + "a", digest[:-1] + "z", "sha512:" + "a" * 64)
        image = "services.valkey.image"
        cases = [
            (None, hook, image),
            ("", hook, "services"),
            (fixture * 2, hook, "services"),
            ("services:\n  other:\n    valkey:\n", hook, "services.valkey"),
            (fixture + "  valkey:\n", hook, "services.valkey"),
            (service + "    build:\n      image: nested\n  app:\n    image: other", hook, image),
            (fixture + "    image: duplicate", hook, image),
            (fixture, None, "testImage"),
            (fixture, "other:\n  testImage:\n", "testImage"),
            (fixture, hook * 2, "testImage"),
            (fixture, hook + "  'digest': duplicate", "testImage.digest"),
            (fixture, hook.replace("'2'", "'2' extra"), "testImage.tag"),
            (fixture, hook.replace("'2'", "2\n    continuation"), "testImage.tag"),
            (fixture, "testImage: {}", "testImage"),
            (service + "    image: |\n      quoted", hook, image),
            (fixture, hook.replace("tools/curl", "bad//path"), "testImage.repository"),
            (fixture, hook.replace("'2'", "'bad tag'"), "testImage.tag"),
        ]
        for pin in (
            "",
            "cache:1",
            f":1@{digest}",
            f"cache@{digest}",
            f"host:80/cache@{digest}",
            f"cache:@{digest}",
            f"cache:1@{digest}#bad",
            "*alias",
            "[invalid]",
        ):
            cases.append((service + "    image: " + pin, hook, image))
        for bad in bad_digests:
            cases.append((fixture.replace(digest, bad), hook, image))
            cases.append((fixture, hook.replace(digest, bad), "testImage.digest"))
        for line in hook.splitlines(keepends=True)[1:]:
            key = "testImage." + line.strip().split(":")[0]
            cases.append((fixture, hook.replace(line, ""), key))
            cases.append((fixture, hook + line, key))
            cases.append((fixture, hook.replace(line, line.split(":")[0] + ": ''\n"), key))

        for index, (source, chart, key) in enumerate(cases):
            with self.subTest(case=index), tempfile.TemporaryDirectory() as tmp:
                compose, values = Path(tmp) / "compose.yaml", Path(tmp) / "values.yaml"
                if source is not None:
                    compose.write_text(source, encoding="utf-8")
                if chart is not None:
                    values.write_text(chart, encoding="utf-8")
                run = Recorder()
                error = io.StringIO()
                with contextlib.redirect_stderr(error):
                    self.assertEqual(run.go("docker", compose, values), 1)
                self.assertEqual(run.commands, [])
                self.assertEqual(run.written, {})
                path = values if key.startswith("testImage") else compose
                self.assertRegex(
                    error.getvalue(),
                    rf"^{re.escape(str(path))}(?:: (?:missing|cannot read)"
                    rf"|:\d+: (?:invalid|duplicate)) {re.escape(key)}\n\Z",
                )


class InstallArgumentsTest(unittest.TestCase):
    def test_points_the_chart_at_the_local_images_and_never_pulls(self) -> None:
        joined = " ".join(chart_install.install_arguments())
        self.assertIn("api.image.repository=localhost/burnlink-api", joined)
        self.assertIn("app.image.repository=localhost/burnlink-app", joined)
        self.assertIn("docs.image.repository=localhost/burnlink-docs", joined)
        self.assertEqual(joined.count("imagePullPolicy=Never"), 3)

    def test_turns_on_the_docs_on_a_host_of_their_own(self) -> None:
        joined = " ".join(chart_install.install_arguments())
        self.assertIn("docs.enabled=true", joined)
        self.assertIn("docs.host=docs.example.test", joined)
        self.assertNotEqual(chart_install.DOCS_HOST, chart_install.HOST)

    def test_switches_on_what_production_has(self) -> None:
        joined = " ".join(chart_install.install_arguments())
        for part in ("networkPolicyEnabled=true", "ingressEnabled=true", "host=example.test"):
            self.assertIn(part, joined)

    def test_names_valkey_and_its_password_secret(self) -> None:
        joined = " ".join(chart_install.install_arguments())
        self.assertIn("valkey.address=valkey.burnlink-valkey:6379", joined)
        self.assertIn("valkey.existingSecret=burnlink-valkey", joined)
        self.assertIn('"kubernetes.io/metadata.name":"burnlink-valkey"', joined)


class RunInstallTest(unittest.TestCase):
    def test_runs_every_step_and_removes_the_cluster(self) -> None:
        run = Recorder()
        self.assertEqual(run.go(), 0)
        self.assertEqual(sum(c.startswith("helm test") for c in run.flat()), 4)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])

    def test_the_kubeconfig_points_at_the_published_port(self) -> None:
        run = Recorder()
        run.go()
        self.assertEqual(run.written["/tmp/x/kubeconfig"], "server: https://127.0.0.1:40000")

    def test_imports_the_images_before_the_install(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        imports = [i for i, c in enumerate(flat) if " images import " in c]
        install = next(i for i, c in enumerate(flat) if c.startswith("helm install"))
        self.assertEqual(len(imports), 4)
        self.assertTrue(all(i < install for i in imports))

    def test_installs_with_the_flags_that_make_the_hook_count(self) -> None:
        run = Recorder()
        run.go()
        install = next(c for c in run.flat() if c.startswith("helm install"))
        for flag in ("--wait", "--wait-for-jobs", "--rollback-on-failure"):
            self.assertIn(flag, install)

    def test_the_policy_is_proven_before_the_install(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        probe = next(i for i, c in enumerate(flat) if "policy-probe" in c)
        install = next(i for i, c in enumerate(flat) if c.startswith("helm install"))
        self.assertLess(probe, install)

    def test_a_policy_that_blocks_nothing_fails_the_check(self) -> None:
        class Open(Recorder):
            def capture(self, command: Sequence[str]) -> tuple[int, str]:
                if "policy-probe" in command:
                    self.commands.append(list(command))
                    return 0, "accepting connections\n"
                return super().capture(command)

        run = Open()
        self.assertEqual(run.go(), 1)
        self.assertFalse(any(c.startswith("helm install") for c in run.flat()))
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])

    def test_a_probe_that_reaches_valkey_fails_even_with_an_error_reply(self) -> None:
        class Auth(Recorder):
            def capture(self, command: Sequence[str]) -> tuple[int, str]:
                if "policy-probe" in command:
                    self.commands.append(list(command))
                    return 0, "probe answer: NOAUTH Authentication required. (exit 1)\nreachable\n"
                return super().capture(command)

        run = Auth()
        self.assertEqual(run.go(), 1)
        self.assertFalse(any(c.startswith("helm install") for c in run.flat()))

    def test_the_probe_command_is_the_script(self) -> None:
        run = Recorder()
        run.go()
        probe = next(c for c in run.commands if "policy-probe" in c)
        self.assertEqual(probe[-1], chart_install.PROBE_SCRIPT)

    def test_a_refused_connection_passes_the_probe(self) -> None:
        self.assertIn(
            "blocked",
            self.run_probe("echo 'Could not connect to Valkey: Connection refused' >&2; exit 1"),
        )

    def test_a_timeout_passes_the_probe(self) -> None:
        self.assertIn(
            "blocked",
            self.run_probe(
                "sleep 30", script=chart_install.PROBE_SCRIPT.replace("timeout 5", "timeout 1")
            ),
        )

    def test_an_error_reply_or_a_pong_fails_the_probe(self) -> None:
        for body in ("echo 'NOAUTH Authentication required.'; exit 1", "echo PONG"):
            answer = self.run_probe(body)
            self.assertIn("reachable", answer)
            self.assertNotIn("blocked", answer)

    def test_an_unknown_failure_fails_the_probe(self) -> None:
        answer = self.run_probe("echo 'something else'; exit 1")
        self.assertIn("unknown", answer)
        self.assertNotIn("blocked", answer)

    def run_probe(self, fake_cli: str, script: str | None = None) -> str:
        """Runs the probe script in a shell with a valkey-cli that behaves like fake_cli."""
        with tempfile.TemporaryDirectory() as tmp:
            cli = Path(tmp) / "valkey-cli"
            cli.write_text(f"#!/bin/sh\n{fake_cli}\n")
            cli.chmod(0o755)
            result = subprocess.run(  # noqa: S603
                ["/bin/sh", "-c", script or chart_install.PROBE_SCRIPT],
                check=False,
                capture_output=True,
                text=True,
                env={"PATH": f"{tmp}:/usr/bin:/bin"},
            )
        return result.stdout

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

    def test_waits_for_the_node_to_register_before_it_waits_for_ready(self) -> None:
        run = Recorder()
        self.assertEqual(run.go(), 0)
        flat = run.flat()
        registered = next(i for i, c in enumerate(flat) if "get nodes --output name" in c)
        ready = next(i for i, c in enumerate(flat) if "wait --for=condition=Ready node --all" in c)
        self.assertLess(registered, ready)
        self.assertIn("--timeout=180s", flat[ready])

    def test_a_node_that_registers_late_is_awaited_with_pauses(self) -> None:
        class Late(Recorder):
            def capture(self, command: Sequence[str]) -> tuple[int, str]:
                if "nodes" in command:
                    self.commands.append(list(command))
                    polls = sum("get nodes" in c for c in self.flat())
                    return (0, "") if polls <= 2 else (0, "node/c1\n")
                return super().capture(command)

        run = Late()
        self.assertEqual(run.go(), 0)
        self.assertEqual(sum("get nodes" in c for c in run.flat()), 3)
        self.assertGreaterEqual(run.pauses.count(2), 2)

    def test_a_node_that_never_registers_fails_the_check(self) -> None:
        class Never(Recorder):
            def capture(self, command: Sequence[str]) -> tuple[int, str]:
                if "nodes" in command:
                    self.commands.append(list(command))
                    return 0, ""
                return super().capture(command)

        run = Never()
        self.assertEqual(run.go(), 1)
        flat = run.flat()
        self.assertFalse(any(c.startswith("helm install") for c in flat))
        self.assertEqual(flat[-1], "docker rm --force --volumes c1")

    def test_waits_for_the_service_account_before_a_pod_goes_into_a_namespace(self) -> None:
        run = Recorder()
        self.assertEqual(run.go(), 0)
        flat = run.flat()

        def first(text: str) -> int:
            return next(i for i, c in enumerate(flat) if text in c)

        def created(namespace: str) -> int:
            return flat.index(
                f"kubectl --kubeconfig /tmp/x/kubeconfig create namespace {namespace}"
            )

        def account(namespace: str) -> int:
            return first(f"--namespace {namespace} get serviceaccount default")

        self.assertLess(account("default"), first("policy-probe"))
        self.assertLess(created("burnlink-valkey"), account("burnlink-valkey"))
        self.assertLess(account("burnlink-valkey"), first("valkey-fixture.yaml"))
        self.assertLess(created("burnlink"), account("burnlink"))
        self.assertLess(account("burnlink"), first("helm install"))
        self.assertLess(account("burnlink"), first("round-trip"))

    def test_a_service_account_that_is_late_is_awaited(self) -> None:
        class Late(Recorder):
            def __call__(self, command: Sequence[str]) -> int:
                if "serviceaccount" in command and not any(
                    "serviceaccount" in c for c in self.flat()
                ):
                    self.commands.append(list(command))
                    return 1
                return super().__call__(command)

        run = Late()
        self.assertEqual(run.go(), 0)
        self.assertIn(2, run.pauses)

    def test_a_failed_install_prints_the_diagnosis_and_removes_the_cluster(self) -> None:
        run = Recorder(failing="install")
        self.assertEqual(run.go(), 1)
        flat = run.flat()
        self.assertFalse(any(c.startswith("helm test") for c in flat))
        for needle in (
            "describe pods",
            "get events",
            "component=api",
            "component=app",
            "logs pod/valkey",
            "get pods,networkpolicies --all-namespaces",
        ):
            self.assertTrue(any(needle in c for c in flat), needle)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])


class AddressesTest(unittest.TestCase):
    def test_the_install_has_no_second_host_for_the_api(self) -> None:
        joined = " ".join(chart_install.install_arguments())
        self.assertNotIn("api.host", joined)
        self.assertNotIn("publicUrl", joined)
        self.assertNotIn("ALLOWED_ORIGINS", joined)

    def test_loads_the_three_components_through_their_services(self) -> None:
        run = Recorder()
        run.go()
        loads = [c for c in run.flat() if "get --raw" in c]
        self.assertEqual(
            len(loads), len(chart_install.ADDRESSES) + len(chart_install.SPLIT_ADDRESSES)
        )
        # The API of Kubernetes has a path of its own that looks like the one of the chart.
        for load in loads:
            self.assertIn("get --raw /api/v1/namespaces/burnlink/services/", load)
        for component in ("app", "api", "docs"):
            self.assertTrue(any(f"services/burnlink-{component}:http/proxy" in c for c in loads))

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


class LogTest(unittest.TestCase):
    def logged(self) -> tuple[str, Recorder]:
        run = Recorder()
        buffer = io.StringIO()
        with contextlib.redirect_stdout(buffer):
            self.assertEqual(run.go(), 0)
        return buffer.getvalue(), run

    def test_every_step_prints_its_label(self) -> None:
        out, _ = self.logged()
        for step in chart_install.steps(
            "docker", "c1", "/tmp/x", 40000, chart_install.read_images(COMPOSE, VALUES)
        ):
            self.assertIn(f"== {step.label}\n", out)

    def test_a_passing_probe_prints_its_label_and_its_answer(self) -> None:
        out, _ = self.logged()
        self.assertIn("== see the policy block a pod of another namespace\n", out)
        self.assertIn("answer: probe answer: Connection refused (exit 1)\nblocked", out)

    def test_the_round_trip_and_the_test_pods_print_their_answers(self) -> None:
        out, _ = self.logged()
        self.assertEqual(out.count("answer: round-trip-ok"), 4)
        self.assertEqual(out.count("answer: Succeeded"), 4)

    def test_the_kubeconfig_is_never_printed(self) -> None:
        out, run = self.logged()
        self.assertIn("== read the kubeconfig\n", out)
        self.assertNotIn("server: https://127.0.0.1", out)
        self.assertIn("/tmp/x/kubeconfig", run.written)

    def test_a_long_answer_is_cut_to_its_tail(self) -> None:
        buffer = io.StringIO()
        with contextlib.redirect_stdout(buffer):
            chart_install.show_answer("a" * 5000 + "end")
        self.assertLess(len(buffer.getvalue()), chart_install.ANSWER_LIMIT + 50)
        self.assertIn("end", buffer.getvalue())

    def test_the_script_never_prints_the_id(self) -> None:
        for line in chart_install.round_trip("/v1").splitlines():
            if line.startswith("echo"):
                self.assertEqual(line, "echo round-trip-ok")


class RoundTripTest(unittest.TestCase):
    def test_creates_a_secret_and_reads_it_once_after_the_install_and_each_upgrade(self) -> None:
        run = Recorder()
        run.go()
        flat = run.flat()
        trips = [i for i, c in enumerate(flat) if " run round-trip " in c]
        self.assertEqual(len(trips), 4)
        install = next(i for i, c in enumerate(flat) if c.startswith("helm install"))
        self.assertLess(install, trips[0])
        upgrades = [i for i, c in enumerate(flat) if c.startswith("helm upgrade")]
        self.assertEqual(len(upgrades), 3)
        self.assertLess(trips[0], upgrades[0])
        self.assertLess(upgrades[0], trips[1])
        self.assertLess(trips[1], upgrades[1])
        self.assertLess(upgrades[1], trips[2])
        self.assertLess(trips[2], upgrades[2])
        self.assertLess(upgrades[2], trips[3])
        # Only the last one has a host of its own for the API, and calls it at the root.
        self.assertIn("--set api.host=api.example.test", flat[upgrades[2]])
        for trip in trips[:3]:
            self.assertIn("base=http://burnlink-api:8080/api/v1\n", flat[trip])
        self.assertIn("base=http://burnlink-api:8080/v1\n", flat[trips[3]])
        after = flat[upgrades[2] :]
        self.assertTrue(any("services/burnlink-app:http/proxy/config.json" in c for c in after))
        self.assertTrue(any("services/burnlink-api:http/proxy/v1/version" in c for c in after))

    def test_the_script_calls_the_service_of_the_api_and_expects_the_one_404(self) -> None:
        script = chart_install.round_trip("/api/v1")
        self.assertIn("http://burnlink-api:8080/api/v1", script)
        self.assertIn("/secrets/$id/open", script)
        self.assertIn('test "$code" = 404', script)
        self.assertIn(chart_install.CIPHERTEXT, script)
        self.assertIn("Content-Type: application/json", script)
        # The API answers 415 to an open call without the JSON content type.
        opens = [line for line in script.splitlines() if "/open" in line]
        self.assertEqual(len(opens), 2)
        for line in opens:
            self.assertIn('-H "$json"', line)

    def test_a_round_trip_that_fails_fails_the_check(self) -> None:
        class Broken(Recorder):
            def capture(self, command: Sequence[str]) -> tuple[int, str]:
                if "round-trip" in command:
                    self.commands.append(list(command))
                    return 1, ""
                return super().capture(command)

        run = Broken()
        self.assertEqual(run.go(), 1)
        self.assertEqual(run.commands[-1], ["docker", "rm", "--force", "--volumes", "c1"])


class PasswordTest(unittest.TestCase):
    def test_the_password_goes_to_a_file_and_never_to_a_command_line(self) -> None:
        run = Recorder()
        self.assertEqual(
            chart_install.run_install(
                "docker",
                "c1",
                "/tmp/x",
                40000,
                run,
                run.capture,
                run.write,
                run.pauses.append,
                password="s3cr3t-value",
            ),
            0,
        )
        self.assertEqual(run.written["/tmp/x/valkey-password"], "s3cr3t-value")
        self.assertFalse(any("s3cr3t-value" in c for c in run.flat()))
        creates = [c for c in run.flat() if "create secret generic" in c]
        self.assertEqual(len(creates), 2)
        for create in creates:
            self.assertIn("--from-file=password=/tmp/x/valkey-password", create)

    def test_generates_a_password_per_run(self) -> None:
        first, second = Recorder(), Recorder()
        first.go()
        second.go()
        self.assertNotEqual(
            first.written["/tmp/x/valkey-password"], second.written["/tmp/x/valkey-password"]
        )
        self.assertGreaterEqual(len(first.written["/tmp/x/valkey-password"]), 32)


class UpgradeAndTestPodTest(unittest.TestCase):
    def test_upgrades_three_times(self) -> None:
        run = Recorder()
        run.go()
        upgrades = [c for c in run.flat() if c.startswith("helm upgrade")]
        self.assertEqual(len(upgrades), 3)
        self.assertIn("api.logLevel=debug", upgrades[0])
        self.assertIn("ci/hardening-off.yaml", upgrades[1])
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
