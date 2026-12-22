#!/bin/sh
# What the chart must refuse, and what it must never contain. Needs helm.
set -eu
chart=$(CDPATH='' cd -- "$(dirname -- "$0")/../vaultly" && pwd)
ok="--set url=https://vault.example.com"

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
# shellcheck disable=SC2086 # two words
{
	refuses "is a secret" $ok --set config.VAULT_MASTER_KEY=x
	refuses "is a secret" $ok --set config.SMTP_PASSWORD=x
	refuses "there is one worker" $ok --set worker.replicas=2
	refuses "must be volume or s3" $ok --set exports.storage=disk
	refuses "existingClaim is required" $ok --set backup.enabled=true

	# Only the migration and backup jobs may have the owner's credentials.
	for t in api worker web; do
		if helm template vaultly "$chart" $ok --show-only "templates/$t.yaml" | grep -q vaultly-owner; then
			fail "$t has the owner's Secret"
		fi
	done
	# With a bucket there's no volume to share.
	if helm template vaultly "$chart" $ok --set exports.storage=s3 | grep -q PersistentVolumeClaim; then
		fail "a volume with exports.storage=s3"
	fi
}
echo "chart: refuses what it should"
