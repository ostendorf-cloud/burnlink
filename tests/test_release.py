# SPDX-License-Identifier: Apache-2.0
"""Tests of the release steps, with every command replaced."""

import json
import os
import subprocess
import sys
import tempfile
import unittest
from collections.abc import Mapping, Sequence
from datetime import UTC, datetime
from pathlib import Path
from unittest import mock

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import release  # noqa: E402

DIGEST = "sha256:" + "a" * 64
REVISION = "b" * 40
NOW = datetime(2026, 12, 17, 12, 0, 0, tzinfo=UTC)
REPO = "Owner/burnlink"


class Recorder:
    """Records commands. A command that starts like a key of `fail` fails with its output.
    A command that starts like a key of `answers` returns that text."""

    def __init__(
        self, answers: dict[str, str] | None = None, fail: dict[str, str] | None = None
    ) -> None:
        self.commands: list[list[str]] = []
        self.envs: list[Mapping[str, str] | None] = []
        self.answers = answers or {}
        self.fail = fail or {}

    def __call__(
        self,
        command: Sequence[str],
        env: Mapping[str, str] | None,
        stdin: str | None,
        cwd: Path | None = None,
    ) -> str:
        command = list(command)
        line = " ".join(command)
        self.commands.append(command)
        self.envs.append(env)
        for prefix, output in self.fail.items():
            if line.startswith(prefix):
                raise subprocess.CalledProcessError(1, command, output=output)
        if "--metadata-file" in command:
            path = command[command.index("--metadata-file") + 1]
            Path(path).write_text(json.dumps({"containerimage.digest": DIGEST}))
        if command[0] == "go":
            Path(command[command.index("-o") + 1]).write_bytes(b"binary")
        for prefix, answer in self.answers.items():
            if line.startswith(prefix):
                return answer
        return ""

    def lines(self) -> list[str]:
        return [" ".join(c) for c in self.commands]


# A registry that has nothing, a signature check that finds none.
ABSENT = {
    "docker buildx imagetools": "ERROR: ghcr.io/o/i:1.0.0: not found",
    "helm pull": "Error: manifest unknown",
    "cosign verify": "Error: no signatures found",
}


class TagTest(unittest.TestCase):
    def test_a_release_tag_gives_the_version(self) -> None:
        self.assertEqual(release.version_from_tag("v1.2.3"), "1.2.3")
        self.assertEqual(release.version_from_tag("v1.2.3-rc.1"), "1.2.3-rc.1")

    def test_anything_else_is_refused(self) -> None:
        for tag in ("", "1.2.3", "v1.2", "v1.2.3;rm", "latest", "v1.2.3 ", "../v1.2.3", "v1.2.3\n"):
            with self.subTest(tag=tag), self.assertRaises(ValueError):
                release.version_from_tag(tag)

    def test_only_a_version_without_pre_release_is_stable(self) -> None:
        self.assertTrue(release.is_stable("1.2.3"))
        self.assertFalse(release.is_stable("1.2.3-rc.1"))


class WorkflowGuardTest(unittest.TestCase):
    def test_publishing_needs_the_release_workflow_of_actions(self) -> None:
        release.require_workflow({"GITHUB_ACTIONS": "true", "GITHUB_WORKFLOW": "release"})
        for env in (
            {},
            {"GITHUB_ACTIONS": "true"},
            {"GITHUB_ACTIONS": "true", "GITHUB_WORKFLOW": "check"},
            {"GITHUB_WORKFLOW": "release"},
        ):
            with self.subTest(env=env), self.assertRaises(ValueError):
                release.require_workflow(env)

    def test_the_identity_names_the_workflow_on_main(self) -> None:
        self.assertEqual(
            release.signer_identity("ostendorf-cloud/burnlink"),
            "https://github.com/ostendorf-cloud/burnlink/.github/workflows/release.yaml@refs/heads/main",
        )
        with self.assertRaises(ValueError):
            release.signer_identity("no-slash")


