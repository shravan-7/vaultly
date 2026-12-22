#!/bin/sh
# Writes the settings of the chart's two Kubernetes Secrets, with new keys
# (docs/SELF_HOSTING.md, "Kubernetes").
#
#   OWNER_DATABASE_URL=postgres://owner:password@host:5432/vaultly?sslmode=require \
#   REDIS_URL=rediss://:password@host:6379/0 \
#     ./init-secrets.sh [DIR]
#
# OWNER_DATABASE_URL is the database's owner, who runs the migrations. The API
# and the worker get a role of their own, vaultly_app, with a new password. The
# script writes DIR/app.env and DIR/owner.env (DIR defaults to ./secrets), and
# refuses to overwrite them: new keys can't decrypt the data the old ones
# encrypted. Needs openssl.
set -eu

: "${OWNER_DATABASE_URL:?set OWNER_DATABASE_URL to the postgres:// URL}"
: "${REDIS_URL:?set REDIS_URL, e.g. rediss://:password@host:6379/0}"
dir=${1:-secrets}

for f in "$dir/app.env" "$dir/owner.env"; do
	if [ -e "$f" ]; then
		echo "init-secrets: $f exists; not overwriting it (its keys encrypt your data)" >&2
		exit 1
	fi
done
command -v openssl >/dev/null 2>&1 || {
	echo "init-secrets: openssl is required" >&2
	exit 1
}

scheme=${OWNER_DATABASE_URL%%://*}
rest=${OWNER_DATABASE_URL#*://}
authority=${rest%%/*}
case "$scheme $authority" in
"postgres "*@* | "postgresql "*@*) ;;
*)
	echo "init-secrets: OWNER_DATABASE_URL must be postgres://user:password@host:port/database" >&2
	exit 1
	;;
esac
# A / or @ in the password that isn't escaped would end up in the app's URL.
case $rest in
*@*@*) odd=1 ;;
*@*/?*) odd= ;;
*) odd=1 ;;
esac
[ -z "$odd" ] || {
	echo "init-secrets: OWNER_DATABASE_URL must name a database, and have / and @ in the password written as %2F and %40" >&2
	exit 1
}
host=${authority##*@}

umask 077
mkdir -p "$dir"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$tmp/jwt.pem" 2>/dev/null
openssl pkey -in "$tmp/jwt.pem" -pubout -out "$tmp/jwt.pub" 2>/dev/null
app_db_password=$(openssl rand -hex 24)
master_key=$(openssl rand -hex 32)
backup_passphrase=$(openssl rand -hex 24)
jwt_private=$(openssl base64 -A -in "$tmp/jwt.pem")
jwt_public=$(openssl base64 -A -in "$tmp/jwt.pub")

cat >"$tmp/app.env" <<EOT
DATABASE_URL=$scheme://vaultly_app:$app_db_password@$host/${rest#*/}
REDIS_URL=$REDIS_URL
VAULT_MASTER_KEY=$master_key
JWT_PRIVATE_KEY=$jwt_private
JWT_PUBLIC_KEY=$jwt_public
EOT
cat >"$tmp/owner.env" <<EOT
DATABASE_URL=$OWNER_DATABASE_URL
APP_DB_PASSWORD=$app_db_password
BACKUP_PASSPHRASE=$backup_passphrase
EOT
mv "$tmp/app.env" "$tmp/owner.env" "$dir/"

echo "init-secrets: wrote $dir/app.env and $dir/owner.env"
echo "init-secrets: add the other secret settings (SMTP_PASSWORD, ...) to app.env, then:"
echo "  kubectl create secret generic vaultly-app --from-env-file=$dir/app.env"
echo "  kubectl create secret generic vaultly-owner --from-env-file=$dir/owner.env"
echo "init-secrets: then move both files somewhere safe, off this machine: without them a backup can't be read"
