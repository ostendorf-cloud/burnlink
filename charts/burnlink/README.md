# burnlink

The Burnlink API, web app and docs. Valkey is not part of the chart.

**Homepage:** <https://github.com/ostendorf-cloud/burnlink>

## Install

The chart is an OCI artifact. Install it from `oci://ghcr.io/ostendorf-cloud/charts/burnlink`. Pick a version from the [releases](https://github.com/ostendorf-cloud/burnlink/releases), which name the chart and the images with the same number. Use Kubernetes 1.30 or later and supply Valkey. Replace `<version>` with the release number without the leading `v`. Save the example below as `values.yaml` and adapt the hosts, Secret and proxy networks before installing.

```sh
helm install burnlink oci://ghcr.io/ostendorf-cloud/charts/burnlink \
  --version <version> \
  --namespace burnlink --create-namespace \
  --values values.yaml
```

A `values.yaml` for a Valkey with a password, behind an ingress controller:

```yaml
host: burnlink.example.com
valkey:
  address: valkey.valkey.svc:6379
  existingSecret: burnlink-valkey
ingressEnabled: true
ingressClassName: nginx
ingressTls: burnlink-tls
api:
  # Replace the example with the range of your ingress controller or proxy.
  trustedProxies: ["192.0.2.0/24"]
```

`helm test burnlink --namespace burnlink` calls `/healthz` of the API and of the app, and of the docs when they are on, through their Services.

## The Valkey password

The chart never holds a password. Create a Secret in the namespace of the release and name it in `valkey.existingSecret`. The key is `password` unless you set `valkey.existingSecretKey`:

```sh
kubectl --namespace burnlink create secret generic burnlink-valkey \
  --from-literal=password="$(openssl rand -hex 24)"
```

The same value is the `requirepass` of Valkey. The API reads it from the file `/run/secrets/valkey/password` (`STORE_PASSWORD_FILE`), so it is not in the environment of the pod. A Valkey without a password needs no Secret: leave `valkey.existingSecret` empty.

## Notifications

A sender can ask to be told when a secret is opened, by webhook or by mail. Both are off by default. The API stores the target separately in plain text until retrieval or expiry. Delivery can fail. Name a channel in your privacy policy before you switch it on.

```yaml
api:
  notifyWebhookEnabled: true
  notifyMailEnabled: true
smtp:
  address: mail.example.com:587
  from: burnlink <noreply@example.com>
  username: burnlink
  existingSecret: burnlink-smtp
```

The password of the mail server comes from the Secret in `smtp.existingSecret`, under the key `password` unless you set `smtp.existingSecretKey`. The API reads it from the file `/run/secrets/smtp/password`. An ACL user of Valkey needs the keys `notify:*` besides `secret:*`.

## The memory of Valkey

Set these two settings on your Valkey:

```
maxmemory 128mb
maxmemory-policy noeviction
```

Every secret stays in memory until somebody opens it or it expires, so `maxmemory` bounds what the creates can fill. Choose the size for your load. A full Valkey with `noeviction` refuses new secrets, and the API answers a create with `500`. With an `allkeys-*` or `volatile-*` policy it can drop secrets nobody has read.

Do not back up this Valkey, and do not restore an old copy of it: a link that was opened since the copy would open again.

## One host, two paths

Without `api.host` the API and the app share one host (decision 0006 of the repository). The page calls `/api/v1` on its own origin, so this deployment needs no CORS configuration. Keep request paths out of proxy logs because API paths can contain secret and request IDs. Whatever sends traffic to the pods must route `/api` to the Service of the API (port 8080) and every other path to the Service of the app (port 3000), and it must keep the path. The API serves itself below `/api`, so no rewrite is needed.

- `ingressEnabled` creates an Ingress for `host` with these two paths.
- `httpRouteEnabled` creates a Gateway API HTTPRoute for `host` with the same two rules. It needs `httpRouteParentRefs`. The chart does not create the Gateway.
- With both off, you route the Services yourself.

Both are off by default. The metrics ports have Services of their own (`-api-metrics`, `-app-metrics`, `-docs-metrics`), so publishing the HTTP Services never publishes `/metrics`.

## A host for the API

`api.host` gives the API a host of its own. It then answers below `/v1`, for example at `https://api.example.com/v1/config`, and no longer below `/api/v1`. `host` is required next to it.

```yaml
host: example.com
ingressTls: burnlink-tls
ingressEnabled: true
api:
  host: api.example.com
  ingressTls: burnlink-api-tls
```

- `ingressEnabled` and `httpRouteEnabled` send every path of `host` to the app, and create an Ingress and an HTTPRoute that send every path of `api.host` to the Service of the API (port 8080). They reuse `ingressClassName`, `ingressAnnotations` and `httpRouteParentRefs`. `api.ingressTls` names the TLS Secret of the API host.
- The chart sets `API_URL` and `ALLOWED_ORIGINS` on the API and `STATIC_SERVER_VAR_API_URL` on the app. All three use `https`.
- Both hosts must be on the same site, such as two hosts of `example.com`. The API refuses a POST that the browser marks as `cross-site`.
- `https://<host>/config.json` and the API must answer without a browser challenge or a login page, because the command line program calls both.
- Keep request paths out of the proxy logs of `api.host`, because they can contain secret and request IDs.
- A command line program of version 0.5.0 or older cannot use this setup. Update it before you set `api.host`.

The DNS record of the API host is not part of the chart.

## The docs

`docs.enabled` deploys the docs, the image `burnlink-docs` on static-server, on a host of their own. They need `docs.host`: the docs are served at the root of that host and call no API, so they have no path on the host of the app. `ingressEnabled` and `httpRouteEnabled` create an Ingress and an HTTPRoute for `docs.host`, next to the ones for `host`. They reuse `ingressClassName`, `ingressAnnotations` and `httpRouteParentRefs`, and `docs.ingressTls` names the TLS Secret of the docs host.

The footer of the app links to the docs. `app.docsUrl` sets the address. Without it the address is `https://<docs.host>` while `docs.enabled` is on and `docs.host` is set. The docs take the legal links of the app, `app.imprintUrl` and `app.privacyUrl`, unless `docs.imprintUrl` and `docs.privacyUrl` name their own.

```yaml
docs:
  enabled: true
  host: docs.example.com
  ingressTls: burnlink-docs-tls
```

The DNS record of the docs host and the visibility of the package `burnlink-docs` are not part of the chart.

## Trusted proxies

The rate limit counts requests per client address, an IPv6 address by its /64 prefix. `api.trustedProxies` lists the networks of the proxies in front of the API, for example the pod range of the ingress controller. The API reads the client address from `X-Forwarded-For` only for a request that comes from one of these networks. The list is empty by default, so the API trusts no proxy and counts the address of the connection. Clients behind the same proxy address then share one budget.

Each API pod counts on its own. With `api.replicas` above 1 a client gets the budget once for each pod, and a new pod starts with a full one.

Set the list to the range of the ingress controller or the proxy and to nothing wider. An entry that covers addresses outside your proxies lets a client send its own `X-Forwarded-For`, and the client then picks the address the rate limit counts.

## NetworkPolicy

`networkPolicyEnabled` creates one policy for the API and one for the app, and one for the docs when they are on, with ingress and egress:

| Policy | Ingress | Egress |
|---|---|---|
| API | 8080 from `networkPolicyIngressFrom` (empty allows every source). 9090 from `networkPolicyMetricsFrom` and from the pod of `helm test`. | DNS in `kube-system`. The port of `valkey.address` to `networkPolicyValkeyTo`. With webhooks on, port 443 to every address outside the private, shared, loopback and link-local ranges. With mail on, the port of `smtp.address` to `networkPolicySmtpTo`. |
| App | 3000 from `networkPolicyIngressFrom` (empty allows every source) and from the pod of `helm test`. 9091 from `networkPolicyMetricsFrom`. | DNS in `kube-system`. |
| Docs | The same as the app. | DNS in `kube-system`. |

`networkPolicyValkeyTo` is required with the policy on. The egress rule opens the port of `valkey.address`, and a NetworkPolicy matches the port of the pod. A Valkey Service whose port differs from its container port needs `valkey.address` with the container port, or a rule of your own. `api.notifyWebhookAllowPrivate` removes the private ranges from the exceptions of the webhook rule. `networkPolicySmtpTo` is required with mail and the policy on.

A cluster needs a network plugin that enforces NetworkPolicy. Kubelet probes reach the pods from the node.

## Metrics

`serviceMonitorEnabled` creates a ServiceMonitor for each component, the docs included when they are on. It needs the CRDs of the Prometheus Operator. Set `serviceMonitorLabels` to the label that your Prometheus selects on.

## Source Code

* <https://github.com/ostendorf-cloud/burnlink>

## Requirements

Kubernetes: `>=1.30.0-0`

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| api.extraEnv | list | `[]` | More environment variables of the API, in the form of a container `env` list. An entry may use `valueFrom`. |
| api.hardeningEnabled | bool | `true` | Harden the API pod and container: non-root user 65532, read-only root file system, no privilege escalation, all capabilities dropped, seccomp `RuntimeDefault`. With `false` the chart sets only `podSecurityContext` and `securityContext`. The test pod follows it. |
| api.host | string | `""` | Host name of the API when it has one of its own, for example `api.example.com`. It must be on the same site as `host`, such as two hosts of `example.com`. The API then answers below `/v1` of this host, with an Ingress or an HTTPRoute of its own, and the chart sets `API_URL`, `ALLOWED_ORIGINS` and `STATIC_SERVER_VAR_API_URL`, all with `https`. Empty means the API shares `host`, below `/api/v1`. |
| api.image.digest | string | `""` | Digest of the API image, for example `sha256:...`. It replaces the tag. |
| api.image.repository | string | `"ghcr.io/ostendorf-cloud/burnlink-api"` | Repository of the API image. |
| api.image.tag | string | `""` | Tag of the API image. Empty means the `appVersion` of the chart. |
| api.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the API image. |
| api.ingressTls | string | `""` | Name of the TLS Secret of `api.host`. Empty adds no TLS block. |
| api.logLevel | string | `"info"` | Log level: `debug`, `info`, `warn` or `error` (`LOG_LEVEL`). |
| api.notifyMailEnabled | bool | `false` | Let a sender ask for a mail when a secret is opened (`NOTIFY_MAIL_ENABLED`). It needs `smtp.address` and `smtp.from`. Name it in your privacy policy first. |
| api.notifyWebhookAllowPrivate | bool | `false` | Let a webhook go to the private networks, RFC 1918 and `fc00::/7` (`NOTIFY_WEBHOOK_ALLOW_PRIVATE`). Loopback, link-local and the metadata addresses stay refused. |
| api.notifyWebhookEnabled | bool | `false` | Let a sender ask for a webhook when a secret is opened (`NOTIFY_WEBHOOK_ENABLED`). Name it in your privacy policy first. |
| api.podSecurityContext | object | `{}` | Security context of the API pod. Used only with `hardeningEnabled: false`. |
| api.rateLimitBurst | string | `""` | Requests one IPv4 address or one IPv6 /64 may send at once to one API pod (`RATE_LIMIT_BURST`). Empty uses the default of the server. |
| api.rateLimitPer | string | `""` | Time in which that budget refills completely, for example `1m` (`RATE_LIMIT_PER`). Empty uses the default of the server. |
| api.replicas | int | `1` | Number of API pods. The secrets are in Valkey. Each pod counts the rate limit on its own, so a client gets the budget once for each pod. |
| api.resources | object | `{}` | Resources of the API container. Empty by default. Example: `{requests: {cpu: 50m, memory: 32Mi}, limits: {memory: 128Mi}}`. |
| api.secretLifetimeDefault | string | `""` | Lifetime when the sender asks for none, for example `24h` (`SECRET_LIFETIME_DEFAULT`). Empty uses the default of the server. |
| api.secretLifetimeMax | string | `""` | Longest lifetime a sender may ask for, for example `7d` (`SECRET_LIFETIME_MAX`). Empty uses the default of the server. |
| api.secretLifetimeMin | string | `""` | Shortest lifetime a sender may ask for, for example `1m` (`SECRET_LIFETIME_MIN`). Empty uses the default of the server. |
| api.secretMaxBytes | string | `""` | Largest secret in bytes, after decoding (`SECRET_MAX_BYTES`). Empty uses the default of the server. |
| api.securityContext | object | `{}` | Security context of the API container. Used only with `hardeningEnabled: false`. |
| api.trustedProxies | list | `[]` | Networks of the proxies in front of the API, as CIDR ranges (`TRUSTED_PROXIES`). Only a request from these peers may name the client address in `X-Forwarded-For`, which the rate limit uses. Set it to the range of the ingress controller or the proxy. A wrong entry lets a client forge its address. Empty trusts no proxy. |
| app.behindTlsProxy | bool | `true` | Tell the server that a proxy ends TLS in front of it, so it sends `Strict-Transport-Security` (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| app.docsUrl | string | `""` | Address of the docs (`STATIC_SERVER_VAR_DOCS_URL`), for the link in the footer. Empty means `https://<docs.host>` while `docs.enabled` is on and `docs.host` is set, and no link otherwise. |
| app.extraEnv | list | `[]` | More environment variables of the app, in the form of a container `env` list. An entry may use `valueFrom`. |
| app.hardeningEnabled | bool | `true` | Harden the app pod and container: non-root user 65532, read-only root file system, no privilege escalation, all capabilities dropped, seccomp `RuntimeDefault`. With `false` the chart sets only `podSecurityContext` and `securityContext`. The test pod follows it. |
| app.image.digest | string | `""` | Digest of the app image, for example `sha256:...`. It replaces the tag. |
| app.image.repository | string | `"ghcr.io/ostendorf-cloud/burnlink-app"` | Repository of the app image. |
| app.image.tag | string | `""` | Tag of the app image. Empty means the `appVersion` of the chart. |
| app.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the app image. |
| app.imprintUrl | string | `""` | Address of the imprint (`STATIC_SERVER_VAR_IMPRINT_URL`): the page `/imprint` of this app, for example `https://<host>/imprint`, or a page of your own. Empty hides the link in the footer. |
| app.logLevel | string | `"info"` | Log level: `debug`, `info`, `warn` or `error` (`STATIC_SERVER_LOG_LEVEL`). |
| app.operator.city | string | `""` | Operator: city (`STATIC_SERVER_VAR_OPERATOR_CITY`). |
| app.operator.contentResponsible | string | `""` | Operator: person responsible for the content (`STATIC_SERVER_VAR_OPERATOR_CONTENT_RESPONSIBLE`). |
| app.operator.country | string | `""` | Operator: country, shown in the English text (`STATIC_SERVER_VAR_OPERATOR_COUNTRY`). |
| app.operator.dataProtection | string | `""` | Operator: data protection contact (`STATIC_SERVER_VAR_OPERATOR_DATA_PROTECTION`). |
| app.operator.email | string | `""` | Operator: email address (`STATIC_SERVER_VAR_OPERATOR_EMAIL`). |
| app.operator.name | string | `""` | Operator: name (`STATIC_SERVER_VAR_OPERATOR_NAME`). |
| app.operator.phone | string | `""` | Operator: phone number (`STATIC_SERVER_VAR_OPERATOR_PHONE`). |
| app.operator.postalCode | string | `""` | Operator: postal code (`STATIC_SERVER_VAR_OPERATOR_POSTAL_CODE`). |
| app.operator.register | string | `""` | Operator: register entry (`STATIC_SERVER_VAR_OPERATOR_REGISTER`). |
| app.operator.representative | string | `""` | Operator: representative (`STATIC_SERVER_VAR_OPERATOR_REPRESENTATIVE`). |
| app.operator.street | string | `""` | Operator: street (`STATIC_SERVER_VAR_OPERATOR_STREET`). |
| app.operator.vatId | string | `""` | Operator: VAT ID (`STATIC_SERVER_VAR_OPERATOR_VAT_ID`). |
| app.podSecurityContext | object | `{}` | Security context of the app pod. Used only with `hardeningEnabled: false`. |
| app.privacyCloudflare | bool | `false` | Show the block on delivery through the proxy of Cloudflare (`STATIC_SERVER_VAR_PRIVACY_CLOUDFLARE`). |
| app.privacyHetznerHosting | bool | `false` | Show the block on a rented server in the European Union. It wins over `app.privacySelfHosting` (`STATIC_SERVER_VAR_PRIVACY_HETZNER_HOSTING`). |
| app.privacyHetznerMail | bool | `false` | Add the paragraph on your own mail server on a server rented from Hetzner to the contact block (`STATIC_SERVER_VAR_PRIVACY_HETZNER_MAIL`). |
| app.privacySelfHosting | bool | `false` | Show the block of the privacy page on hosting on your own hardware in Germany (`STATIC_SERVER_VAR_PRIVACY_SELF_HOSTING`). |
| app.privacyUrl | string | `""` | Address of the privacy policy (`STATIC_SERVER_VAR_PRIVACY_URL`). Empty hides the link in the footer. |
| app.replicas | int | `1` | Number of app pods. The app is stateless. |
| app.resources | object | `{}` | Resources of the app container. Empty by default. Example: `{requests: {cpu: 20m, memory: 32Mi}, limits: {memory: 64Mi}}`. |
| app.securityContext | object | `{}` | Security context of the app container. Used only with `hardeningEnabled: false`. |
| docs.behindTlsProxy | bool | `true` | Tell the server that a proxy ends TLS in front of it, so it sends `Strict-Transport-Security` (`STATIC_SERVER_BEHIND_TLS_PROXY`). |
| docs.enabled | bool | `false` | Deploy the docs, an image on static-server with its own host. The footer of the app links to them, see `app.docsUrl`. |
| docs.extraEnv | list | `[]` | More environment variables of the docs, in the form of a container `env` list. An entry may use `valueFrom`. |
| docs.extraVolumeMounts | list | `[]` | More volume mounts of the docs container. |
| docs.extraVolumes | list | `[]` | More volumes of the docs pod. |
| docs.hardeningEnabled | bool | `true` | Harden the docs pod and container: non-root user 65532, read-only root file system, no privilege escalation, all capabilities dropped, seccomp `RuntimeDefault`. With `false` the chart sets only `podSecurityContext` and `securityContext`. The test pod follows it. |
| docs.host | string | `""` | Host name of the docs Ingress and HTTPRoute, for example `docs.example.com`. The docs are served on a host of their own, at its root. Required when the Ingress or the HTTPRoute is on and `docs.enabled` is on. |
| docs.image.digest | string | `""` | Digest of the docs image, for example `sha256:...`. It replaces the tag. |
| docs.image.repository | string | `"ghcr.io/ostendorf-cloud/burnlink-docs"` | Repository of the docs image. |
| docs.image.tag | string | `""` | Tag of the docs image. Empty means the `appVersion` of the chart. |
| docs.imagePullPolicy | string | `"IfNotPresent"` | Pull policy of the docs image. |
| docs.imprintUrl | string | `""` | Address of the imprint (`STATIC_SERVER_VAR_IMPRINT_URL`). Empty means `app.imprintUrl`. |
| docs.ingressAnnotations | object | `{}` | More annotations of the docs Ingress, added to `ingressAnnotations`. A key here wins. |
| docs.ingressTls | string | `""` | Name of the TLS Secret of the docs host. Empty adds no TLS block. |
| docs.logLevel | string | `"info"` | Log level: `debug`, `info`, `warn` or `error` (`STATIC_SERVER_LOG_LEVEL`). |
| docs.podSecurityContext | object | `{}` | Security context of the docs pod. Used only with `hardeningEnabled: false`. |
| docs.preStopSleepSeconds | int | `5` | Seconds the pod waits in `preStop` before the server gets `SIGTERM`. The server stops accepting at once, so this gives the Service time to drop the pod from its endpoints and a rolling update does not produce 502 answers. Needs Kubernetes 1.30. |
| docs.privacyUrl | string | `""` | Address of the privacy policy (`STATIC_SERVER_VAR_PRIVACY_URL`). Empty means `app.privacyUrl`. |
| docs.replicaCount | int | `1` | Number of docs pods. The docs are stateless. |
| docs.resources | object | `{}` | Resources of the docs container. Empty by default. Example: `{requests: {cpu: 20m, memory: 32Mi}, limits: {memory: 64Mi}}`. |
| docs.securityContext | object | `{}` | Security context of the docs container. Used only with `hardeningEnabled: false`. |
| docs.serviceAccountAnnotations | object | `{}` | Annotations of the ServiceAccount of the docs. |
| fullnameOverride | string | `""` | Replaces the whole resource name prefix. |
| host | string | `""` | Host name of the app, for the Ingress and the HTTPRoute. Without `api.host` the API answers below `/api` of this host. Required when one of the two is on, and with `api.host`. |
| httpRouteEnabled | bool | `false` | Create a Gateway API HTTPRoute for `host`, with the same rules, one for `api.host` when it is set and one for `docs.host` with `docs.enabled`. The chart does not create the Gateway. |
| httpRouteParentRefs | list | `[]` | Parent references of the HTTPRoute, for example `[{name: gateway, namespace: infra}]`. Required when `httpRouteEnabled` is on. |
| imagePullSecrets | list | `[]` | Names of existing image pull Secrets, for example `[{name: registry-pull}]`. |
| ingressAnnotations | object | `{}` | Annotations of the Ingress, and of the ones for `api.host` and `docs.host`. |
| ingressClassName | string | `""` | Ingress class, for example `nginx` or `traefik`. Empty uses the default class. |
| ingressEnabled | bool | `false` | Create an Ingress for `host`. It sends `/api` to the API and every other path to the app. With `api.host` it sends every path to the app, and the API gets an Ingress for that host. With `docs.enabled` it creates one for `docs.host` too. |
| ingressTls | string | `""` | Name of the TLS Secret of the host. Empty adds no TLS block. |
| nameOverride | string | `""` | Replaces the chart name in resource names. |
| networkPolicyEnabled | bool | `false` | Create a NetworkPolicy for the API, one for the app and one for the docs. They limit ingress and egress. The API may reach DNS and Valkey, and the targets of the notifications that are on. The app and the docs only DNS. |
| networkPolicyIngressFrom | list | `[]` | Peers that may reach the HTTP ports (8080 and 3000), in the form of `NetworkPolicy` `from` entries. Empty allows every source. |
| networkPolicyMetricsFrom | list | `[]` | Peers that may reach the metrics ports (9090 and 9091), in the form of `NetworkPolicy` `from` entries. Empty creates no rule for the ports, so no source may reach them. The pod of `helm test` reaches the metrics port of the API in any case. |
| networkPolicySmtpTo | list | `[]` | Peers the API may reach on the port of `smtp.address`, in the form of `NetworkPolicy` `to` entries. Required while `networkPolicyEnabled` and `api.notifyMailEnabled` are on. |
| networkPolicyValkeyTo | list | `[]` | Peers the API may reach on the port of `valkey.address`, in the form of `NetworkPolicy` `to` entries, for example `[{namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: valkey}}}]`. Required while `networkPolicyEnabled` is on. |
| serviceMonitorEnabled | bool | `false` | Create a ServiceMonitor for the API, one for the app and one for the docs. It needs the CRD of the Prometheus Operator. |
| serviceMonitorInterval | string | `"30s"` | Scrape interval. |
| serviceMonitorLabels | object | `{}` | Extra labels of the ServiceMonitors, for example the release label the operator selects on. |
| serviceType | string | `"ClusterIP"` | Service type of the Services that carry the HTTP port. The metrics ports have Services of their own, always of type ClusterIP. |
| smtp.address | string | `""` | Address of the mail server as `host:port` (`SMTP_ADDR`). Required with `api.notifyMailEnabled`. |
| smtp.existingSecret | string | `""` | Name of an existing Secret that holds the password of the mail server. The API reads it from a file (`SMTP_PASSWORD_FILE`). Set it together with `smtp.username`. |
| smtp.existingSecretKey | string | `"password"` | Key of the password in that Secret. |
| smtp.from | string | `""` | Sender of the mails, one address with or without a name (`SMTP_FROM`). Required with `api.notifyMailEnabled`. |
| smtp.tls | string | `"starttls"` | How the connection is protected: `starttls`, `tls` or `none` (`SMTP_TLS`). |
| smtp.username | string | `""` | User of the mail server (`SMTP_USERNAME`). Empty means no login. |
| testImage.digest | string | `"sha256:7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c"` | Digest of the test image. The default pins the tag. Renovate keeps all three values current. |
| testImage.repository | string | `"curlimages/curl"` | Repository of the image of `helm test` for the app, a small image with `curl`. The check of static-server calls only its own loopback address, so the test container requests the Service of the app with `curl`. |
| testImage.tag | string | `"8.24.0"` | Tag of the test image. |
| valkey.address | string | `""` | Address of Valkey as `host:port`. Required: the chart ships no Valkey. |
| valkey.existingSecret | string | `""` | Name of an existing Secret that holds the password of Valkey. The API reads it from a file (`STORE_PASSWORD_FILE`), so it never sits in the environment. Empty means no password. |
| valkey.existingSecretKey | string | `"password"` | Key of the password in that Secret. |
| valkey.tls | bool | `false` | Connect to Valkey over TLS (`STORE_TLS`). |
| valkey.username | string | `""` | ACL user of Valkey (`STORE_USERNAME`). Empty uses the default user. |
