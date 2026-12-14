#!/bin/sh
# Smoke test for the self-hosted stack (Slice 6.3): what docs/SELF_HOSTING.md
# tells an operator to do, from nothing to a signed-in first account.
#
#   deploy/smoke-test.sh
#
# Builds the images from this checkout, writes a fresh .env with
# init-env.sh, starts the stack on https://localhost:18443 (Caddy's local
# CA), and checks:
#   - every service turns healthy, and the images run as non-root users;
#   - the API and worker are connected as vaultly_app, not the owner;
#   - a closed instance still lets the first account sign up, verify its
#     email (through Mailpit) and sign in, and then refuses a second;
#   - the web app answers on the domain, with the API on the same origin;
#   - rotating to a second master key works (migrate rotate-keys);
#   - restarting runs the migrations again harmlessly.
# Removes the stack and its volumes on exit. Needs Docker with Compose v2,
# curl and openssl. KEEP=1 leaves the stack running.
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
work=$(mktemp -d)
project=vaultly-smoke
https_port=${SMOKE_HTTPS_PORT:-18443}
mailpit_port=${SMOKE_MAILPIT_PORT:-18025}
url="https://localhost:$https_port"
env_file="$work/.env"

dc() {
	docker compose -p "$project" --env-file "$env_file" \
		-f "$here/docker-compose.yml" -f "$here/smoke/compose.smoke.yml" "$@"
}

cleanup() {
	status=$?
	if [ "$status" -ne 0 ]; then
		echo "smoke: FAILED; recent logs:" >&2
		dc logs --tail 40 >&2 || true
	fi
	if [ "${KEEP:-}" = 1 ]; then
		echo "smoke: KEEP=1, leaving $project running (env in $env_file)"
	else
		dc down -v --remove-orphans >/dev/null 2>&1 || true
		rm -rf "$work"
	fi
	exit "$status"
}
trap cleanup EXIT INT TERM

fail() {
	echo "smoke: FAIL: $*" >&2
	exit 1
}
step() { echo "smoke: $*"; }

# 1. The guide's steps: generate .env, set email, start.
"$here/init-env.sh" localhost "$env_file" >/dev/null
cat >>"$env_file" <<EOT
VAULTLY_URL=$url
HTTP_PORT=${SMOKE_HTTP_PORT:-18080}
HTTPS_PORT=$https_port
MAILPIT_PORT=$mailpit_port
SIGNUP_MODE=closed
EMAIL_FROM_ADDRESS=vaultly@example.com
SMTP_ADDR=mailpit:1025
SMTP_TLS=none
SMTP_ALLOW_INSECURE=true
SOURCE_URL=https://git.example.com/smoke/vaultly
EOT

step "building images"
dc build --quiet
step "starting the stack"
dc up -d --wait --wait-timeout 300 || fail "the stack didn't become healthy"

for svc in postgres redis api worker web caddy; do
	health=$(docker inspect --format '{{.State.Health.Status}}' "$(dc ps -q "$svc")")
	[ "$health" = healthy ] || fail "$svc is $health"
done
[ "$(docker inspect --format '{{.State.ExitCode}}' "$(dc ps -aq migrate)")" = 0 ] || fail "migrate didn't exit 0"
step "every service is healthy"

for svc in api worker web; do
	user=$(docker inspect --format '{{.Config.User}}' "$(dc ps -q "$svc")")
	case $user in "" | root | 0 | 0:*) fail "$svc runs as root ($user)" ;; esac
done
step "the images run as non-root users"

