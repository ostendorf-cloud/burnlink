# burnlink

Helm chart for burnlink: a Go service serving an embedded Vue single page application, with
health, readiness and metrics on a second, metrics listener.

## Install

```sh
helm install burnlink charts/burnlink \
  --set config.store.addr=valkey:6379 \
  --values operator.yaml
```

`operator.yaml` holds the five required `operator.*` values, see "Operator". The chart ships no
default for them and the install fails while one is empty.

The chart depends on the `ostendorf-netpol` library chart, which renders its NetworkPolicy. A
published chart carries it. A checkout needs it first: `helm dependency build charts/burnlink`
pulls it from `oci://ghcr.io/ostendorf-cloud/charts`, and every `task` target below does that
for you.

## Values

| Key | Description | Default |
| --- | --- | --- |
| `replicaCount` | Number of pod replicas | `1` |
| `image.repository` | Container image | `ghcr.io/ostendorf-cloud/burnlink` |
| `image.tag` | Image tag, defaults to the chart's `appVersion` | `""` |
| `service.port` | Public HTTP port | `8080` |
| `service.metricsPort` | Metrics port: health, readiness, metrics. Served by its own ClusterIP Service `<fullname>-metrics`, never by the main one | `9090` |
| `ingress.enabled` | Expose the public port through an Ingress | `false` |
| `httpRoute.enabled` | Expose the public port through a Gateway API HTTPRoute | `false` |
| `config.store.addr` | Store address, `host:port`, wired into `STORE_ADDR`. Required | `""` |
| `config.store.tls` | Connect to the store over TLS, wired into `STORE_TLS` | `false` |
| `existingSecret.name` | Existing Secret holding the store credentials | `""` |
| `existingSecret.usernameKey` | Key of the store username in that Secret | `""` |
| `existingSecret.passwordKey` | Key of the store password in that Secret | `""` |
| `operator.name` | Name of the operator, wired into `OPERATOR_NAME`. Required | `""` |
| `operator.street` | Street and number, wired into `OPERATOR_STREET`. Required | `""` |
| `operator.postalCode` | Postal code, wired into `OPERATOR_POSTAL_CODE`. Required | `""` |
| `operator.city` | City, wired into `OPERATOR_CITY`. Required | `""` |
| `operator.email` | Contact address, wired into `OPERATOR_EMAIL`. Required | `""` |
| `operator.country` | Country, wired into `OPERATOR_COUNTRY`. Optional | `""`, line left out |
| `operator.phone` | Phone number, wired into `OPERATOR_PHONE`. Optional | `""`, line left out |
| `operator.representative` | Authorised representative, wired into `OPERATOR_REPRESENTATIVE`. Optional, not shown yet | `""` |
| `operator.register` | Register entry, wired into `OPERATOR_REGISTER`. Optional, not shown yet | `""` |
| `operator.vatId` | VAT ID, wired into `OPERATOR_VAT_ID`. Optional | `""`, line left out |
| `operator.contentResponsible` | Person responsible for the content, wired into `OPERATOR_CONTENT_RESPONSIBLE`. Optional, not shown yet | `""` |
| `operator.dataProtection` | Data protection contact, wired into `OPERATOR_DATA_PROTECTION`. Optional, not shown yet | `""` |
| `config.trustedProxies` | Comma separated CIDRs whose `X-Forwarded-For` entry is trusted, wired into `TRUSTED_PROXIES`. List the controller pods, not the whole pod range. Required with `ingress.enabled` or `httpRoute.enabled`. A range with prefix length 0 is refused | `""` |
| `config.secrets.maxBytes` | Largest ciphertext in bytes, wired into `SECRET_MAX_BYTES` | unset, application default `1048576` |
| `config.secrets.lifetimeMin` | Shortest lifetime a sender may ask for, wired into `SECRET_LIFETIME_MIN` | unset, application default `1m` |
| `config.secrets.lifetimeMax` | Longest lifetime, wired into `SECRET_LIFETIME_MAX` | unset, application default `7d` |
| `config.secrets.lifetimeDefault` | Lifetime used when none is asked for, wired into `SECRET_LIFETIME_DEFAULT` | unset, application default `24h` |
| `config.rateLimit.burst` | Requests per client address at once, wired into `RATE_LIMIT_BURST` | unset, application default `10` |
| `config.rateLimit.per` | Period over which the burst refills, wired into `RATE_LIMIT_PER` | unset, application default `1m` |
| `config.webhook.enabled` | Keep the pickup webhook. `false` turns it off in the application, see "Webhook". Wired into `NOTIFY_WEBHOOK_ENABLED`, set only when `false`. Must be a boolean | `true` |
| `config.webhook.signingKey.name` | Existing Secret holding the operator key that signs every webhook request, see "Webhook signing". Set with `key` or not at all | `""`, webhook unsigned |
| `config.webhook.signingKey.key` | Key of the signing key in that Secret. Base64 of 24 to 64 random bytes, optional `whsec_` prefix | `""` |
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
| `metrics.serviceMonitor.enabled` | Render a ServiceMonitor for the port `metrics`, path `/metrics`. Needs the ServiceMonitor CRD of the Prometheus Operator. See "Metrics". Must be a boolean | `false` |
| `metrics.serviceMonitor.interval` | Scrape interval as a Prometheus duration, for example `30s`. Empty leaves the field out, so the interval of the Prometheus applies | `""` |
| `metrics.serviceMonitor.labels` | Extra labels of the ServiceMonitor, for example the label the Prometheus selects monitors by. A key the chart also sets takes this value | `{}` |
| `networkPolicy.enabled` | Render a NetworkPolicy that limits the pod's egress, see "Egress policy" | `true` |
| `networkPolicy.dns.to` | Where DNS runs, a raw list of NetworkPolicy peers. An empty list fails the render | kube-dns pods in `kube-system` |
| `networkPolicy.store.to` | Where the store runs, a raw peer list. Empty opens the store port only, to any destination | `[]` |
| `networkPolicy.mail.to` | Where the relay runs, a raw peer list. Empty opens the relay port only, to any destination. Used only with `mail.smtpAddr` | `[]` |
| `networkPolicy.umami.to` | Where Umami runs, a raw peer list. Empty opens the Umami port only, to any destination. Used only with `config.umami.url` | `[]` |
| `networkPolicy.webhook.allowPublic` | Let the pod open TCP 443 to every public address, for the pickup webhook. While `config.webhook.enabled` is `false`, the chart renders no public rule, but the check on 443 stays on. Must be a boolean | `false` |
| `networkPolicy.ingressController.from` | The ingress controller pods or Gateway pods that may reach `service.port`, a raw peer list. Required while `ingress.enabled` or `httpRoute.enabled` is `true` and the policy is on, see "Ingress". Unused without a route | `[]` |
| `networkPolicy.scraper.from` | Who may scrape `service.metricsPort`, a raw peer list. The policy always has this rule. Required: an empty list fails the render. See "Metrics" | every pod of the namespace `monitoring` |
| `networkPolicy.extraIngress` | Further ingress rules in NetworkPolicy syntax, appended as they are. `Ingress` is always a policy type while the policy is on | `[]` |
| `networkPolicy.extraEgress` | Further egress rules in NetworkPolicy syntax, appended as they are | `[]` |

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