class RegistryTest(unittest.TestCase):
    def test_paths_are_lower_case(self) -> None:
        self.assertEqual(
            release.registry_path("Ostendorf-Cloud", "burnlink-api"),
            "ghcr.io/ostendorf-cloud/burnlink-api",
        )

    def test_an_empty_owner_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            release.registry_path("", "x")

    def test_latest_only_for_a_stable_release(self) -> None:
        ref = "ghcr.io/o/i"
        self.assertEqual(release.image_tags(ref, "1.0.0"), [f"{ref}:1.0.0", f"{ref}:latest"])
        self.assertEqual(release.image_tags(ref, "1.0.0-rc.1"), [f"{ref}:1.0.0-rc.1"])


class BuildCommandTest(unittest.TestCase):
    def test_publishing_builds_both_platforms_with_sbom_labels_and_tags(self) -> None:
        command = release.build_command("api", "1.0.0", REVISION, "Owner", "now", "m.json", True)
        joined = " ".join(command)
        self.assertIn("--platform linux/amd64,linux/arm64", joined)
        self.assertIn("--file build/api/Containerfile", joined)
        self.assertIn("--build-arg VERSION=1.0.0", joined)
        self.assertIn(f"--build-arg REVISION={REVISION}", joined)
        self.assertIn("--label org.opencontainers.image.created=now", joined)
        self.assertIn("--tag ghcr.io/owner/burnlink-api:1.0.0", joined)
        self.assertIn("--tag ghcr.io/owner/burnlink-api:latest", joined)
        self.assertIn("--sbom generator=docker/buildkit-syft-scanner:1.9.0@sha256:", joined)
        self.assertIn("--push", command)
        self.assertEqual(command[-1], ".")

    def test_every_image_has_a_containerfile(self) -> None:
        self.assertEqual(release.IMAGES, ("api", "app", "docs"))
        for name in release.IMAGES:
            self.assertTrue((release.ROOT / "build" / name / "Containerfile").is_file(), name)

    def test_a_pre_release_gets_no_latest(self) -> None:
        command = release.build_command("app", "1.0.0-rc.1", "abc", "o", "now", "m", True)
        self.assertNotIn("latest", " ".join(command))

    def test_without_publish_nothing_is_pushed(self) -> None:
        command = release.build_command("app", "1.0.0", "abc", "o", "now", "", False)
        for flag in ("--push", "--sbom", "--metadata-file"):
            self.assertNotIn(flag, command)


class DigestTest(unittest.TestCase):
    def test_reads_the_build_metadata(self) -> None:
        text = json.dumps({"containerimage.digest": DIGEST})
        self.assertEqual(release.digest_from_metadata(text), DIGEST)

    def test_refuses_metadata_without_a_digest(self) -> None:
        with self.assertRaises(ValueError):
            release.digest_from_metadata("{}")


class LookupTest(unittest.TestCase):
    def test_only_not_found_counts_as_absent(self) -> None:
        for output in (
            "ERROR: ghcr.io/ostendorf-cloud/burnlink-api:0.1.0: not found",
            "ERROR: ghcr.io/o/burnlink-api:1.0.0-rc.1: not found",
            'Error: failed to perform "FetchReference" on source: '
            "ghcr.io/ostendorf-cloud/charts/burnlink:0.1.0: not found",
            "gh: Package not found. (HTTP 404)",
            "MANIFEST_UNKNOWN: manifest unknown",
            "name unknown",
        ):
            with self.subTest(output=output), self.assertRaises(release.Missing):
                release.lookup(Recorder(fail={"x": output}), ["x"])

    def test_any_other_error_stops_the_run(self) -> None:
        for output in (
            "connection refused",
            "x509: certificate",
            "503",
            "ERROR: ghcr.io/o/burnlink-api:1.2.404: connection reset by peer",
            'exec: "docker-credential-x": executable file not found in $PATH',
            "sh: docker: not found",
            f"ERROR: ghcr.io/o/burnlink-api@{DIGEST}: not found",
        ):
            with self.subTest(output=output), self.assertRaises(subprocess.CalledProcessError):
                release.lookup(Recorder(fail={"x": output}), ["x"])

    def test_an_image_lookup_returns_none_only_when_not_found(self) -> None:
        run = Recorder(fail=ABSENT)
        self.assertIsNone(release.published_digest(run, "o", "burnlink-api", "1.0.0"))
        run = Recorder(fail={"docker buildx imagetools": "connection reset"})
        with self.assertRaises(subprocess.CalledProcessError):
            release.published_digest(run, "o", "burnlink-api", "1.0.0")


