<div align="center">

<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/wordmark-dark.svg">
    <img src=".github/assets/wordmark.svg" alt="burnlink" height="48">
  </picture>
</h1>

**Share a secret through a link that works once: the browser encrypts it, the server hands it out one time and cannot read it**

[![License](https://img.shields.io/badge/license-Apache--2.0-b8401a?style=flat-square&labelColor=24292f)](LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/ostendorf-cloud/burnlink/check.yaml?label=CI&style=flat-square&labelColor=24292f)](https://github.com/ostendorf-cloud/burnlink/actions/workflows/check.yaml)
[![Scorecard](https://img.shields.io/ossf-scorecard/github.com/ostendorf-cloud/burnlink?label=scorecard&style=flat-square&labelColor=24292f&color=b8401a)](https://scorecard.dev/viewer/?uri=github.com/ostendorf-cloud/burnlink)

**[📖 Docs](https://docs.burnlink.de)** · **[🤝 Contributing](CONTRIBUTING.md)** · **[🔒 Security](SECURITY.md)** · **[🧭 Decisions](decisions)**

</div>

---

## ✨ What it is

burnlink is the service behind burnlink.de. You type a secret or attach a file, and your browser encrypts it. The server stores only the encrypted result. You get a link and send it to one person. The first person who opens the link and presses the button gets the secret, and the server deletes it in the same step. You can also ask for a secret: a request link takes one reply, which only the browser that made the link can read.

- **The server cannot read your secret.** The key lives in the part of the link after the `#`, which a browser never sends to a server.
- **A preview does not burn the link.** The page asks the server whether the secret is still there, which takes nothing. It opens the secret only when the reader presses the button.
- **A passphrase adds a second factor.** The recipient needs it besides the link, and the server never has it.
- **A file works as well as a text.** The name and the type of the file are encrypted with it.
- **No tracking.** No third party sees a visit, nothing counts a visit, and the page sets no cookie.

Other one time secret services make the same promise. The difference here is that the whole thing is small enough to read and to run yourself: one API of a few packages, one static page, one Valkey.

## 📋 What you need

- A container engine (Podman or Docker) with Compose, or [mise](https://mise.jdx.dev) to build from source.
- A Valkey or Redis server for the API. Compose starts one.

## 🚀 Quick start

```sh
git clone https://github.com/ostendorf-cloud/burnlink && cd burnlink
mise install
task up      # builds the images and starts Valkey, the API, the app and the docs
```

Open <http://localhost:3000>, and the docs on <http://localhost:3100>. `task down` stops everything. `task dev` runs the API, the web app and the docs with reload instead.

## ⌨️ Command line

The program `burnlink` creates and opens links from a terminal. It encrypts and decrypts on your computer, in the same format as the web app. Each release after 0.1.0 has one archive per system on the [release page](https://github.com/ostendorf-cloud/burnlink/releases/latest): `burnlink_<os>_<arch>.tar.gz` for `linux` and `darwin`, `burnlink_windows_<arch>.zip` for Windows, with `amd64` or `arm64` as `<arch>`. Unpack it and put the program on your `PATH`.

Verify a download with `cosign` 3 or newer and the GitHub CLI `gh`. Put the version without the leading `v` in place of `<version>`.

```sh
cosign verify-blob burnlink_<version>_checksums.txt \
  --bundle burnlink_<version>_checksums.txt.sigstore.json \
  --certificate-identity https://github.com/ostendorf-cloud/burnlink/.github/workflows/release.yaml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing --check burnlink_<version>_checksums.txt
gh attestation verify burnlink_<os>_<arch>.tar.gz --repo ostendorf-cloud/burnlink
```

The first command proves that the release workflow made the checksums file, the second that your archive is listed in it and the third that a workflow of this repository built the archive. A release can lack the attestation, because a failed one does not stop the release.

```sh
burnlink create < secret.txt   # prints the link
burnlink open                  # asks for the link
```

All commands and flags are on the docs page [Command line](https://docs.burnlink.de/en-US/reference/command-line).

## ☸️ Kubernetes

The Helm chart `charts/burnlink` runs both images on one host: `/api` goes to the API and every other path to the app. It needs a Valkey that you run, and an ingress controller or a Gateway that routes `/api`. Each [release](https://github.com/ostendorf-cloud/burnlink/releases) publishes the chart as an OCI artifact next to the images, with the same version. Put that version in place of `<version>`, without the leading `v`.

```sh
helm install burnlink oci://ghcr.io/ostendorf-cloud/charts/burnlink \
  --version <version> --namespace burnlink --create-namespace \
  --set valkey.address=valkey.valkey.svc:6379 \
  --set host=burnlink.example.com --set ingressEnabled=true
```

Set `api.trustedProxies` to the range of your ingress controller, or the rate limit counts every client as one address. The values, the Valkey password Secret and the NetworkPolicy are in the [chart README](charts/burnlink/README.md).

## 🔐 What the server can and cannot see

The page encrypts in the browser with WebCrypto: a 32 byte link key goes through HKDF-SHA-256 (info `burnlink.de v1 aes-256-gcm`) into an AES-256-GCM key. With a passphrase, PBKDF2-SHA-256 with 600000 iterations and a 16 byte salt adds its output to the key material. The plaintext is padded to blocks of 256 bytes. The link is `/<language>/s#<id>.<key>`, where `<language>` is `en-US` or `de-DE`.

| The server sees | The server never receives |
|---|---|
| The ciphertext and its size in blocks of 256 bytes | The plaintext |
| The id and the expiry | The link key and the passphrase |
| The browser of a request while it runs, and the address until `RATE_LIMIT_PER` after the last request | The name and the type of a file |
| For a request link: the id, a hash of the token of the owner, the expiry and the sealed reply | The private key of a request link |
| For a notification: the URL, label and signing secret of the webhook or the mail address, readable until the secret is opened or expires | |

What the server guarantees:

- Opening a secret reads and deletes it in one atomic step (`GETDEL`). Of any number of calls, at most one gets it. When the reply is lost on the way, nobody may have received it. An old copy of the store that is restored can bring an opened link back, so do not back up the store.
- A secret that is unknown, expired, already opened or malformed gets one answer: `404` with a fixed body. Every other path under `/api/v1/secrets` gets the same answer. The same holds for requests and replies under `/api/v1/requests`, and for a wrong token.
- Every answer of the API carries `Cache-Control: no-store` and `Referrer-Policy: no-referrer`.
- A lifetime outside the limits is refused with `400`, never changed. The size limit holds while the body is read. A request needs the JSON content type, and a request from another site gets `403`.
- The log holds the route of a request and no id and no address.
- The page has a strict content security policy: scripts and styles only from its own origin, inline scripts only by hash, no `unsafe-inline` and no `unsafe-eval`. `connect-src` is `'self'`, plus the origin of the API when `STATIC_SERVER_VAR_API_URL` names one.

What stays open:

- The browser history of the recipient keeps the link, key included. The page removes the key from the address bar after a reveal, not from the history.
- A weak passphrase can be guessed offline by anyone who has the link and the stored payload.
- A server that was taken over could serve changed code. Encryption in a browser is worth as much as the delivery of the page.

The same text is on the page `/en-US/security` of the app.

## ⚙️ Settings

The API reads its settings from the environment. Only `STORE_ADDR` is required. A secret setting also reads `<NAME>_FILE`, the path of a file that holds the value.

| Setting | Default | Description |
|---|---|---|
| `ADDR` | `:8080` | Where the API listens. |
| `METRICS_ADDR` | `:9090` | Where `/healthz`, `/readyz` and `/metrics` listen. It must differ from `ADDR`. Keep it off the public network. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. Logs are JSON. |
| `STORE_ADDR` | none | `host:port` of Valkey or Redis. Required. |
| `STORE_USERNAME` | none | The ACL user of the store. Reads `STORE_USERNAME_FILE` too. It needs `SET`, `GETDEL`, `EXISTS` and `PING` on the keys `secret:*`, and on `notify:*` when a notification channel is on. |
| `STORE_PASSWORD` | none | The password of the store. Reads `STORE_PASSWORD_FILE` too. |
| `STORE_TLS` | `false` | Connect to the store over TLS. |
| `TRUSTED_PROXIES` | none | Addresses or networks of the proxies in front of the API, such as `10.0.0.0/8`. The rate limit reads `X-Forwarded-For` only from them. Without it the limit counts the address of the connection. |
| `ALLOWED_ORIGINS` | none | Origins of a page on another host, such as `http://localhost:3000`. The page and the API normally share one host and need none. |
| `SECRET_MAX_BYTES` | `1048576` | The largest ciphertext, decoded. At most 64 MiB. |
| `SECRET_LIFETIME_MIN` | `1m` | The shortest lifetime. Units `s`, `m`, `h`, `d`. |
| `SECRET_LIFETIME_MAX` | `7d` | The longest lifetime. At most `30d`. |
| `SECRET_LIFETIME_DEFAULT` | `24h` | The lifetime when the request names none. |
| `RATE_LIMIT_BURST` | `10` | Requests of one IPv4 address or one IPv6 /64 that go through at once, counted by each API process on its own. |
| `RATE_LIMIT_PER` | `1m` | The time in which the whole burst is refilled. With the defaults that is one request every 6 seconds. |

A sender can ask to be told when a secret is opened. Both channels are off by default, see [the guide](docs/02.guides/6.get-notified.md).

| Setting | Default | Description |
|---|---|---|
| `NOTIFY_WEBHOOK_ENABLED` | `false` | Let a sender ask for a webhook. |
| `NOTIFY_WEBHOOK_ALLOW_PRIVATE` | `false` | Let a webhook go to the private networks. |
| `NOTIFY_MAIL_ENABLED` | `false` | Let a sender ask for a mail. It needs `SMTP_ADDR` and `SMTP_FROM`. |
| `SMTP_ADDR`, `SMTP_FROM` | none | `host:port` of the mail server and the sender of the mails. |
| `SMTP_TLS` | `starttls` | `starttls`, `tls` or `none`. |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | none | The login. Both read `_FILE` too. |

The app image is `static-server`. `STATIC_SERVER_VAR_API_URL` sets the origin of the API when it is not the origin of the page. Without it the page calls its own origin, where a proxy routes `/api` to the API. `STATIC_SERVER_VAR_IMPRINT_URL` and `STATIC_SERVER_VAR_PRIVACY_URL` are the addresses of the imprint and the privacy policy: the pages `/imprint` and `/privacy` of the app, or pages of your own. Without one, the footer leaves the link out. In the chart they are `app.imprintUrl` and `app.privacyUrl`. The two pages of the app show their text once the operator settings `STATIC_SERVER_VAR_OPERATOR_*` are set. Their shared legal texts are all rights reserved and describe the sites of their author, so an installation of your own links pages of its own. All settings are on the docs page [The app image](https://docs.burnlink.de/en-US/reference/app-image).

## 🤝 Contributing

Building, the checks and the commit rules are in [CONTRIBUTING.md](CONTRIBUTING.md).

## 📄 License

[Apache-2.0](LICENSE), except the legal text of the privacy page below `apps/app/app/legal/`, which is content with all rights reserved, see [NOTICE](NOTICE).
