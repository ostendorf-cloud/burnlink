# Contributing

## Set up

```sh
mise install
git config core.hooksPath hooks/git
```

The commit hook needs `python3` on the path.

## Run it locally

You need a container engine with Compose for Valkey and Mailpit. Run `export COMPOSE="docker compose"` when you use
Docker. The default is `podman compose`.

```sh
task dev     # Valkey and Mailpit through Compose, the API, the web app and the docs, all with reload
task up      # build the images and run Valkey, Mailpit, the API, the app and the docs
task down    # stop
```

Valkey listens on port 6379 and Mailpit accepts SMTP on port 1025. Both notification channels are on locally. Mailpit takes every mail and shows it on
<http://localhost:8025>.

`task dev` serves the app on <http://localhost:3000>, the docs on <http://localhost:3100>, the API on
`http://localhost:8080` and the metrics on `http://localhost:9090`. The root of the docs leads to
`/en-US`. The dev server of the app forwards `/api` to the API, so the
page and the API share one origin, as in production. `task up` serves the built images on the same
ports. There the app calls the API on its port and the API names the app in `ALLOWED_ORIGINS`.

## Documentation

The docs are `docs/` in English and `docs/de/` in German, built by `apps/docs` and published as the
image `burnlink-docs`. Write every page in both languages, with the same file name, the same
sections and the same links. Every page has `title`, `description` and `icon` and no `#` heading.
Use `example.com` for hosts in examples. A change a user can see changes the pages in the same
pull request.

## Checks

```sh
task check
```

Each check is its own task named `check:<name>`. CI runs one job per check, named like the check.
Each job is a required status of `main`, except `goreleaser`
and `release-build`.

- `check:go-test` starts Valkey through Compose and runs the tests of the store against it
  (`STORE_TEST_ADDR`). Without that variable those tests are skipped.
- `check:docs-i18n` fails when a page has no twin in the other language or a translation loses a
  heading, a code block or a link. `check:docs-build` and `check:docs-links` build the site and fail
  on a broken link or a link without `/en-US` or `/de-DE`.
- `check:web-e2e` serves the static build with `static-server`, the server of the app image, and runs
  Chromium against a mock API. `check:image-run` checks the built images with the real API.
- `check:gitignore` fails when the `.gitignore` differs from the stacks in its managed region.
  `task gitignore:sync` renders the region again after a tool update. Add own lines below the
  region, with a comment that says why.
- `check:goreleaser` checks `.goreleaser.yaml`. `check:release-build` builds the six archives of
  the program `burnlink` and their checksums file into `dist/`, without signing.
- `check:generate` and `check:web-generate` fail when the generated code is stale. Run
  `task generate`. It also writes `charts/burnlink/README.md` with `helm-docs`, and
  `check:chart-docs` fails when that file is stale.
- `check:chart-lint`, `check:chart-unittest` and `check:chart-kubeconform` check the chart in
  `charts/burnlink`. `check:chart-install` installs it into a k3s cluster that enforces
  NetworkPolicy, with Valkey behind a policy, so it needs a container engine that runs a
  privileged container. It builds the images first.

## Changing the format of a secret

The payload format is shared by `internal/payload` and `apps/app/app/utils/crypto.ts`. Read the
record in `decisions/` first. A change needs a new version and new vectors in `testdata/format`,
and both sides must pass them.

## Commits and pull requests

- Conventional Commit: `type(scope): subject`, at most 72 characters.
- Every commit is signed and has a `Signed-off-by` line: `git commit -s -S`.
- Three checks guard this: `commit-subjects` (the subject form), `commit-signoff` (the
  `Signed-off-by` line) and `commit-signatures` (GitHub reports every commit as verified).
- One feature per pull request, with its tests and its documentation.
- Pull requests are squash merged.

## Releases

Releases are cut with `release-me`. It keeps one release pull request open with the next version
and the changelog. Merging that pull request tags the commit and creates the release as a draft.
The workflow `release` builds `ghcr.io/ostendorf-cloud/burnlink-api`,
`ghcr.io/ostendorf-cloud/burnlink-app` and `ghcr.io/ostendorf-cloud/burnlink-docs` in separate
jobs for `linux/amd64` and `linux/arm64`. Each runs on a native runner. The shared workflow
checks both platform manifests and their attestations before signing the combined image index
with keyless Cosign. The index includes an SBOM and provenance attestation for each platform.
The workflow also publishes the chart and attaches the archives of the program `burnlink`, their
checksums file and the signature of that file, built and signed by `goreleaser`. The release becomes
public only when the images, the chart and these files are there. After a stable release becomes
the latest public release on GitHub, the workflow moves the `latest` image tags to its signed
digests. `task release:next` shows the next version.

The `image-build` pull request workflow builds all three images on both native runners using
a read-only token. Check its six platform jobs for the build results.

Run `task image:multiarch` to build the API, app and docs locally for `linux/amd64` and
`linux/arm64`. Use a Docker Buildx builder that supports both platforms. On a
single-architecture builder, the other platform can run through QEMU. The task keeps the results
in the local BuildKit cache and skips pushing and signing.

For new image signatures, use the certificate identity
`https://github.com/ostendorf-cloud/workflows/.github/workflows/common-image.yaml@276a8791650b0023834d02d721ac3f2cc8f06e9b`.
Use the workflow commit pinned in the caller for the release you are verifying. For older images
signed by Burnlink's release workflow, use
`https://github.com/ostendorf-cloud/burnlink/.github/workflows/release.yaml@refs/heads/main`.
Both use the issuer `https://token.actions.githubusercontent.com` and the Burnlink repository
and `refs/heads/main` as the caller.

The version is the `version` of `package.json`. The workflow needs the variable
`GH_APP_RELEASE_CLIENT_ID` and the secret `GH_APP_RELEASE_PRIVATE_KEY` of a GitHub App with write
access to contents, pull requests and issues. Until they exist, the release job is skipped.

After the first release the owner makes the packages `burnlink-api`, `burnlink-app` and `burnlink-docs` public in the
package settings, because the cluster pulls them without a pull secret.

To recover a partial image publish, use **Re-run failed jobs** on the original release run
while its platform digest artifacts are available. For legacy images, use the original release run
that signed them with Burnlink's workflow. You can also dispatch the workflow on protected `main`
with an existing tag on `main` that has a GitHub release. A fresh dispatch rebuilds the images.
It can publish a missing version and fails if an existing version has a different index digest.
`--publish` steps refuse to run outside the release workflow.