class DeniedLookupTest(unittest.TestCase):
    def test_denied_counts_as_absent_only_when_the_package_does_not_exist(self) -> None:
        run = Recorder(fail={"x": "denied: requested access to the resource is denied"})
        with self.assertRaises(release.Missing):
            release.lookup(run, ["x"], None, lambda: False)

    def test_denied_for_a_package_that_exists_is_an_error(self) -> None:
        run = Recorder(fail={"x": "denied: requested access to the resource is denied"})
        with self.assertRaises(subprocess.CalledProcessError):
            release.lookup(run, ["x"], None, lambda: True)

    def test_denied_without_a_check_is_an_error(self) -> None:
        run = Recorder(fail={"x": "denied"})
        with self.assertRaises(subprocess.CalledProcessError):
            release.lookup(run, ["x"])

    def test_status_codes_match_whole_words_only(self) -> None:
        for output in ("error 5404 upstream", "port 14040", "request id 1404abc"):
            with self.subTest(output=output), self.assertRaises(subprocess.CalledProcessError):
                release.lookup(Recorder(fail={"x": output}), ["x"])

    def test_the_package_is_asked_of_the_github_api(self) -> None:
        run = Recorder()
        self.assertTrue(release.package_exists(run, "Owner", "x/burnlink"))
        self.assertEqual(
            run.commands[0],
            ["gh", "api", "orgs/owner/packages/container/x%2Fburnlink", "--silent"],
        )
        self.assertFalse(
            release.package_exists(Recorder(fail={"gh api": "HTTP 404: Not Found"}), "o", "p")
        )
        with self.assertRaises(subprocess.CalledProcessError):
            release.package_exists(Recorder(fail={"gh api": "HTTP 500"}), "o", "p")

    def test_a_first_push_of_an_image_package_is_not_blocked_by_denied(self) -> None:
        run = Recorder(
            fail={
                "docker buildx imagetools": "denied: requested access to the resource is denied",
                "gh api": "HTTP 404: Not Found",
                "cosign verify": "no signatures found",
            }
        )
        release.release_image(run, "api", "v1.0.0", "Owner", REPO, REVISION, True, NOW)
        self.assertTrue(any(c[:3] == ["docker", "buildx", "build"] for c in run.commands))


class SigningTest(unittest.TestCase):
    def test_an_unsigned_digest_is_signed(self) -> None:
        run = Recorder(fail={"cosign verify": "Error: no signatures found"})
        release.sign_if_missing(run, "ghcr.io/o/i", DIGEST, REPO)
        self.assertEqual(run.lines()[-1], f"cosign sign --yes ghcr.io/o/i@{DIGEST}")

    def test_a_signed_digest_is_left_alone(self) -> None:
        run = Recorder()
        release.sign_if_missing(run, "ghcr.io/o/i", DIGEST, REPO)
        self.assertFalse(any(c[:2] == ["cosign", "sign"] for c in run.commands))
        self.assertIn(f"--certificate-identity {release.signer_identity(REPO)}", run.lines()[0])

    def test_another_error_of_the_check_stops_the_run(self) -> None:
        run = Recorder(fail={"cosign verify": "Error: unauthorized"})
        with self.assertRaises(subprocess.CalledProcessError):
            release.sign_if_missing(run, "ghcr.io/o/i", DIGEST, REPO)