roles=$(dc exec -T postgres psql -U vaultly -d vaultly -tAc \
	"SELECT string_agg(DISTINCT usename, ',') FROM pg_stat_activity
	 WHERE datname = 'vaultly' AND backend_type = 'client backend' AND pid <> pg_backend_pid()")
[ "$roles" = vaultly_app ] || fail "the app connects as '$roles', want vaultly_app only"
step "the API and worker are connected as vaultly_app"

c() { curl -ksS --max-time 20 "$@"; }

instance=$(c "$url/api/v1/instance")
echo "$instance" | grep -q '"setupRequired":true' || fail "/instance: $instance"
echo "$instance" | grep -q '"signupMode":"closed"' || fail "/instance: $instance"
c -f -o /dev/null "$url/signup" || fail "the sign-up page didn't load"
c -f "$url/" | grep -q 'git.example.com/smoke/vaultly' || fail "the homepage doesn't link SOURCE_URL"
c -f "$url/robots.txt" | grep -q "$url/sitemap.xml" || fail "robots.txt doesn't use the instance's URL"
step "the web app serves the domain, configured at run time"

email=owner@example.com
password=smoke-test-password-1
status=$(c -o "$work/register.json" -w '%{http_code}' -H 'Content-Type: application/json' \
	-d "{\"email\":\"$email\",\"password\":\"$password\",\"fullName\":\"First Owner\"}" \
	"$url/api/v1/auth/register")
[ "$status" = 201 ] || fail "registering the first account answered $status: $(cat "$work/register.json")"
step "the first account registered on a closed instance"

token=""
for _ in $(seq 1 30); do
	id=$(curl -sS "http://127.0.0.1:$mailpit_port/api/v1/search?query=to:$email" | grep -o '"ID":"[^"]*"' | head -1 | cut -d'"' -f4 || true)
	if [ -n "$id" ]; then
		token=$(curl -sS "http://127.0.0.1:$mailpit_port/api/v1/message/$id" | grep -o 'verify-email#token=[A-Za-z0-9_-]*' | head -1 | cut -d= -f2)
		[ -n "$token" ] && break
	fi
	sleep 2
done
[ -n "$token" ] || fail "no verification email reached Mailpit"
status=$(c -o "$work/verify.json" -w '%{http_code}' -H 'Content-Type: application/json' \
	-d "{\"token\":\"$token\"}" "$url/api/v1/auth/verify-email")
[ "$status" = 200 ] || fail "verifying the email answered $status: $(cat "$work/verify.json")"
step "the worker sent the verification email, and the link verified the address"

status=$(c -o "$work/login.json" -w '%{http_code}' -H 'Content-Type: application/json' \
	-d "{\"email\":\"$email\",\"password\":\"$password\"}" "$url/api/v1/auth/login")
[ "$status" = 200 ] || fail "signing in answered $status: $(cat "$work/login.json")"
grep -q '"accessToken"' "$work/login.json" || fail "signing in returned no access token"
step "the first account signed in"

status=$(c -o "$work/second.json" -w '%{http_code}' -H 'Content-Type: application/json' \
	-d '{"email":"second@example.com","password":"smoke-test-password-2","fullName":"Second"}' \
	"$url/api/v1/auth/register")
if [ "$status" != 403 ] || ! grep -q signup_closed "$work/second.json"; then
	fail "a second sign-up answered $status: $(cat "$work/second.json")"
fi
step "a second sign-up is refused"

# Master key rotation (Slice 6.4): add key 2 and seal with it, restart,
# re-encrypt, and the API and worker still work together on the new key.
emails_for() {
	curl -sS "http://127.0.0.1:$mailpit_port/api/v1/search?query=to:$1" | grep -o '"messages_count":[0-9]*' | cut -d: -f2
}
before=$(emails_for "$email")
echo >>"$env_file" # in case the file doesn't end with a newline
cat >>"$env_file" <<EOT
VAULT_MASTER_KEYS=2:$(openssl rand -hex 32)
VAULT_MASTER_KEY_ID=2
EOT
dc up -d --wait --wait-timeout 120 >/dev/null || fail "the stack didn't come back with key 2"
dc run --rm migrate rotate-keys >"$work/rotate.log" 2>&1 || fail "rotate-keys failed: $(cat "$work/rotate.log")"
grep -q "sealing with key 2" "$work/rotate.log" || fail "rotate-keys didn't seal with key 2: $(cat "$work/rotate.log")"
c -f -o /dev/null -H 'Content-Type: application/json' -d "{\"email\":\"$email\"}" \
	"$url/api/v1/auth/password-reset/request" || fail "requesting a password reset failed"
after=$before
for _ in $(seq 1 30); do
	after=$(emails_for "$email")
	[ "$after" -gt "$before" ] && break
	sleep 2
done
[ "$after" -gt "$before" ] || fail "no email after rotating: the worker can't open what the API seals with key 2"
step "rotated to master key 2: rotate-keys ran, and email still flows"

dc restart api worker >/dev/null
dc up -d --wait --wait-timeout 120 >/dev/null || fail "the stack didn't come back after a restart"
dc run --rm migrate >/dev/null || fail "running migrate again failed"
step "restarting and re-running migrate is harmless"

step "PASS"
