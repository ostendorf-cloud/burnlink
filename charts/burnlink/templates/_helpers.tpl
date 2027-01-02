{{/* SPDX-License-Identifier: Apache-2.0 */}}

{{- define "burnlink.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "burnlink.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "burnlink.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* The name of a component resource, at most 63 characters whatever the component. Argument: dict "root" . "component" "api" */}}
{{- define "burnlink.componentName" -}}
{{- $room := sub 62 (len .component) | int }}
{{- printf "%s-%s" (include "burnlink.fullname" .root | trunc $room | trimSuffix "-") .component }}
{{- end }}

{{/* Selector labels. Argument: dict "root" . "component" "api" */}}
{{- define "burnlink.selectorLabels" -}}
app.kubernetes.io/name: {{ include "burnlink.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/component: {{ .component }}
{{- end }}

{{/* All labels. Argument: dict "root" . "component" "api" */}}
{{- define "burnlink.labels" -}}
helm.sh/chart: {{ include "burnlink.chart" .root }}
{{ include "burnlink.selectorLabels" . }}
app.kubernetes.io/version: {{ .root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .root.Release.Service }}
{{- end }}

{{/* The image reference. Argument: dict "root" . "image" .Values.api.image */}}
{{- define "burnlink.image" -}}
{{- if .image.digest -}}
{{ .image.repository }}@{{ .image.digest }}
{{- else -}}
{{ .image.repository }}:{{ default .root.Chart.AppVersion .image.tag }}
{{- end -}}
{{- end }}

{{/* The image of the test container that calls the app: repository, tag and digest. Argument: the value `testImage`. */}}
{{- define "burnlink.testImage" -}}
{{- if .digest -}}
{{- printf "%s:%s@%s" .repository .tag .digest -}}
{{- else -}}
{{- printf "%s:%s" .repository .tag -}}
{{- end -}}
{{- end }}

{{/* The name of the ServiceAccount of a component. Argument: dict "root" . "component" "api" */}}
{{- define "burnlink.serviceAccountName" -}}
{{- include "burnlink.componentName" . -}}
{{- end }}

{{/* The address of Valkey, `host:port`. Fails when it is not set. */}}
{{- define "burnlink.valkeyAddress" -}}
{{- required "set valkey.address to the host:port of Valkey" .Values.valkey.address -}}
{{- end }}

{{/* The port of Valkey, from `valkey.address`. */}}
{{- define "burnlink.valkeyPort" -}}
{{- regexFind "[0-9]+$" (include "burnlink.valkeyAddress" .) -}}
{{- end }}

{{/* The host of the Ingress and the HTTPRoute. Fails when it is not set. */}}
{{- define "burnlink.host" -}}
{{- required "set host for the Ingress or the HTTPRoute" .Values.host -}}
{{- end }}

{{/*
The host of the API when it has one of its own, and empty when the API shares the host of the app. Fails without a host
for the app, whose origin the API has to allow, and on a host that the app or the docs already have.
*/}}
{{- define "burnlink.apiHost" -}}
{{- with .Values.api.host -}}
{{- if not $.Values.host -}}
{{- fail "set host, the host of the app, together with api.host" -}}
{{- end -}}
{{- if eq (lower .) (lower $.Values.host) -}}
{{- fail "api.host must differ from host. Leave it empty to serve the API below /api of host" -}}
{{- end -}}
{{- if and $.Values.docs.enabled (eq (lower .) (lower $.Values.docs.host)) -}}
{{- fail "api.host must differ from docs.host" -}}
{{- end -}}
{{- . -}}
{{- end -}}
{{- end }}

{{/* The host of the docs Ingress and HTTPRoute. Fails when it is not set. */}}
{{- define "burnlink.docsHost" -}}
{{- required "set docs.host for the docs Ingress or HTTPRoute" .Values.docs.host -}}
{{- end }}

{{/* The parent references of every HTTPRoute. Fails when there is none: such a route attaches to no Gateway. */}}
{{- define "burnlink.httpRouteParentRefs" -}}
{{- if not .Values.httpRouteParentRefs -}}
{{- fail "set httpRouteParentRefs for the HTTPRoute" -}}
{{- end -}}
{{- toYaml .Values.httpRouteParentRefs -}}
{{- end }}

{{/*
The address of the docs, for the link in the footer of the app. A value of `app.docsUrl` wins. Without it the address is
`https://<docs.host>` while the docs are on and have a host. The result is empty otherwise, and the app shows no link.
*/}}
{{- define "burnlink.docsUrl" -}}
{{- if .Values.app.docsUrl -}}
{{- .Values.app.docsUrl -}}
{{- else if and .Values.docs.enabled .Values.docs.host -}}
{{- printf "https://%s" .Values.docs.host -}}
{{- end -}}
{{- end }}

{{/*
The listen addresses of static-server. The metrics endpoint binds all addresses of the pod, because its Service
reaches it through the pod address. It has its own Service and the chart never puts it on the HTTP Service.
*/}}
{{- define "burnlink.staticListenEnv" -}}
- name: STATIC_SERVER_LISTEN_ADDR
  value: ":3000"
- name: STATIC_SERVER_METRICS_LISTEN_ADDR
  value: "0.0.0.0:9091"
{{- end }}

{{/*
The security context of a pod. With `hardeningEnabled` the fixed hardened context, else the value `podSecurityContext`.
The result is empty when that value is empty. Argument: the block of values of the component.
*/}}
{{- define "burnlink.podSecurityContext" -}}
{{- if .hardeningEnabled -}}
fsGroup: 65532
runAsGroup: 65532
runAsNonRoot: true
runAsUser: 65532
seccompProfile:
  type: RuntimeDefault
{{- else if .podSecurityContext -}}
{{ toYaml .podSecurityContext }}
{{- end -}}
{{- end }}

{{/*
The security context of a container. With `hardeningEnabled` the fixed hardened context, else the value `securityContext`.
The result is empty when that value is empty. Argument: the block of values of the component.
*/}}
{{- define "burnlink.securityContext" -}}
{{- if .hardeningEnabled -}}
allowPrivilegeEscalation: false
capabilities:
  drop:
  - ALL
readOnlyRootFilesystem: true
{{- else if .securityContext -}}
{{ toYaml .securityContext }}
{{- end -}}
{{- end }}

{{/* The peers of the pod of `helm test`, for the rules of the NetworkPolicies. */}}
{{- define "burnlink.testPeer" -}}
- podSelector:
    matchLabels:
      {{- include "burnlink.selectorLabels" (dict "root" . "component" "test") | nindent 6 }}
{{- end }}
