#!/usr/bin/env bash
#
# Usage: test-chart-install.sh <image-repository:tag>
#
# Installs charts/burnlink into a throwaway kind cluster with the image given
# as $1 (a locally built image, never pulled), next to a small Valkey from
# charts/burnlink/ci/valkey.yaml as the store. Waits for the release with
# "helm install --wait", checks that the release is deployed and that the
# egress policy exists, then probes the pod through its Service with the same
# endpoints the chart's own probes use. The install sets nothing but the image
# and the store address, so the default egress policy has to let the pod reach
# DNS and the store. Run by the chart-install job in
# .github/workflows/checks.yaml. The cluster, the kubeconfig and the
# port-forward are removed on every exit, a failure included.
set -euo pipefail

if [[ $# -ne 1 || $1 != *:* ]]; then
  echo "usage: $0 <image-repository:tag>" >&2
  exit 1
fi

image="$1"
repository="${image%:*}"
tag="${image##*:}"
cluster="burnlink-chart-$$"
namespace="burnlink"
release="burnlink"
chart="charts/burnlink"
store_manifest="${chart}/ci/valkey.yaml"
store_addr="valkey:6379"
install_timeout="180s"
ready_timeout=30
base_url="http://127.0.0.1:18080"
metrics_url="http://127.0.0.1:19090"
fail=0

workdir="$(mktemp -d "${TMPDIR:-/tmp}/burnlink-chart-install.XXXXXX")"
# A kubeconfig of its own keeps the run away from the caller's contexts.
export KUBECONFIG="${workdir}/kubeconfig"
forward_pid=""
metrics_forward_pid=""

cleanup() {
  local status=$?
  local pid
  for pid in "$forward_pid" "$metrics_forward_pid"; do
    if [[ -n $pid ]]; then
      kill "$pid" >/dev/null 2>&1 || true
      wait "$pid" >/dev/null 2>&1 || true
    fi
  done
  if [[ $status -ne 0 && -s $KUBECONFIG ]]; then
    echo "---- ${namespace} state ----" >&2
    kubectl --namespace "$namespace" get all,networkpolicy >&2 || true
    kubectl --namespace "$namespace" describe pods >&2 || true
    kubectl --namespace "$namespace" logs --selector "app.kubernetes.io/instance=${release}" --tail 100 >&2 || true
    kubectl --namespace "$namespace" logs --selector "app.kubernetes.io/name=valkey" --tail 100 >&2 || true
    echo "---- end ${namespace} state ----" >&2
  fi
  kind delete cluster --name "$cluster" >/dev/null 2>&1 || true
  rm -rf "$workdir"
  exit "$status"
}
trap cleanup EXIT

kind create cluster --name "$cluster" --wait 120s
kind load docker-image "$image" --name "$cluster"

# The store comes first: the service refuses to start without one, and the
# release is only ready once it reaches it.
kubectl create namespace "$namespace"
kubectl --namespace "$namespace" apply --filename "$store_manifest"
kubectl --namespace "$namespace" rollout status deployment/valkey --timeout "$install_timeout"

# The documented plain install: the default values, a store address and the
# five required operator values, which have no default. The operator values are
# made up, the service refuses to start without them. The image comes from the
# local load, so only its repository and tag are set. The egress policy stays on.
helm install "$release" "$chart" \
  --namespace "$namespace" \
  --set "image.repository=${repository}" \
  --set "image.tag=${tag}" \
  --set "config.store.addr=${store_addr}" \
  --set "operator.name=Fixture Operator GmbH" \
  --set "operator.street=Fixture Street 1" \
  --set-string "operator.postalCode=12345" \
  --set "operator.city=Fixtureville" \
  --set "operator.email=operator@fixture.test" \
  --wait \
  --timeout "$install_timeout"

deployed="$(helm list --namespace "$namespace" --deployed --filter "^${release}\$" --short)"
if [[ $deployed != "$release" ]]; then
  echo "release ${release} is not in status deployed" >&2
  helm list --namespace "$namespace" --all >&2 || true
  exit 1
fi

# The default install carries the egress policy. Its absence would mean the
# install below proves nothing about the policy.
if ! kubectl --namespace "$namespace" get networkpolicy "$release" >/dev/null; then
  echo "the release has no NetworkPolicy ${release}" >&2
  exit 1
fi

# The public Service carries only the http port. The metrics port has its own
# ClusterIP Service, so two forwards reach the two listeners. They start after
# the install, whose --wait has already seen the pod ready.
kubectl --namespace "$namespace" port-forward "service/${release}" 18080:8080 \
  >"${workdir}/port-forward.log" 2>&1 &
forward_pid=$!
kubectl --namespace "$namespace" port-forward "service/${release}-metrics" 19090:9090 \
  >"${workdir}/port-forward-metrics.log" 2>&1 &
metrics_forward_pid=$!

# wait_for_health polls /healthz through the forward for up to ready_timeout
# seconds, failing at once when the forward itself has exited.
wait_for_health() {
  local elapsed=0
  while ((elapsed < ready_timeout)); do
    if ! kill -0 "$forward_pid" >/dev/null 2>&1; then
      echo "kubectl port-forward exited early:" >&2
      cat "${workdir}/port-forward.log" >&2
      return 1
    fi
    if ! kill -0 "$metrics_forward_pid" >/dev/null 2>&1; then
      echo "kubectl port-forward of the metrics Service exited early:" >&2
      cat "${workdir}/port-forward-metrics.log" >&2
      return 1
    fi
    if curl --fail --silent --show-error --max-time 2 "${metrics_url}/healthz" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
    elapsed=$((elapsed + 1))
  done
  echo "timed out after ${ready_timeout}s waiting for /healthz through the port-forward" >&2
  return 1
}

if ! wait_for_health; then
  exit 1
fi

# Same helpers as smoke-test-image.sh: each records a failure and keeps going.
assert_status() {
  local path="$1" want="$2" url="${3:-$base_url}" got
  got="$(curl --silent --output /dev/null --write-out '%{http_code}' "${url}${path}")" || got=""
  if [[ $got != "$want" ]]; then
    echo "GET ${url}${path}: want status ${want}, got \"${got}\"" >&2
    fail=1
  fi
}

assert_contains() {
  local path="$1" needle="$2" url="${3:-$base_url}" body
  body="$(curl --silent "${url}${path}")" || body=""
  if [[ $body != *"$needle"* ]]; then
    echo "GET ${url}${path}: missing \"${needle}\"" >&2
    fail=1
  fi
}

assert_status "/healthz" "200" "$metrics_url"
# The pod reaches the store through the egress policy, so readiness is 200.
# The image smoke test, which has no store, expects 503 here.
assert_status "/readyz" "200" "$metrics_url"
assert_status "/metrics" "200" "$metrics_url"
assert_status "/metrics" "404"

assert_status "/" "200"
assert_contains "/" "<html"

if [[ $fail -ne 0 ]]; then
  echo "chart install test failed" >&2
  exit 1
fi

echo "chart install test passed"
