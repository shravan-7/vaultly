#!/usr/bin/env bash
# Prepares this checkout for development: `make setup`. It checks the tools,
# writes the settings files with keys of their own, installs the web app's
# packages, and starts and migrates the database. Files that exist are left
# alone, so it's safe to run again.
#
#   setup.sh [files]    only the settings files, with `files`
set -euo pipefail
cd "$(dirname "$0")/.."

say() { printf '\033[36m==>\033[0m %s\n' "$*"; }

missing=""
for tool in go node npm openssl docker; do
	command -v "$tool" >/dev/null 2>&1 || missing="$missing $tool"
done
if [ -n "$missing" ]; then
	echo "setup: not installed:$missing" >&2
	exit 1
fi
node=$(node -p 'process.versions.node.split(".")[0]')
[ "$node" = "$(cat .nvmrc)" ] || echo "setup: this is Node $node; the project uses $(cat .nvmrc)" >&2

# from_env NAME DEFAULT: a setting of the root .env, which Compose reads.
from_env() {
	local value=""
	[ ! -f .env ] || value=$(sed -n "s/^$1=//p" .env | tail -1)
	printf '%s' "${value:-$2}"
}

env=apps/api/.env
if [ -f "$env" ]; then
	say "$env exists: left as it is"
else
	key=$(openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 2>/dev/null)
	JWT_PRIVATE_KEY=$(printf '%s\n' "$key" | openssl base64 -A)
	JWT_PUBLIC_KEY=$(printf '%s\n' "$key" | openssl pkey -pubout | openssl base64 -A)
	VAULT_MASTER_KEY=$(openssl rand -hex 32)
	DATABASE_URL="postgres://$(from_env POSTGRES_USER vaultly_user):$(from_env POSTGRES_PASSWORD vaultly_dev_password)@localhost:$(from_env POSTGRES_PORT 5432)/$(from_env POSTGRES_DB vaultly)?sslmode=disable"
	REDIS_URL="redis://:$(from_env REDIS_PASSWORD vaultly_redis_dev_password)@localhost:$(from_env REDIS_PORT 6379)/0"
	SMTP_ADDR="localhost:$(from_env MAILPIT_SMTP_PORT 1025)"
	export JWT_PRIVATE_KEY JWT_PUBLIC_KEY VAULT_MASTER_KEY DATABASE_URL REDIS_URL SMTP_ADDR
	# Through the environment, so no character in a value is interpreted. Only
	# this user may read the file, and it's only there once it's whole.
	(
		umask 077
		awk -F= '
			BEGIN { n = split("JWT_PRIVATE_KEY JWT_PUBLIC_KEY VAULT_MASTER_KEY DATABASE_URL REDIS_URL SMTP_ADDR", names, " ")
				for (i = 1; i <= n; i++) ours[names[i]] = 1 }
			/^[A-Z]/ && ($1 in ours) { print $1 "=" ENVIRON[$1]; next }
			{ print }
		' apps/api/.env.example >"$env.new"
		mv "$env.new" "$env"
	)
	say "wrote $env, with new keys"
fi

web=apps/web/.env.local
if [ -f "$web" ]; then
	say "$web exists: left as it is"
else
	cp apps/web/.env.local.example "$web"
	say "wrote $web"
fi
[ "${1:-}" != files ] || exit 0

if [ ! -d apps/web/node_modules ]; then
	say "installing the web app's packages"
	(cd apps/web && npm ci --no-audit --no-fund)
fi

say "starting Postgres, Redis and Mailpit, and migrating the database"
make dev-infra migrate-up

say "ready: 'make dev' runs everything, and 'make seed' adds a demo workspace"