The mail budget of `mail.maxPerHour` is one limit for the whole application. The pods count in
the store, so more replicas do not raise it. The default egress policy opens the relay port, see
"Egress policy".

The rate limit budget lives in each pod, so a release with several replicas allows the burst once
per replica.

`ingress.enabled` and `httpRoute.enabled` are mutually exclusive: enabling both fails the
render. Neither routes to the metrics port; that stays cluster-internal.

Rendering with `ingress.enabled` or `httpRoute.enabled` true and `config.trustedProxies` left
empty also fails the render: left unset behind this chart's own Ingress or Gateway, the client
address resolution that setting feeds collapses every sender onto the proxy's own pod address.

`config.trustedProxies` lists the ingress controller pods or the Gateway pods, as comma separated
CIDRs. It does not list the whole pod range, because a wider range trusts more pods than the
controller. Name the narrowest range that holds the controller pods, for example the CIDR of the
node pool they run on, or one `/32` per pod address when the pods keep one. The schema refuses a
range with prefix length 0, `0.0.0.0/0` and `::/0`.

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

### Webhook signing

One operator key signs every webhook request. The receiver learns the key from you, out of band.
The service stores nothing per link for it.

- `config.webhook.signingKey` names the Secret and the key holding it. It is mounted as one
  read only file and wired into `NOTIFY_WEBHOOK_SIGNING_KEY_FILE`. Set both values or neither, a
  single one fails the render.
- The service accepts base64 of 24 to 64 random bytes, with an optional `whsec_` prefix, and
  refuses an all zero key at startup. Make one with `openssl rand -base64 32`. Every pod needs
  the same key, so one Secret serves all replicas.
- Without a key the service still sends the webhook, unsigned, and logs a warning at start.
- The signature follows the Standard Webhooks scheme. Each request carries `Webhook-Id`,
  `Webhook-Timestamp` and `Webhook-Signature`. The receiver checks the signature and rejects an
  old timestamp, see "Pickup notification" in `docs/concepts/burnlink.md`.
- The key works while `config.webhook.enabled` is `false`, but nothing is sent then.

```sh
helm install burnlink charts/burnlink \
  --set config.store.addr=valkey:6379 \
  --set config.webhook.signingKey.name=burnlink-webhook \
  --set config.webhook.signingKey.key=signing
```