class ReleaseImageTest(unittest.TestCase):
    def test_publish_builds_and_signs_the_digest(self) -> None:
        run = Recorder(fail=ABSENT)
        release.release_image(run, "api", "v1.0.0", "Owner", REPO, REVISION, True, NOW)
        lines = run.lines()
        build = next(c for c in run.commands if c[:3] == ["docker", "buildx", "build"])
        self.assertIn("--push", build)
        self.assertEqual(lines[-1], f"cosign sign --yes ghcr.io/owner/burnlink-api@{DIGEST}")

    def test_an_image_that_exists_is_signed_not_built_again(self) -> None:
        run = Recorder(
            {"docker buildx imagetools": DIGEST + "\n"}, {"cosign verify": "no signatures found"}
        )
        release.release_image(run, "api", "v1.0.0", "Owner", REPO, REVISION, True, NOW)
        self.assertFalse(any(c[:3] == ["docker", "buildx", "build"] for c in run.commands))
        self.assertEqual(run.lines()[-1], f"cosign sign --yes ghcr.io/owner/burnlink-api@{DIGEST}")

    def test_a_lookup_without_exactly_one_digest_builds_nothing(self) -> None:
        for output in (
            "",
            "WARNING: no digest here\n",
            f"{DIGEST}\n{DIGEST}\n",
            DIGEST[:-1] + "\n",
            DIGEST + "a\n",
        ):
            run = Recorder({"docker buildx imagetools": output})
            with self.subTest(output=output):
                with self.assertRaises(ValueError):
                    release.release_image(run, "api", "v1.0.0", "Owner", REPO, REVISION, True, NOW)
                self.assertEqual(len(run.commands), 1)
                self.assertEqual(run.commands[0][:4], ["docker", "buildx", "imagetools", "inspect"])

    def test_an_image_that_is_signed_needs_nothing(self) -> None:
        run = Recorder({"docker buildx imagetools": DIGEST + "\n"})
        release.release_image(run, "api", "v1.0.0", "Owner", REPO, REVISION, True, NOW)
        self.assertFalse(any(c[0] == "cosign" and c[1] == "sign" for c in run.commands))

    def test_without_publish_only_a_build_runs(self) -> None:
        run = Recorder()
        release.release_image(run, "app", "v1.0.0", "Owner", REPO, REVISION, False, NOW)
        self.assertEqual(len(run.commands), 1)
        self.assertNotIn("--push", run.commands[0])

    def test_a_bad_tag_runs_nothing(self) -> None:
        run = Recorder()
        with self.assertRaises(ValueError):
            release.release_image(run, "api", "main", "o", REPO, REVISION, True, NOW)
        self.assertEqual(run.commands, [])


class ChartVersionTest(unittest.TestCase):
    CHART = 'apiVersion: v2\nname: burnlink\nversion: 1.0.0\nappVersion: "1.0.0"\n'

    def test_reads_both_versions(self) -> None:
        self.assertEqual(release.chart_versions(self.CHART), ("1.0.0", "1.0.0"))

    def test_the_tag_must_equal_both(self) -> None:
        release.check_chart_versions(self.CHART, "1.0.0")
        with self.assertRaises(ValueError):
            release.check_chart_versions(self.CHART, "1.0.1")
        with self.assertRaises(ValueError):
            release.check_chart_versions(self.CHART.replace('"1.0.0"', '"0.9.0"'), "1.0.0")

    def test_a_chart_without_versions_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            release.chart_versions("name: x\n")

    def test_the_chart_of_the_repository_is_a_release_the_script_can_read(self) -> None:
        text = release.CHART_FILE.read_text()
        version, app_version = release.chart_versions(text)
        self.assertEqual(version, app_version)


CHART_AT_TAG = "git show refs/tags/v1.0.0:charts/burnlink/Chart.yaml"


class VerifyTagTest(unittest.TestCase):
    PACKAGE = {"git show refs/tags/v1.0.0:package.json": '{"version": "1.0.0"}'}
    CHART = {CHART_AT_TAG: 'version: 1.0.0\nappVersion: "1.0.0"\n'}

    def answers(self, **extra: str) -> dict[str, str]:
        return {**self.PACKAGE, **self.CHART, **extra}

    def test_a_good_tag_passes_without_looking_for_the_release(self) -> None:
        run = Recorder(self.answers())
        release.verify_tag(run, "v1.0.0")
        self.assertEqual(run.commands[0][:3], ["git", "merge-base", "--is-ancestor"])
        self.assertFalse(any(c[0] == "gh" for c in run.commands))

    def test_a_tag_that_is_not_on_main_is_refused_before_anything_else(self) -> None:
        run = Recorder(fail={"git merge-base": ""})
        with self.assertRaises(ValueError):
            release.verify_tag(run, "v1.0.0", True)
        self.assertEqual(run.lines(), ["git merge-base --is-ancestor refs/tags/v1.0.0 origin/main"])

    def test_a_manual_run_needs_a_release_for_the_tag(self) -> None:
        run = Recorder(self.answers(**{"gh release list": "v0.9.0\nv1.0.0\n"}))
        release.verify_tag(run, "v1.0.0", True)
        run = Recorder(self.answers(**{"gh release list": "v0.9.0\n"}))
        with self.assertRaises(ValueError):
            release.verify_tag(run, "v1.0.0", True)

    def test_a_package_that_does_not_match_the_tag_is_refused(self) -> None:
        run = Recorder(
            {**self.CHART, "git show refs/tags/v1.0.0:package.json": '{"version": "0.0.0"}'}
        )
        with self.assertRaises(ValueError):
            release.verify_tag(run, "v1.0.0")

    def test_a_chart_that_does_not_match_the_tag_is_refused(self) -> None:
        wrong = {CHART_AT_TAG: "version: 0.0.0\nappVersion: 0.0.0\n"}
        run = Recorder({**self.PACKAGE, **wrong})
        with self.assertRaisesRegex(ValueError, "Chart.yaml"):
            release.verify_tag(run, "v1.0.0")

    def test_a_chart_with_one_wrong_version_is_refused(self) -> None:
        wrong = {CHART_AT_TAG: 'version: 1.0.0\nappVersion: "0.9.0"\n'}
        run = Recorder({**self.PACKAGE, **wrong})
        with self.assertRaises(ValueError):
            release.verify_tag(run, "v1.0.0")

    def test_the_chart_is_read_at_the_tag(self) -> None:
        run = Recorder(self.answers())
        release.verify_tag(run, "v1.0.0")
        self.assertIn(CHART_AT_TAG, run.lines())


