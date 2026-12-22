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
name=upgrade
http_port=${UPGRADE_HTTP_PORT:-18080}
https_port=${UPGRADE_HTTPS_PORT:-18443}
mailpit_port=${UPGRADE_MAILPIT_PORT:-18025}
# shellcheck source-path=SCRIPTDIR source=smoke/stack.sh
. "$here/smoke/stack.sh"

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

# build TAG SOURCE_DIR: the three images, tagged $prefix-*:TAG.
build() {
	docker build -q -f "$2/docker/server.Dockerfile" --target api -t "$prefix-api:$1" "$2/apps/api" >/dev/null
	docker build -q -f "$2/docker/server.Dockerfile" --target worker -t "$prefix-worker:$1" "$2/apps/api" >/dev/null
	docker build -q -f "$2/docker/web.Dockerfile" -t "$prefix-web:$1" "$2/apps/web" >/dev/null
}

step "building $from ($(git -C "$repo" rev-parse --short "$from_sha")) and this checkout"
git -C "$repo" worktree add --detach "$work/from" "$from_sha" >/dev/null 2>&1
build from "$work/from"
build to "$repo"

write_env "$prefix" from

step "starting $from"
dc up -d --wait --wait-timeout 300 --no-build --quiet-pull >/dev/null || fail "$from didn't become healthy"

write_data
before=$(schema_version)
step "wrote an account, a workspace and a secret with 2 versions on $from (schema $before)"

step "upgrading to this checkout"
set_images "$prefix" to
dc up -d --wait --wait-timeout 300 --no-build >/dev/null || fail "the upgrade didn't become healthy"
after=$(schema_version)
[ "$(dc exec -T postgres psql -U vaultly -d vaultly -tAc 'SELECT dirty FROM schema_migrations')" = f ] || fail "schema is dirty"
step "upgraded: schema $before -> $after"

read_data
step "after the upgrade: the secret and its history read back, and sign-in still asks for the second factor"

step "PASS"