## Operator

The imprint and the privacy page name the person behind the site. The chart passes the facts to
the service as `OPERATOR_*` variables and the service puts them into the four legal pages.

- The five required values have no default. The render fails and names each empty one.
- The schema refuses an unknown key, a control character, a value with a space at either end and
  a value over 300 characters.
- The service refuses to start when a required value is missing or a placeholder such as
  `TODO`, `changeme` or `[Postal address]`. The chart cannot see placeholders, the service does.
- An empty optional value sets no variable. The pages show `country`, `phone` and `vatId` when
  set and leave the line out when empty. The pages do not show `representative`, `register`,
  `contentResponsible` and `dataProtection` yet, setting one changes no page.

## Egress policy

The chart renders one NetworkPolicy for the pods of the release. It is on by default, and
`networkPolicy.enabled=false` turns it off. The `ostendorf-netpol` library chart renders it, and
the values `networkPolicy.enabled`, `dns.to`, the `<target>.to` lists, `extraEgress` and
`extraIngress` follow its contract. The policy limits egress and allows exactly this, in this
order:

- DNS, port 53 over UDP and TCP, to `networkPolicy.dns.to`.
- The store, on the port in `config.store.addr`, to `networkPolicy.store.to`.
- The mail relay, on the port in `mail.smtpAddr`, to `networkPolicy.mail.to`. Only with mail on.
- Umami, on the port in `config.umami.url`, to `networkPolicy.umami.to`. Only with counting on.
  The port is 443 for `https` and 80 for `http` when the URL names none.
- TCP 443 to public addresses, only with `networkPolicy.webhook.allowPublic` and
  `config.webhook.enabled`, see "Webhook".
- Anything in `networkPolicy.extraEgress`.

Everything else is denied. That includes the cloud metadata address and the Kubernetes API,
except on a port that a rule with an empty `to` opens, see below. The policy also limits ingress.
It always admits the scraper to the metrics port, see "Metrics", and while a route is on the
application port from the controller, see "Ingress". Without a route the application port admits
no pod, unless `networkPolicy.extraIngress` names one. Those rules then add to the rules of any
other policy that selects the pods, because policies add up and do not replace each other.
Kubelet probes are not affected by an egress policy. A NetworkPolicy only acts where the cluster's
network plugin enforces it.

### What is open by default

- DNS goes to the CoreDNS pods labelled `k8s-app=kube-dns` in the namespace `kube-system`. That is
  the usual CoreDNS labelling, and `networkPolicy.dns.to` overrides it. A cluster with a node local
  DNS cache or another label needs its own value. It must not be empty.
- The store, relay and Umami rules open only their port. The chart cannot derive the pods or
  addresses behind a host name, so with `to` empty the rule matches every destination on that
  port. A default install therefore lets the pod reach TCP 6379, or whatever port
  `config.store.addr` names, anywhere. That includes the metadata address and the Kubernetes API
  when they listen on that port. Port 80 for an `http` Umami URL without a port is the common
  case. Set `to` to close that.
- Port 443 is the exception. The webhook uses only 443, so an empty `to` on 443 would cancel
  `networkPolicy.webhook.allowPublic=false`. While that switch is false, with the webhook on or off,
  the render fails when the store, relay or Umami rule opens 443 with an empty `to`. The message names
  the value to set. Set it, or turn `allowPublic` on. The check compares port numbers and reads
  only these three rules, so a rule in `networkPolicy.extraEgress` or on a named port such as
  `https` gets past it.

### Ingress

While `ingress.enabled` or `httpRoute.enabled` is true, the policy admits `service.port` from
`networkPolicy.ingressController.from` only. The value is a raw peer list of the ingress controller
pods, or of the Gateway pods. It is required then: the render fails with it empty, because a rule
without a source would admit every pod. `networkPolicy.enabled=false` skips the check along with
the policy.

```sh
helm install burnlink charts/burnlink \
  --set config.store.addr=valkey:6379 \
  --set ingress.enabled=true \
  --set config.trustedProxies=10.42.0.0/24 \
  --set 'networkPolicy.ingressController.from[0].namespaceSelector.matchLabels.kubernetes\.io/metadata\.name=ingress-nginx' \
  --set 'networkPolicy.ingressController.from[0].podSelector.matchLabels.app\.kubernetes\.io/name=ingress-nginx'
```

- The rule covers `service.port` only. It never opens `service.metricsPort`.
- `Ingress` is always a policy type, so the metrics port admits only the scraper, see "Metrics", and
  what `networkPolicy.extraIngress` names. Kubelet probes are not affected, because traffic from
  the node is always allowed.
- The rules come in this order: the controller rule, the scraper rule, then `extraIngress`.
- Without a route the chart renders no controller rule and `networkPolicy.ingressController.from`
  is not read. `service.port` then admits no pod, unless `extraIngress` names one.
