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

cp "$here/.env.example" "$out"

# set_var KEY VALUE: replaces KEY's line, or appends it. Values come through
# the environment so no character in them is interpreted.
set_var() {
	K=$1 V=$2 awk 'BEGIN { k = ENVIRON["K"]; v = ENVIRON["V"] }
		index($0, k "=") == 1 { print k "=" v; done = 1; next }
		{ print }
		END { if (!done) print k "=" v }' "$out" >"$tmp/env"
	cat "$tmp/env" >"$out"
}

set_var VAULTLY_DOMAIN "$domain"
set_var POSTGRES_PASSWORD "$(openssl rand -hex 24)"
set_var APP_DB_PASSWORD "$(openssl rand -hex 24)"
set_var REDIS_PASSWORD "$(openssl rand -hex 24)"
set_var VAULT_MASTER_KEY "$(openssl rand -hex 32)"
set_var JWT_PRIVATE_KEY "$(openssl base64 -A -in "$tmp/jwt.pem")"
set_var JWT_PUBLIC_KEY "$(openssl base64 -A -in "$tmp/jwt.pub")"
chmod 600 "$out"

echo "init-env: wrote $out for https://$domain"
echo "init-env: next, set EMAIL_FROM_ADDRESS and the SMTP settings in it, then: docker compose up -d"
echo "init-env: back up VAULT_MASTER_KEY somewhere apart from the database backups"