class FailingPushes(Recorder):
    """A registry that refuses the first `count` pushes of a chart, as ghcr does for the first
    push of a new package. After a refused push the chart is still not there."""

    def __init__(self, count: int, answers: dict[str, str], fail: dict[str, str]) -> None:
        super().__init__(answers, fail)
        self.refusals = count

    def __call__(
        self, command: Sequence[str], env: Mapping[str, str] | None, stdin: str | None
    ) -> str:
        if list(command)[:2] == ["helm", "push"] and self.refusals > 0:
            self.refusals -= 1
            self.commands.append(list(command))
            self.envs.append(env)
            raise subprocess.CalledProcessError(1, list(command), output="Error: not found")
        return super().__call__(command, env, stdin)


class ReleaseChartTest(unittest.TestCase):
    def run_chart(self, run: Recorder, publish: bool, chart_version: str = "1.0.0") -> None:
        self.sleeps: list[float] = []
        with tempfile.TemporaryDirectory() as tmp:
            chart = Path(tmp) / "Chart.yaml"
            chart.write_text(f"version: {chart_version}\nappVersion: {chart_version}\n")
            release.release_chart(
                run,
                "v1.0.0",
                "Owner",
                REPO,
                publish,
                Path(tmp) / "dist",
                chart,
                self.sleeps.append,
            )

    def test_packages_without_overriding_the_versions(self) -> None:
        run = Recorder()
        self.run_chart(run, False)
        self.assertEqual(len(run.commands), 1)
        self.assertNotIn("--version", run.commands[0])

    def test_a_chart_that_does_not_match_the_tag_is_never_packaged(self) -> None:
        run = Recorder()
        with self.assertRaises(ValueError):
            self.run_chart(run, False, "0.0.0")
        self.assertEqual(run.commands, [])

    def test_publish_pushes_to_the_lower_case_path_and_signs_the_digest(self) -> None:
        run = Recorder({"helm push": f"Digest: {DIGEST}\n"}, ABSENT)
        self.run_chart(run, True)
        lines = run.lines()
        push = next(line for line in lines if line.startswith("helm push"))
        self.assertTrue(push.endswith("oci://ghcr.io/owner/charts"))
        self.assertEqual(lines[-1], f"cosign sign --yes ghcr.io/owner/charts/burnlink@{DIGEST}")

    def test_the_login_of_the_docker_action_is_used_and_no_token_is_handled(self) -> None:
        run = Recorder({"helm push": f"Digest: {DIGEST}\n"}, ABSENT)
        self.run_chart(run, True)
        self.assertFalse(any(c[:3] == ["helm", "registry", "login"] for c in run.commands))
        helm_envs = [
            e
            for c, e in zip(run.commands, run.envs, strict=True)
            if c[0] == "helm" and c[1] in ("pull", "push")
        ]
        self.assertTrue(helm_envs)
        self.assertTrue(
            all(e and e["HELM_REGISTRY_CONFIG"].endswith(".docker/config.json") for e in helm_envs)
        )

    def test_a_chart_that_exists_is_only_signed_when_unsigned(self) -> None:
        run = Recorder(
            {"helm pull": f"Pulled: x\nDigest: {DIGEST}\n"},
            {"cosign verify": "no signatures found"},
        )
        self.run_chart(run, True)
        self.assertFalse(any(c[:2] == ["helm", "push"] for c in run.commands))
        self.assertEqual(
            run.lines()[-1], f"cosign sign --yes ghcr.io/owner/charts/burnlink@{DIGEST}"
        )

    def test_a_chart_that_is_signed_needs_nothing(self) -> None:
        run = Recorder({"helm pull": f"Digest: {DIGEST}\n"})
        self.run_chart(run, True)
        self.assertFalse(any(c[:2] == ["cosign", "sign"] for c in run.commands))

    def test_another_error_of_the_registry_stops_the_run(self) -> None:
        run = Recorder(fail={"helm pull": "Error: unauthorized"})
        with self.assertRaises(subprocess.CalledProcessError):
            self.run_chart(run, True)
        self.assertFalse(any(c[:2] == ["helm", "push"] for c in run.commands))

    def test_a_refused_first_push_is_tried_again_after_a_wait(self) -> None:
        run = FailingPushes(1, {"helm push": f"Digest: {DIGEST}\n"}, ABSENT)
        self.run_chart(run, True)
        self.assertEqual(len([c for c in run.commands if c[:2] == ["helm", "push"]]), 2)
        self.assertEqual(self.sleeps, [release.CHART_PUSH_WAIT_SECONDS])
        self.assertEqual(
            run.lines()[-1], f"cosign sign --yes ghcr.io/owner/charts/burnlink@{DIGEST}"
        )

    def test_a_push_that_is_refused_every_time_fails_the_run(self) -> None:
        run = FailingPushes(99, {}, ABSENT)
        with self.assertRaises(subprocess.CalledProcessError):
            self.run_chart(run, True)
        pushes = [c for c in run.commands if c[:2] == ["helm", "push"]]
        self.assertEqual(len(pushes), release.CHART_PUSH_ATTEMPTS)
        self.assertFalse(any(c[:2] == ["cosign", "sign"] for c in run.commands))