- `config.trustedProxies` and `networkPolicy.ingressController.from` name the same pods. The first
  decides whose `X-Forwarded-For` entry counts, the second who may connect.

### Metrics

The service serves `/metrics` on the metrics port, 9090 by default, which only the ClusterIP
Service `<fullname>-metrics` exposes. That Service carries the chart labels with
`app.kubernetes.io/component: metrics`, and its type is not configurable. The main Service
carries only the port `http`. The chart ships a ServiceMonitor for it, off by
default, because the CRD of the Prometheus Operator must exist while it is on.

```sh
helm install burnlink charts/burnlink \
  --set config.store.addr=valkey:6379 \
  --set metrics.serviceMonitor.enabled=true \
  --set metrics.serviceMonitor.interval=30s \
  --set metrics.serviceMonitor.labels.release=prometheus
```

- The ServiceMonitor selects the metrics Service by the selector labels plus the component label
  `metrics` and scrapes the Service port `metrics`, path `/metrics`. Both are fixed.
- `metrics.serviceMonitor.labels` come on top of the labels of the chart.
- The policy always admits `service.metricsPort` from `networkPolicy.scraper.from`, through the
  `scraperRule` helper of the library chart, whether the ServiceMonitor is on or not. The rule
  comes after the controller rule and before `extraIngress`.
- The default of `networkPolicy.scraper.from` is every pod of the namespace `monitoring`. That is
  an unverified default of the library chart. Check it against the cluster and override it where
  the scraper runs elsewhere. An empty list fails the render, because the rule would admit every
  pod. `networkPolicy.enabled=false` skips the check along with the policy.
- The rule makes `Ingress` a policy type. Without a route, `service.port` admits no pod. Name the
  sources of that port in `networkPolicy.extraIngress` if something other than the chart's own
  route reaches it.

### Narrowing a rule

Set `to` for the rule to restrict where its port opens. Each entry is a NetworkPolicy peer: a
`podSelector`, a `namespaceSelector`, both, or an `ipBlock`. The schema rejects an empty peer,
which would match every destination.

```sh
helm install burnlink charts/burnlink \
  --set config.store.addr=valkey:6379 \
  --set 'networkPolicy.store.to[0].podSelector.matchLabels.app\.kubernetes\.io/name=valkey'
```

NetworkPolicy ports are the ports of the destination pod, after the Service has forwarded. The
policy opens the port in the address. A store or relay behind a Service whose port differs from
its target port needs `networkPolicy.extraEgress` for the real port.

### Webhook

The pickup webhook calls a URL the sender chooses, so its target is an untrusted public host. An
egress policy cannot list it by name. The service accepts only `https` on port 443, and it refuses
private, loopback, link local and other special addresses itself when it connects. The chart gives
the operator two decisions.

The first is the application switch `config.webhook.enabled`, default `true`. Set it to `false`
and the chart sets `NOTIFY_WEBHOOK_ENABLED=false`. The form then offers no webhook field and the
service refuses a `notifyUrl` with a 400. A webhook target stored before the switch is dropped when
its secret is redeemed, and no request leaves the pod. The mail notification is not affected. The
switch needs no release and no change of the network policy. Rolling it out restarts the pods.

The second is the network rule:

- `networkPolicy.webhook.allowPublic` false, the default. The policy blocks every webhook call,
  because no rule opens TCP 443 to an unnamed destination: the render refuses that. A rule you add
  in `networkPolicy.extraEgress` is not checked and can open it. The service logs a failed
  delivery and drops the notification. Storing and redeeming a secret is not affected. The mail
  notification is not affected either, it uses the relay rule.
- `networkPolicy.webhook.allowPublic` true. The pod may open TCP 443 to every public address. The
  rule leaves out the same ranges the service refuses, so it cannot reach cluster or node
  addresses. It also cannot name a host, so a sender can make the pod send one fixed POST to any
  public host. This is the risk the service accepts for its own webhook. A cluster whose pod or
  service CIDR lies in public address space is outside the excluded ranges. With this switch on,
  a store, relay or Umami rule on 443 may keep an empty `to`, and then opens 443 to every
  destination, the excluded ranges included.

Turn `allowPublic` on only when the installation should deliver webhooks. With
`config.webhook.enabled` false the chart renders no public 443 rule, whatever `allowPublic` says.
The 443 check above stays on: only the public rule is dropped, so a store, relay or Umami rule on
443 with an empty `to` still fails while `allowPublic` is off. With `allowPublic` off and
the webhook on, a sender who adds a webhook URL gets a notification that never arrives. The page
already says that delivery has no guarantee.

## Verification

```sh
task lint:helm
task validate:kubeconform
task test:helm
```
