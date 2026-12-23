#!/bin/sh
# The smoke test on Kubernetes (Slice 11.3): installs the chart in a kind
# cluster as docs/SELF_HOSTING.md says to, against a Postgres and a Redis of
# its own, and uses it through the ingress.
#
#   deploy/helm/kind-test.sh
#
# Builds the images from this checkout. Checks that several API and web
# replicas work as one behind the ingress, that there is one worker, that an
# export the worker writes downloads from any API replica, that the backup job
# runs, and that an upgrade runs the migrations and drops no request. The
# cluster is removed on exit (KEEP=1 leaves it). Needs Docker, kind, kubectl,
# helm, curl and openssl.
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
repo=$(CDPATH='' cd -- "$here/.." && pwd)
work=$(mktemp -d)
name=kind
cluster=${KIND_CLUSTER:-vaultly-test}
prefix=vaultly-kind
# Pinned like the images' bases.
node=kindest/node:v1.37.0@sha256:a1ed56cfb0e7b93589bdf97c8cd566405a265939e3620fc4f5de89adff580ae5
traefik=43.3.1
https_port=${KIND_HTTPS_PORT:-48443}
mailpit_port=${KIND_MAILPIT_PORT:-48025}
export KUBECONFIG="$work/kubeconfig"
# shellcheck source-path=SCRIPTDIR source=../smoke/stack.sh
. "$here/smoke/stack.sh"
url="https://vaultly.localhost:$https_port"

k() { kubectl "$@"; }
c() { curl -ksS --max-time 20 --resolve "vaultly.localhost:$https_port:127.0.0.1" "$@"; }

cleanup() {
	status=$?
	if [ "$status" -ne 0 ]; then
		echo "kind: FAILED; the cluster:" >&2
		k get pods,jobs,pvc -o wide >&2 || true
		k get events --sort-by=.lastTimestamp | tail -20 >&2 || true
		for part in migrate api worker web backup; do
			k logs -l "app.kubernetes.io/component=$part" --tail 30 --prefix >&2 || true
		done
	fi
	[ -z "${forward:-}" ] || kill "$forward" 2>/dev/null || true
	if [ "${KEEP:-}" = 1 ]; then
		echo "kind: KEEP=1, leaving cluster $cluster (KUBECONFIG=$KUBECONFIG)"
	else
		kind delete cluster --name "$cluster" >/dev/null 2>&1 || true
		rm -rf "$work"
	fi
	exit "$status"
}
trap cleanup EXIT INT TERM

if kind get clusters 2>/dev/null | grep -qx "$cluster"; then
	echo "kind: a cluster $cluster exists already: delete it, or set KIND_CLUSTER" >&2
	trap - EXIT
	exit 1
fi

step "building the images"
docker build -q -f "$repo/docker/server.Dockerfile" --target api -t "$prefix-api:test" "$repo/apps/api" >/dev/null
docker build -q -f "$repo/docker/server.Dockerfile" --target worker -t "$prefix-worker:test" "$repo/apps/api" >/dev/null
docker build -q -f "$repo/docker/web.Dockerfile" -t "$prefix-web:test" "$repo/apps/web" >/dev/null

step "creating the cluster"
cat >"$work/kind.yaml" <<EOT
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
  - role: control-plane
    extraPortMappings:
      - { containerPort: 30443, hostPort: $https_port, listenAddress: 127.0.0.1 }
EOT
kind create cluster --name "$cluster" --image "$node" --config "$work/kind.yaml" --wait 120s >/dev/null 2>&1 || fail "no cluster"
kind load docker-image --name "$cluster" "$prefix-api:test" "$prefix-worker:test" "$prefix-web:test" >/dev/null 2>&1
helm install traefik traefik --repo https://traefik.github.io/charts --version "$traefik" \
	--set service.spec.type=NodePort --set ports.websecure.nodePort=30443 --wait --timeout 3m >/dev/null
k apply -f "$here/helm/test/infra.yaml" >/dev/null
k wait --for=condition=Ready pod/postgres pod/redis pod/mailpit --timeout=180s >/dev/null
k wait --for=condition=Complete job/exports-owner --timeout=60s >/dev/null