class RevisionTest(unittest.TestCase):
    def test_the_revision_is_the_full_hash(self) -> None:
        self.assertEqual(
            release.git_revision(Recorder({"git rev-parse": REVISION + "\n"})), REVISION
        )
        with self.assertRaises(ValueError):
            release.git_revision(Recorder({"git rev-parse": "abc1234\n"}))


ARCHIVE_NAMES = [
    "burnlink_darwin_amd64.tar.gz",
    "burnlink_darwin_arm64.tar.gz",
    "burnlink_linux_amd64.tar.gz",
    "burnlink_linux_arm64.tar.gz",
    "burnlink_windows_amd64.zip",
    "burnlink_windows_arm64.zip",
]
CHECKSUMS = "burnlink_1.0.0_checksums.txt"
ASSETS = [*ARCHIVE_NAMES, CHECKSUMS, f"{CHECKSUMS}.sigstore.json"]


class Builder(Recorder):
    """A runner whose goreleaser writes the files into dist/ of its directory."""

    def __init__(
        self,
        state: str = "true\n",
        files: Sequence[str] = ASSETS,
        fail: dict[str, str] | None = None,
    ) -> None:
        super().__init__({"gh release view": state}, fail)
        self.files = files
        self.directories: list[Path] = []

    def __call__(
        self,
        command: Sequence[str],
        env: Mapping[str, str] | None,
        stdin: str | None,
        cwd: Path | None = None,
    ) -> str:
        output = super().__call__(command, env, stdin, cwd)
        if command[0] == "goreleaser":
            assert cwd is not None
            self.directories.append(cwd)
            (cwd / "dist").mkdir(parents=True)
            for name in self.files:
                (cwd / "dist" / name).write_text(name)
        return output


