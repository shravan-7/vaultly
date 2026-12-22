#!/bin/sh
# Writes a Vaultly .env with new secrets (docs/SELF_HOSTING.md).
#
#   ./init-env.sh DOMAIN [FILE]
#
# FILE defaults to .env next to this script. It refuses to overwrite an
# existing file: new keys can't decrypt the data the old ones encrypted.
# Needs openssl.
set -eu

domain=${1:?usage: init-env.sh DOMAIN [FILE]}
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
out=${2:-$here/.env}

if [ -e "$out" ]; then
	echo "init-env: $out exists; not overwriting it (its keys encrypt your data)" >&2
	exit 1
fi
command -v openssl >/dev/null 2>&1 || {
	echo "init-env: openssl is required" >&2
	exit 1
}

umask 077
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$tmp/jwt.pem" 2>/dev/null
openssl pkey -in "$tmp/jwt.pem" -pubout -out "$tmp/jwt.pub" 2>/dev/null


# set_var KEY VALUE: replaces KEY's line, or appends it. Values come through
# the environment so no character in them is interpreted.
set_var() {
	K=$1 V=$2 awk 'BEGIN { k = ENVIRON["K"]; v = ENVIRON["V"] }
		index($0, k "=") == 1 { print k "=" v; done = 1; next }
		{ print }
		END { if (!done) print k "=" v }' "$out" >"$tmp/env"
	cat "$tmp/env" >"$out"
}

# Generated into variables first: a failure in an assignment's command
# substitution stops the script (set -e), where one in an argument wouldn't.
postgres_password=$(openssl rand -hex 24)
app_db_password=$(openssl rand -hex 24)
redis_password=$(openssl rand -hex 24)
master_key=$(openssl rand -hex 32)
backup_passphrase=$(openssl rand -hex 24)
jwt_private=$(openssl base64 -A -in "$tmp/jwt.pem")
jwt_public=$(openssl base64 -A -in "$tmp/jwt.pub")

cp "$here/.env.example" "$out"
set_var VAULTLY_DOMAIN "$domain"
set_var POSTGRES_PASSWORD "$postgres_password"
set_var APP_DB_PASSWORD "$app_db_password"
set_var REDIS_PASSWORD "$redis_password"
set_var VAULT_MASTER_KEY "$master_key"
set_var BACKUP_PASSPHRASE "$backup_passphrase"
set_var JWT_PRIVATE_KEY "$jwt_private"
set_var JWT_PUBLIC_KEY "$jwt_public"
chmod 600 "$out"

echo "init-env: wrote $out for https://$domain"
echo "init-env: next, set EMAIL_FROM_ADDRESS and the SMTP settings in it, then: docker compose up -d"
echo "init-env: keep a copy of VAULT_MASTER_KEY and BACKUP_PASSPHRASE off this machine, apart from the backups"
