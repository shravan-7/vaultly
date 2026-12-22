#!/bin/sh
# What the chart must refuse, and what it must never contain. Needs helm.
set -eu
chart=$(CDPATH='' cd -- "$(dirname -- "$0")/../vaultly" && pwd)
ok="--set url=https://vault.example.com --set config.TRUSTED_PROXIES=10.42.0.0/16"

fail() {
	echo "chart: FAIL: $*" >&2
	exit 1
}
# refuses MESSAGE ARGS...: rendering fails, saying MESSAGE.
refuses() {
	want=$1
	shift
	if out=$(helm template vaultly "$chart" "$@" 2>&1); then fail "accepted: $*"; fi
	echo "$out" | grep -qF "$want" || fail "$*: want \"$want\", got: $out"
}

refuses "url is required"
refuses "config.TRUSTED_PROXIES is required" --set url=https://vault.example.com
# shellcheck disable=SC2086 # two words
{
	refuses "is a secret" $ok --set config.VAULT_MASTER_KEY=x
	refuses "is a secret" $ok --set config.SMTP_PASSWORD=x
	refuses "is a secret" $ok --set config.VAULT_TOKEN=x
	refuses "is a secret" $ok --set config.AUDIT_STREAM_URL=x
	refuses "is a secret" $ok --set config.OTEL_EXPORTER_OTLP_HEADERS=x
	refuses "is set by the chart" $ok --set config.APP_WEB_URL=x
	refuses "url must be like" $ok --set url=vault.example.com
	values=$(mktemp)
	echo 'config: { OIDC_CLIENT_ID: 259254409320529922 }' >"$values"
	refuses "put the number in quotes" $ok -f "$values"
	echo 'config: { OIDC_CLIENT_ID: "259254409320529922", SIGNUP_MODE: }' >"$values"
	helm template vaultly "$chart" $ok -f "$values" >"$values.out" || fail "a quoted number and an empty setting"
	grep -q 'OIDC_CLIENT_ID: "259254409320529922"' "$values.out" || fail "the client id changed"
	if grep -q 'SIGNUP_MODE' "$values.out"; then fail "an empty setting is written"; fi
	rm -f "$values" "$values.out"
	# Kubernetes' limit for a CronJob, which only an install would tell.
	long=$(helm template platform-security-team-production-europe-1-x "$chart" $ok --set backup.enabled=true \
		--set backup.volume.existingClaim=b --show-only templates/backup.yaml | sed -n 's/^  name: //p')
	[ "${#long}" -le 52 ] || fail "the CronJob's name is too long: $long"
	refuses "there is one worker" $ok --set worker.replicas=2
	refuses "must be volume or s3" $ok --set exports.storage=disk
	refuses "existingClaim is required" $ok --set backup.enabled=true

	# Only the migration and backup jobs may have the owner's credentials.
	for t in api worker web; do
		if helm template vaultly "$chart" $ok --show-only "templates/$t.yaml" | grep -q vaultly-owner; then
			fail "$t has the owner's Secret"
		fi
	done
	# Every pod that opens the master keys can sign in to what keeps them, and
	# no other pod can.
	kms="--set serviceAccountName=kms --set config.VAULT_K8S_ROLE=vaultly --set backup.enabled=true --set backup.volume.existingClaim=b"
	for t in api worker backup web migrate; do
		out=$(helm template vaultly "$chart" $ok $kms --show-only "templates/$t.yaml")
		got=$(echo "$out" | grep -cE 'serviceAccountName: kms|audience: vault|mountPath: /var/run/secrets/vaultly-vault' || true)
		case $t in web | migrate) want=0 ;; *) want=3 ;; esac
		[ "$got" = "$want" ] || fail "$t: $got of $want parts of the key provider's sign-in"
	done
	# The backup job reads each of them from where the API does.
	out=$(helm template vaultly "$chart" $ok $kms --set config.AWS_KMS_ACCESS_KEY_ID=x --show-only templates/backup.yaml)
	for want in "configMapKeyRef: { name: vaultly, key: AWS_KMS_ACCESS_KEY_ID }" "configMapKeyRef: { name: vaultly, key: VAULT_K8S_ROLE }" \
		"secretKeyRef: { name: vaultly-app, key: AWS_KMS_SECRET_ACCESS_KEY, optional: true }"; do
		echo "$out" | grep -qF "$want" || fail "the backup job lacks $want"
	done
	# With a bucket there's no volume to share.
	if helm template vaultly "$chart" $ok --set exports.storage=s3 | grep -q PersistentVolumeClaim; then
		fail "a volume with exports.storage=s3"
	fi
}

# The owner's password must not reach the app's settings.
secrets=$(mktemp -d)
trap 'rm -rf "$secrets"' EXIT
for bad in 'postgres://o:p@h' 'postgres://o:p@h/' 'postgres://o:p/w@h/db' 'postgres://o:p@w@h/db' 'mysql://o:p@h/db' \
	'postgres://o@h/db?user=o&password=p' 'postgres://o:p@h/db?password=p' 'postgres://o:p@h/db?sslmode=require&pass%77ord=p' \
	'postgres://o:p@h/db?passfile=/x' 'postgres://o:p@h?x/db' 'postgres://o:p@h/db
password=p'; do
	if OWNER_DATABASE_URL=$bad REDIS_URL=x "$chart/../init-secrets.sh" "$secrets/bad" >/dev/null 2>&1; then fail "accepted $bad"; fi
done
OWNER_DATABASE_URL='postgres://o:p%40w@h:1/db?sslmode=verify-full&sslrootcert=/ca.pem' REDIS_URL=x "$chart/../init-secrets.sh" "$secrets/ok" >/dev/null
grep -q '^DATABASE_URL=postgres://vaultly_app:[0-9a-f]*@h:1/db?sslmode=verify-full&sslrootcert=/ca.pem$' "$secrets/ok/app.env" || fail "the app's DATABASE_URL"
if grep -q 'p%40w' "$secrets/ok/app.env"; then fail "the owner's password is in app.env"; fi

echo "chart: refuses what it should"