class ReleaseAssetsTest(unittest.TestCase):
    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.attest = Path(tmp.name) / "attest"

    def tree(self, run: Recorder) -> str:
        add = next(c for c in run.commands if c[:3] == ["git", "worktree", "add"])
        self.assertEqual(add[-1], "refs/tags/v1.0.0")
        return add[-2]

    def test_builds_in_a_worktree_of_the_tag_and_attaches_eight_files(self) -> None:
        run = Builder()
        self.assertTrue(release.release_assets(run, "v1.0.0", self.attest))
        tree = self.tree(run)
        build = run.lines().index("goreleaser release --clean --skip=announce,validate,publish")
        self.assertEqual(run.envs[build], {"GORELEASER_CURRENT_TAG": "v1.0.0"})
        self.assertEqual(run.directories, [Path(tree)])
        upload = next(c for c in run.commands if c[:3] == ["gh", "release", "upload"])
        self.assertEqual(upload[3], "v1.0.0")
        self.assertEqual(upload[-1], "--clobber")
        self.assertEqual(upload[4:-1], [str(Path(tree) / "dist" / name) for name in ASSETS])
        self.assertEqual(run.lines()[-1], f"git worktree remove --force {tree}")
        self.assertEqual(
            sorted(p.name for p in self.attest.iterdir()), sorted([*ARCHIVE_NAMES, CHECKSUMS])
        )

    def test_every_missing_file_stops_before_the_upload(self) -> None:
        for missing in ASSETS:
            run = Builder(files=[name for name in ASSETS if name != missing])
            with self.subTest(missing=missing):
                with self.assertRaisesRegex(ValueError, missing.replace(".", r"\.")):
                    release.release_assets(run, "v1.0.0", self.attest)
                self.assertFalse(any(c[:3] == ["gh", "release", "upload"] for c in run.commands))
                self.assertEqual(run.commands[-1][:3], ["git", "worktree", "remove"])

    def test_a_public_release_is_left_alone(self) -> None:
        run = Builder(state="false\n")
        self.assertFalse(release.release_assets(run, "v1.0.0", self.attest))
        self.assertEqual(run.lines(), ["gh release view v1.0.0 --json isDraft --jq .isDraft"])
        self.assertFalse(self.attest.exists())

    def test_an_unreadable_state_fails(self) -> None:
        for state in ("", "null\n", "HTTP 500\n"):
            run = Builder(state=state)
            with self.subTest(state=state), self.assertRaises(ValueError):
                release.release_assets(run, "v1.0.0", self.attest)
            self.assertEqual(len(run.commands), 1)
        run = Builder(fail={"gh release view": "release not found"})
        with self.assertRaises(subprocess.CalledProcessError):
            release.release_assets(run, "v1.0.0", self.attest)

    def test_the_worktree_is_removed_after_a_failed_build(self) -> None:
        run = Builder(fail={"goreleaser": "boom"})
        with self.assertRaises(subprocess.CalledProcessError):
            release.release_assets(run, "v1.0.0", self.attest)
        self.assertEqual(run.lines()[-1], f"git worktree remove --force {self.tree(run)}")

    def test_the_step_refuses_to_run_outside_the_workflow(self) -> None:
        with mock.patch.dict(os.environ, {}, clear=True):
            self.assertEqual(release.main(["release.py", "assets"]), 1)

    def test_the_workflow_hears_whether_there_is_something_to_attest(self) -> None:
        output = self.attest.parent / "output"
        env = {
            "GITHUB_ACTIONS": "true",
            "GITHUB_WORKFLOW": "release",
            "RELEASE_TAG": "v1.0.0",
            "ATTEST_DIR": str(self.attest),
            "GITHUB_OUTPUT": str(output),
        }
        with (
            mock.patch.dict(os.environ, env, clear=True),
            mock.patch.object(release, "subprocess_runner", Builder(state="false\n")),
        ):
            self.assertEqual(release.main(["release.py", "assets"]), 0)
        self.assertEqual(output.read_text(), "attest=false\n")


class MainTest(unittest.TestCase):
    def test_publishing_outside_the_workflow_fails_with_one(self) -> None:
        keep = {k: os.environ.pop(k, None) for k in ("GITHUB_ACTIONS", "GITHUB_WORKFLOW")}
        try:
            self.assertEqual(release.main(["release.py", "--publish", "image", "api"]), 1)
            self.assertEqual(release.main(["release.py", "publish"]), 1)
            self.assertEqual(release.main(["release.py", "verify-release"]), 1)
        finally:
            for key, value in keep.items():
                if value is not None:
                    os.environ[key] = value


if __name__ == "__main__":
    unittest.main()
