#!/bin/sh
# Restore test (Slice 11.2): run the previous release, write data, back it
# up, restore the backup with this checkout on an empty stack, and read the
# data back.
#
#   deploy/backup-test.sh VERSION
#
# VERSION is a published release, e.g. 0.5.0: its images are pulled, not
# built. The backup is taken with that release's own command, or with this
# checkout's when it hasn't one (before 0.6.0). The stack runs on
# https://localhost:28443 with Mailpit, and is removed on exit (KEEP=1 leaves
# it). Needs Docker with Compose v2, curl and openssl.
set -eu

version=${1:?usage: backup-test.sh VERSION, e.g. 0.5.0}
version=${version#v}
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
repo=$(CDPATH='' cd -- "$here/.." && pwd)
work=$(mktemp -d)
project=vaultly-restore
name=restore
released=ghcr.io/shravan-7/vaultly
prefix=vaultly-restore
http_port=${RESTORE_HTTP_PORT:-28080}
https_port=${RESTORE_HTTPS_PORT:-28443}
mailpit_port=${RESTORE_MAILPIT_PORT:-28025}
# shellcheck source-path=SCRIPTDIR source=smoke/stack.sh
. "$here/smoke/stack.sh"

cleanup() {
	status=$?
	if [ "$status" -ne 0 ]; then
		echo "restore: FAILED; recent logs:" >&2
		dc logs --tail 40 >&2 || true
	fi
	if [ "${KEEP:-}" = 1 ]; then
		echo "restore: KEEP=1, leaving $project running (files in $work)"
	else
		dc down -v --remove-orphans >/dev/null 2>&1 || true
		rm -rf "$work"
	fi
	exit "$status"
}
trap cleanup EXIT INT TERM

migrate() { dc run --rm -T --no-deps "$@"; }

step "building this checkout, pulling $version"
for t in api worker; do
	docker build -q -f "$repo/docker/server.Dockerfile" --target "$t" -t "$prefix-$t:to" "$repo/apps/api" >/dev/null
done
# The web app has no part in this: the release's serves both.
docker pull -q "$released-web:$version" >/dev/null
docker tag "$released-web:$version" "$prefix-web:to"

write_env "$released" "$version"
step "starting $version"
dc up -d --wait --wait-timeout 300 --no-build --quiet-pull >/dev/null || fail "$version didn't become healthy"
write_data
# An export, so there's a file as well as rows.
delete_mail
api POST /auth/2fa/email/code "" "$access" >/dev/null
mail_text "verification code"
api POST /auth/reverify "{\"code\":\"$(grep -o '[0-9]\{6\}' "$work/mail" | head -1)\"}" "$access" >/dev/null
[ "$(status)" = 200 ] || fail "confirm it's you: $(status) $(cat "$work/body")"
api POST "/vaults/$vault/exports" '{"format":"env"}' "$access" "$ws" >/dev/null
[ "$(status)" = 202 ] || fail "export: $(status) $(cat "$work/body")"
export_id=$(field id)
for _ in $(seq 1 30); do
	api GET "/vaults/$vault/exports" "" "$access" "$ws" >/dev/null
	grep -q '"status":"ready"' "$work/body" && break
	sleep 1
done
grep -q '"status":"ready"' "$work/body" || fail "the export isn't ready: $(cat "$work/body")"
before=$(schema_version)
step "wrote an account, a workspace, a secret with 2 versions and an export on $version (schema $before)"

backup="$work/vaultly.backup"
is_backup() { head -c 21 "$backup" | grep -q '^age-encryption.org/v1'; }
# Its own command, or it isn't the previous release's backup that's tested.
by=$version
case $version in
0.[0-5].*) by="this checkout" && set_images "$prefix" to ;;
esac
migrate migrate backup >"$backup" 2>"$work/log" || fail "backup: $(cat "$work/log")"
is_backup || fail "that isn't a backup: $(head -c 300 "$backup")"
step "backed up with $by, while it ran: $(wc -c <"$backup") bytes"
for secret_value in "$(sed -n 's/^VAULT_MASTER_KEY=//p' "$env_file")" sk_before owner@example.com; do
	if grep -qF "$secret_value" "$backup"; then fail "the backup isn't encrypted"; fi
done

step "removing everything, and restoring with this checkout"
dc down -v >/dev/null 2>&1
set_images "$prefix" to
dc up -d --wait --wait-timeout 120 postgres >/dev/null 2>&1 || fail "postgres didn't start"
migrate migrate restore -check - <"$backup" || fail "restore -check"
if migrate -e VAULT_MASTER_KEY="$(openssl rand -hex 32)" migrate restore - <"$backup" >"$work/log" 2>&1; then
	fail "it restored with the wrong master key"
fi
grep -q "master keys don't open this backup" "$work/log" || fail "the wrong master key: $(cat "$work/log")"
migrate migrate restore - <"$backup" || fail "restore"
if migrate migrate restore - <"$backup" >"$work/log" 2>&1; then
	fail "it restored over existing data"
fi
dc up -d --wait --wait-timeout 300 --no-build --quiet-pull >/dev/null || fail "the restored stack didn't become healthy"
step "restored: schema $before -> $(schema_version)"

read_data
api POST "/vaults/$vault/exports/$export_id/link" "" "$access" "$ws" >/dev/null
[ "$(status)" = 200 ] || fail "export link: $(status) $(cat "$work/body")"
link="$url/api/v1$(field path | sed 's/\\u0026/\&/g')"
c "$link" >"$work/export"
grep -q sk_before_v2 "$work/export" || fail "the export file didn't come back: $(head -c 300 "$work/export")"
step "the secret, its history and the export file read back, and sign-in still asks for the second factor"

step "PASS"