step "installing the chart"
OWNER_DATABASE_URL='postgres://vaultly_owner:owner-password-1@postgres:5432/vaultly?sslmode=disable' \
	REDIS_URL='redis://:redis-password-1@redis:6379/0' "$here/helm/init-secrets.sh" "$work/secrets" >/dev/null
k create secret generic vaultly-app --from-env-file="$work/secrets/app.env" >/dev/null
k create secret generic vaultly-owner --from-env-file="$work/secrets/owner.env" >/dev/null
chart() {
	helm upgrade --install vaultly "$here/helm/vaultly" -f "$here/helm/test/values.yaml" --set "url=$url" \
		--wait --timeout 5m "$@" >"$work/helm.log" 2>&1 || fail "helm: $(cat "$work/helm.log")"
}
chart
k port-forward pod/mailpit "$mailpit_port:8025" >/dev/null 2>&1 &
forward=$!

pods() { k get pods -l "app.kubernetes.io/component=$1" --field-selector=status.phase=Running -o name | wc -l; }
[ "$(pods api)" -eq 2 ] && [ "$(pods web)" -eq 2 ] && [ "$(pods worker)" -eq 1 ] || fail "not 2 API, 2 web and 1 worker pods"
if k get pod -l app.kubernetes.io/component=api -o yaml | grep -q vaultly-owner; then fail "the API has the owner's Secret"; fi
step "2 API replicas, 2 web replicas and 1 worker are ready"

# The ingress learns of ready pods a moment later, of the web app's and the
# API's separately.
for path in /healthz /api/v1/instance; do
	for _ in $(seq 1 30); do c -f -o /dev/null "$url$path" 2>/dev/null && break; sleep 1; done
done
c "$url/signup" | grep -qi '<html' || fail "the web app doesn't answer through the ingress"
c "$url/api/v1/instance" | grep -q '"setupRequired":true' || fail "the API doesn't answer through the ingress"
write_data
read_data
write_export
# From every API replica, whichever the ingress picks.
for _ in 1 2 3 4 5 6; do read_export; done
step "signed up through the ingress; the export the worker wrote downloads from any API replica"

for p in $(k get pods -l app.kubernetes.io/component=api -o name); do
	k logs "$p" | grep -q '"path":"/api/v1' || fail "$p answered nothing: the replicas don't share the work"
done
step "both API replicas took part"

k create job --from=cronjob/vaultly-backup backup-now >/dev/null
k wait --for=condition=Complete job/backup-now --timeout=90s >/dev/null || fail "the backup job"
k logs job/backup-now | grep -q 'and 1 export files' || fail "the backup: $(k logs job/backup-now)"
step "the backup job wrote a backup"

# Upgrade everything while someone uses it.
migrated() { k get events --field-selector involvedObject.name=vaultly-migrate,reason=Completed -o name | wc -l; }
before=$(migrated)
web_before=$(k get pods -l app.kubernetes.io/component=web -o name | sort)
: >"$work/dropped"
(while [ ! -e "$work/stop" ]; do
	for path in /api/v1/instance /signup; do
		code=$(c -o /dev/null -w '%{http_code}' "$url$path" || true)
		[ "$code" = 200 ] || echo "$path $code" >>"$work/dropped"
	done
	sleep 0.1
done) &
load=$!
chart --set config.TRASH_RETENTION_DAYS=60 --set-string web.podAnnotations.test=upgrade
sleep 2
touch "$work/stop"
wait "$load"
[ ! -s "$work/dropped" ] || fail "requests failed during the upgrade: $(sort "$work/dropped" | uniq -c)"
[ "$(k get configmap vaultly -o jsonpath='{.data.TRASH_RETENTION_DAYS}')" = 60 ] || fail "the setting didn't change"
[ "$(migrated)" -gt "$before" ] || fail "the migrations didn't run before the upgrade"
[ "$(k get pods -l app.kubernetes.io/component=web -o name | sort)" != "$web_before" ] || fail "the web app wasn't replaced"
[ "$(pods worker)" -eq 1 ] || fail "$(pods worker) workers after the upgrade"
read_data
step "upgraded: the migrations ran again, every request to the API and web app was answered, and the data reads back"

step "PASS"
