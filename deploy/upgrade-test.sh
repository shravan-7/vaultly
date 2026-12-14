#!/bin/sh
# Upgrade test (Slice 6.7): start the previous version, write data, upgrade
# to this checkout's images, and read the data back.
#
#   deploy/upgrade-test.sh FROM_REF
#
# FROM_REF is a git ref (the previous release's tag, e.g. v0.1.0, or a
# commit) from Slice 6.3 on. Its images are built from a worktree of that
# ref; this checkout's images are the upgrade. The stack (this checkout's
# deploy/docker-compose.yml) runs on https://localhost:18443 with Mailpit,
# and is removed on exit (KEEP=1 leaves it). Needs Docker with Compose v2,
# git, curl and openssl.
set -eu

from=${1:?usage: upgrade-test.sh FROM_REF}
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
repo=$(git -C "$here" rev-parse --show-toplevel)
from_sha=$(git -C "$repo" rev-parse --verify "$from^{commit}")
work=$(mktemp -d)
project=vaultly-upgrade
prefix=vaultly-upgrade
https_port=${UPGRADE_HTTPS_PORT:-18443}
mailpit_port=${UPGRADE_MAILPIT_PORT:-18025}
url="https://localhost:$https_port"
env_file="$work/.env"
mp="http://127.0.0.1:$mailpit_port/api/v1"

dc() {
	docker compose -p "$project" --env-file "$env_file" \
		-f "$here/docker-compose.yml" -f "$here/smoke/compose.smoke.yml" "$@"
}

cleanup() {
	status=$?
	if [ "$status" -ne 0 ]; then
		echo "upgrade: FAILED; recent logs:" >&2
		dc logs --tail 40 >&2 || true
	fi
	if [ "${KEEP:-}" = 1 ]; then
		echo "upgrade: KEEP=1, leaving $project running (env in $env_file)"
	else
		dc down -v --remove-orphans >/dev/null 2>&1 || true
		git -C "$repo" worktree remove --force "$work/from" >/dev/null 2>&1 || true
		rm -rf "$work"
	fi
	exit "$status"
}
trap cleanup EXIT INT TERM

fail() {
	echo "upgrade: FAIL: $*" >&2
	exit 1
}
step() { echo "upgrade: $*"; }

# build TAG SOURCE_DIR: the three images, tagged $prefix-*:TAG.
build() {
	docker build -q -f "$2/docker/server.Dockerfile" --target api -t "$prefix-api:$1" "$2/apps/api" >/dev/null
	docker build -q -f "$2/docker/server.Dockerfile" --target worker -t "$prefix-worker:$1" "$2/apps/api" >/dev/null
	docker build -q -f "$2/docker/web.Dockerfile" -t "$prefix-web:$1" "$2/apps/web" >/dev/null
}

c() { curl -ksS --max-time 20 "$@"; }
# api METHOD PATH [JSON] [TOKEN] [WORKSPACE]: the response body; the status
# is in $work/status.
api() {
	set -- "$1" "$2" "${3:-}" "${4:-}" "${5:-}"
	c -o "$work/body" -w '%{http_code}' -X "$1" -H 'Content-Type: application/json' \
		${4:+-H "Authorization: Bearer $4"} ${5:+-H "X-Workspace-Id: $5"} \
		${3:+-d "$3"} "$url/api/v1$2" >"$work/status"
	cat "$work/body"
}
status() { cat "$work/status"; }
# field NAME: the first "NAME":"value" in the last body.
field() { grep -o "\"$1\":\"[^\"]*\"" "$work/body" | head -1 | cut -d'"' -f4; }

# mail_text SUBJECT: the newest email to $email with SUBJECT, as text, in
# $work/mail (a command substitution couldn't stop the script on failure).
mail_text() {
	q=$(printf '%s' "to:$email subject:\"$1\"" | sed 's/ /%20/g; s/"/%22/g')
	for _ in $(seq 1 30); do
		id=$(curl -sS "$mp/search?query=$q" | grep -o '"ID":"[^"]*"' | head -1 | cut -d'"' -f4 || true)
		if [ -n "$id" ]; then
			curl -sS "$mp/message/$id" | grep -o '"Text":"[^"]*"' | head -1 >"$work/mail"
			return 0
		fi
		sleep 2
	done
	fail "no email \"$1\" to $email"
}
delete_mail() { curl -sS -X DELETE "$mp/messages" >/dev/null; }

step "building $from ($(git -C "$repo" rev-parse --short "$from_sha")) and this checkout"
git -C "$repo" worktree add --detach "$work/from" "$from_sha" >/dev/null 2>&1
build from "$work/from"
build to "$repo"

"$here/init-env.sh" localhost "$env_file" >/dev/null
cat >>"$env_file" <<EOT

