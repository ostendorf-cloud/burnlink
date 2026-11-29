# burnlink

Helm chart for burnlink: a Go service serving an embedded Vue single page application, with
health, readiness and metrics on a second, administrative listener.

## Install

```sh
helm install burnlink charts/burnlink --set config.store.addr=valkey:6379
```

## Values

| Key | Description | Default |
| --- | --- | --- |
| `replicaCount` | Number of pod replicas | `1` |
| `image.repository` | Container image | `ghcr.io/ostendorf-cloud/burnlink` |
| `image.tag` | Image tag, defaults to the chart's `appVersion` | `""` |
| `service.port` | Public HTTP port | `8080` |
| `service.adminPort` | Admin port: health, readiness, metrics | `8081` |
| `ingress.enabled` | Expose the public port through an Ingress | `false` |
| `httpRoute.enabled` | Expose the public port through a Gateway API HTTPRoute | `false` |
| `config.store.addr` | Store address, `host:port`, wired into `STORE_ADDR`. Required | `""` |
| `config.store.tls` | Connect to the store over TLS, wired into `STORE_TLS` | `false` |
| `existingSecret.name` | Existing Secret holding the store credentials | `""` |
| `existingSecret.usernameKey` | Key of the store username in that Secret | `""` |
| `existingSecret.passwordKey` | Key of the store password in that Secret | `""` |
| `config.trustedProxies` | CIDRs whose `X-Forwarded-For` entry is trusted, wired into `TRUSTED_PROXIES` | `""` |
| `config.secrets.maxBytes` | Largest ciphertext in bytes, wired into `SECRET_MAX_BYTES` | unset, application default `1048576` |
| `config.secrets.lifetimeMin` | Shortest lifetime a sender may ask for, wired into `SECRET_LIFETIME_MIN` | unset, application default `1m` |
| `config.secrets.lifetimeMax` | Longest lifetime, wired into `SECRET_LIFETIME_MAX` | unset, application default `7d` |
| `config.secrets.lifetimeDefault` | Lifetime used when none is asked for, wired into `SECRET_LIFETIME_DEFAULT` | unset, application default `24h` |
| `config.rateLimit.burst` | Requests per client address at once, wired into `RATE_LIMIT_BURST` | unset, application default `10` |
| `config.rateLimit.per` | Period over which the burst refills, wired into `RATE_LIMIT_PER` | unset, application default `1m` |
| `config.siteUrl` | Public origin of the site, wired into `SITE_URL`. Base of sitemap, robots.txt and canonical links; its bare host is reported to Umami | `""`, application default `https://burnlink.de` |
| `config.umami.url` | Base URL of the Umami instance, wired into `UMAMI_URL`. Not a secret | `""`, counting off |
| `config.umami.websiteId` | UUID of the website in Umami, wired into `UMAMI_WEBSITE_ID`. Not a secret | `""`, counting off |
| `mail.smtpAddr` | Relay `host:port`, wired into `MAIL_SMTP_ADDR`. Empty turns the pickup mail off | `""`, mail off |
| `mail.from` | Sender address of every mail, wired into `MAIL_FROM`. Required with `mail.smtpAddr` | `""` |
| `mail.implicitTls` | Speak TLS from the first byte, as on port 465, wired into `MAIL_SMTP_IMPLICIT_TLS` | `false`, STARTTLS |
| `mail.maxPerHour` | Mails the whole application sends in an hour, 1 to 10000, wired into `MAIL_MAX_PER_HOUR` | unset, application default `60` |
| `mail.budgetKey.name` | Existing Secret holding the HMAC key of the mail budget. Required with `mail.smtpAddr` | `""` |
| `mail.budgetKey.key` | Key of the HMAC key in that Secret, 64 hex characters. Required with `mail.smtpAddr` | `""` |
| `mail.existingSecret.name` | Existing Secret holding the relay login | `""`, no login |
| `mail.existingSecret.usernameKey` | Key of the relay username in that Secret | `""` |
| `mail.existingSecret.passwordKey` | Key of the relay password in that Secret | `""` |

Page view counting is off unless `config.umami.url` and `config.umami.websiteId` are both set.
Setting one alone fails the render. With none of them set the
release works as before. The schema accepts a plain `http` `config.umami.url`, but the
application refuses it at startup unless the host is `localhost`, a loopback address or a name
inside the cluster.

The pickup mail is off while `mail.smtpAddr` is empty. Turning it on needs `mail.smtpAddr`,
`mail.from` and `mail.budgetKey`. The schema rejects each of these alone, and rejects any other
`mail.*` value while `mail.smtpAddr` is empty, like the service's own startup check. The relay
connection always uses TLS: STARTTLS by default, implicit TLS with `mail.implicitTls`.

The mail settings that are secret never appear as values. Create the Secrets yourself. The chart
mounts each as files and passes only the paths:

- `mail.budgetKey` names the Secret and the key holding the HMAC key of the mail budget. It is
  wired into `MAIL_BUDGET_KEY_FILE`. The service accepts exactly 64 hex characters, which is 32
  random bytes, and refuses an all zero key. Every pod needs the same key, so one Secret serves
  all replicas. Make a key with `openssl rand -hex 32` and store it in the secret manager that
  backs the Secret. The service refuses a shorter or longer value, or one that is not hex, at
  startup.
- `mail.existingSecret` names the relay login. It is optional and wired into
  `MAIL_SMTP_USERNAME_FILE` and `MAIL_SMTP_PASSWORD_FILE`. Set both keys or neither, a single key
  fails the render, as does a key without a Secret name or a Secret name without a key.

```sh
helm install burnlink charts/burnlink \
  --set config.store.addr=valkey:6379 \
  --set mail.smtpAddr=smtp.example.org:587 \
  --set mail.from=burnlink@example.org \
  --set mail.budgetKey.name=burnlink-mail-budget \
  --set mail.budgetKey.key=hmac \
  --set mail.existingSecret.name=burnlink-mail \
  --set mail.existingSecret.usernameKey=username \
  --set mail.existingSecret.passwordKey=password
```

The chart creates no NetworkPolicy, so it opens no egress to the relay port. A cluster that
denies egress by default needs a rule for `mail.smtpAddr` from outside this chart. The mail
budget of `mail.maxPerHour` is one limit for the whole application. The pods count in the store,
so more replicas do not raise it.

The rate limit budget lives in each pod, so a release with several replicas allows the burst once
per replica.

`ingress.enabled` and `httpRoute.enabled` are mutually exclusive: enabling both fails the
render. Neither routes to the admin port; that stays cluster-internal.

Rendering with `ingress.enabled` true and `config.trustedProxies` left empty also fails the
render: left unset behind this chart's own Ingress, the client address resolution that setting
feeds collapses every sender onto the ingress controller's own pod address. Set it to the
ingress controller's pod or Service CIDR.

`config.store.addr` is required: the render fails without it. The chart deploys no store. Point
it at a Redis-compatible server, for example Valkey, that speaks `SET NX PX` and `GETDEL`. The
pod reports unready while that store is unreachable.

The store's credentials live in a Secret you create yourself. The chart never renders one from
plaintext values. Set `existingSecret.name` and the key names, and the Secret is mounted as
files, wired into `STORE_USERNAME_FILE` and `STORE_PASSWORD_FILE`:

```sh
helm install burnlink charts/burnlink \
  --set config.store.addr=valkey:6379 \
  --set existingSecret.name=burnlink-store \
  --set existingSecret.passwordKey=password
```

## Verification

```sh
task lint:helm
task validate:kubeconform
task test:helm
```
