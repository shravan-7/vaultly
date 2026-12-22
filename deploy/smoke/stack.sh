# shellcheck shell=sh
# What the deployment tests share (sourced by upgrade-test.sh, backup-test.sh
# and, for the parts without Compose, helm/kind-test.sh): a stack on
# https://localhost with Mailpit, data written to it as a person would, and the
# same data read back. The caller sets:
#
#   here, work          the deploy directory; a temporary directory
#   name, project       what messages start with; the Compose project
#   http_port, https_port, mailpit_port
#
# shellcheck disable=SC2154 # set by the caller

url="https://localhost:$https_port"
env_file="$work/.env"
mp="http://127.0.0.1:$mailpit_port/api/v1"

dc() {
	docker compose -p "$project" --env-file "$env_file" \
		-f "$here/docker-compose.yml" -f "$here/smoke/compose.smoke.yml" "$@"
}

fail() {
	echo "$name: FAIL: $*" >&2
	exit 1
}
step() { echo "$name: $*"; }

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

# write_env IMAGE_PREFIX VERSION: the stack's settings, with new keys.
write_env() {
	"$here/init-env.sh" localhost "$env_file" >/dev/null
	cat >>"$env_file" <<EOT

VAULTLY_URL=$url
VAULTLY_IMAGE_PREFIX=$1
VAULTLY_VERSION=$2
HTTP_PORT=$http_port
HTTPS_PORT=$https_port
MAILPIT_PORT=$mailpit_port
SIGNUP_MODE=closed
EMAIL_FROM_ADDRESS=vaultly@example.com
SMTP_ADDR=mailpit:1025
SMTP_TLS=none
SMTP_ALLOW_INSECURE=true
EOT
}

# set_images IMAGE_PREFIX VERSION: the images the stack runs from now on.
set_images() {
	sed -e "s|^VAULTLY_IMAGE_PREFIX=.*|VAULTLY_IMAGE_PREFIX=$1|" -e "s|^VAULTLY_VERSION=.*|VAULTLY_VERSION=$2|" \
		"$env_file" >"$work/env.next"
	cat "$work/env.next" >"$env_file"
}

schema_version() { dc exec -T postgres psql -U vaultly -d vaultly -tAc 'SELECT version FROM schema_migrations'; }

email=owner@example.com
password=upgrade-test-password-1

# write_data: an account with a second factor, a workspace, a vault, and a
# secret with two versions.
write_data() {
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
}

# read_data: all of write_data, through the API.
read_data() {
	api GET "/vaults/$vault/secrets/$secret?reveal=true" "" "$access" "$ws" >/dev/null
	[ "$(status)" = 200 ] || fail "reveal: $(status) $(cat "$work/body")"
	grep -q '"key":"sk_before_v2"' "$work/body" || fail "the secret's value changed: $(cat "$work/body")"
	api GET "/vaults/$vault/secrets/$secret/versions" "" "$access" "$ws" >/dev/null
	[ "$(grep -o '"versionNumber":[0-9]*' "$work/body" | sort -u | wc -l)" -eq 2 ] || fail "history: $(cat "$work/body")"
	api POST /auth/login "{\"email\":\"$email\",\"password\":\"$password\"}" >/dev/null
	grep -q '"mfaRequired":true' "$work/body" || fail "sign-in: $(cat "$work/body")"
}

# write_export: a .env export of the vault, once the worker has built it.
write_export() {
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
}

# read_export: downloads it.
read_export() {
	api POST "/vaults/$vault/exports/$export_id/link" "" "$access" "$ws" >/dev/null
	[ "$(status)" = 200 ] || fail "export link: $(status) $(cat "$work/body")"
	link="$url/api/v1$(field path | sed 's/\\u0026/\&/g')"
	c "$link" >"$work/export"
	grep -q sk_before_v2 "$work/export" || fail "the export file didn't come back: $(head -c 300 "$work/export")"
}