VAULTLY_URL=$url
VAULTLY_IMAGE_PREFIX=$prefix
VAULTLY_VERSION=from
HTTP_PORT=${UPGRADE_HTTP_PORT:-18080}
HTTPS_PORT=$https_port
MAILPIT_PORT=$mailpit_port
SIGNUP_MODE=closed
EMAIL_FROM_ADDRESS=vaultly@example.com
SMTP_ADDR=mailpit:1025
SMTP_TLS=none
SMTP_ALLOW_INSECURE=true
EOT

step "starting $from"
dc up -d --wait --wait-timeout 300 --no-build --quiet-pull >/dev/null || fail "$from didn't become healthy"

# Data, as a person would make it: an account with a second factor, a
# workspace, a vault, and a secret with two versions.
email=owner@example.com
password=upgrade-test-password-1
api POST /auth/register "{\"email\":\"$email\",\"password\":\"$password\",\"fullName\":\"Owner\"}" >/dev/null
[ "$(status)" = 201 ] || fail "register: $(status) $(cat "$work/body")"
mail_text "Verify your email"
token=$(grep -o 'verify-email#token=[A-Za-z0-9_-]*' "$work/mail" | cut -d= -f2)
api POST /auth/verify-email "{\"token\":\"$token\"}" >/dev/null
[ "$(status)" = 200 ] || fail "verify: $(status) $(cat "$work/body")"
api POST /auth/login "{\"email\":\"$email\",\"password\":\"$password\"}" >/dev/null
access=$(field accessToken)
[ -n "$access" ] || fail "login: $(cat "$work/body")"
delete_mail
api POST /auth/2fa/email/setup "{\"password\":\"$password\"}" "$access" >/dev/null
[ "$(status)" = 202 ] || fail "2fa setup: $(status) $(cat "$work/body")"
mail_text "verification code"
code=$(grep -o '[0-9]\{6\}' "$work/mail" | head -1)
api POST /auth/2fa/email/enable "{\"code\":\"$code\"}" "$access" >/dev/null
access=$(field accessToken)
[ -n "$access" ] || fail "2fa enable: $(cat "$work/body")"
api POST /workspaces '{"name":"Acme"}' "$access" >/dev/null
ws=$(field id)
api POST /vaults '{"name":"Production"}' "$access" "$ws" >/dev/null
vault=$(field id)
api POST "/vaults/$vault/secrets" '{"type":"api_key","label":"Stripe","fields":{"key":"sk_before_v1"}}' "$access" "$ws" >/dev/null
[ "$(status)" = 201 ] || fail "create secret: $(status) $(cat "$work/body")"
secret=$(field id)
api PATCH "/vaults/$vault/secrets/$secret" '{"fields":{"key":"sk_before_v2"}}' "$access" "$ws" >/dev/null
[ "$(status)" = 200 ] || fail "edit secret: $(status) $(cat "$work/body")"
before=$(dc exec -T postgres psql -U vaultly -d vaultly -tAc 'SELECT version FROM schema_migrations')
step "wrote an account, a workspace and a secret with 2 versions on $from (schema $before)"

step "upgrading to this checkout"
sed 's/^VAULTLY_VERSION=from$/VAULTLY_VERSION=to/' "$env_file" >"$work/env.next" && cat "$work/env.next" >"$env_file"
dc up -d --wait --wait-timeout 300 --no-build >/dev/null || fail "the upgrade didn't become healthy"
after=$(dc exec -T postgres psql -U vaultly -d vaultly -tAc 'SELECT version FROM schema_migrations')
[ "$(dc exec -T postgres psql -U vaultly -d vaultly -tAc 'SELECT dirty FROM schema_migrations')" = f ] || fail "schema is dirty"
step "upgraded: schema $before -> $after"

# Read it back.
api GET "/vaults/$vault/secrets/$secret?reveal=true" "" "$access" "$ws" >/dev/null
[ "$(status)" = 200 ] || fail "reveal after upgrade: $(status) $(cat "$work/body")"
grep -q '"key":"sk_before_v2"' "$work/body" || fail "the secret's value changed: $(cat "$work/body")"
api GET "/vaults/$vault/secrets/$secret/versions" "" "$access" "$ws" >/dev/null
[ "$(grep -o '"versionNumber":[0-9]*' "$work/body" | sort -u | wc -l)" -eq 2 ] || fail "history: $(cat "$work/body")"
api POST /auth/login "{\"email\":\"$email\",\"password\":\"$password\"}" >/dev/null
grep -q '"mfaRequired":true' "$work/body" || fail "sign-in after upgrade: $(cat "$work/body")"
step "after the upgrade: the secret and its history read back, and sign-in still asks for the second factor"

step "PASS"
