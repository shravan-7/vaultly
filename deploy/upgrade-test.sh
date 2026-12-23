#!/bin/sh
# Upgrade test (Slices 6.7 and 12.4): start an older version, write data,
# upgrade to this checkout's images, and read the data back.
#
#   deploy/upgrade-test.sh            from every release so far
#   deploy/upgrade-test.sh FROM...    from these
#
# FROM is a release (v0.1.0), whose published images are pulled, or a git ref
# from Slice 6.3 on, whose images are built. This checkout's images are the
# upgrade. Each stack (this checkout's deploy/docker-compose.yml) has a name
# and ports of its own, from https://localhost:18443 up, with Mailpit, and is
# removed on exit (KEEP=1 leaves it). UPGRADE_AT_ONCE stacks run side by side,
# 3 unless set. Needs Docker with Compose v2, git, curl and openssl.
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
repo=$(CDPATH='' cd -- "$here/.." && pwd)
released=ghcr.io/shravan-7/vaultly
prefix=vaultly-upgrade
# Three stacks' progress at once is unreadable.
export COMPOSE_PROGRESS=quiet

# build TAG SOURCE_DIR: the three images, tagged $prefix-*:TAG.
build() {
	docker build -q -f "$2/docker/server.Dockerfile" --target api -t "$prefix-api:$1" "$2/apps/api" >/dev/null
	docker build -q -f "$2/docker/server.Dockerfile" --target worker -t "$prefix-worker:$1" "$2/apps/api" >/dev/null
	docker build -q -f "$2/docker/web.Dockerfile" -t "$prefix-web:$1" "$2/apps/web" >/dev/null
}

is_release() { printf '%s\n' "$1" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+$'; }

case "${1:-}" in
--one*) ;;
*)
	mode=--one
	if [ $# -eq 0 ]; then
		mode=--one-if-published
		tags=$(git ls-remote --tags --refs https://github.com/shravan-7/vaultly 'v*')
		# shellcheck disable=SC2046 # a word each
		set -- $(printf '%s\n' "$tags" | sed 's#.*/##' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V)
		[ $# -gt 0 ] || { echo "upgrade: found no releases" >&2; exit 1; }
	fi
	echo "upgrade: building this checkout; then upgrading to it from $*"
	build to "$repo"
	n=0
	for from; do
		echo "$from $n"
		n=$((n + 1))
	done | xargs -P "${UPGRADE_AT_ONCE:-3}" -L1 "$here/upgrade-test.sh" "$mode" || {
		echo "upgrade: FAIL" >&2
		exit 1
	}
	echo "upgrade: PASS from $* (but for any SKIPPED above)"
	exit
	;;
esac

# --one FROM N: one upgrade, on the Nth ports. With --one-if-published, a
# release without images is skipped: its tag stays when its release fails, or
# while the images are being built. Any other trouble pulling is a failure.
if [ "$1" = --one-if-published ]; then
	for image in api worker web; do
		if ! error=$(docker pull -q "$released-$image:${2#v}" 2>&1 >/dev/null); then
			case $error in
			*"manifest unknown"*)
				echo "upgrade $2: SKIPPED: it has no published $image image"
				exit 0
				;;
			esac
			echo "upgrade $2: FAIL: $error" >&2
			exit 1
		fi
	done
fi
from=$2
work=$(mktemp -d)
project=vaultly-upgrade-$3
name="upgrade $from"
http_port=$((${UPGRADE_HTTP_PORT:-18080} + $3))
https_port=$((${UPGRADE_HTTPS_PORT:-18443} + $3))
mailpit_port=$((${UPGRADE_MAILPIT_PORT:-18025} + $3))
# shellcheck source-path=SCRIPTDIR source=smoke/stack.sh
. "$here/smoke/stack.sh"

cleanup() {
	status=$?
	if [ "$status" -ne 0 ]; then
		echo "$name: FAILED; recent logs:" >&2
		dc logs --tail 40 >&2 || true
	fi
	if [ "${KEEP:-}" = 1 ]; then
		echo "$name: KEEP=1, leaving $project running (env in $env_file)"
	else
		dc down -v --remove-orphans >/dev/null 2>&1 || true
		git -C "$repo" worktree remove --force "$work/from" >/dev/null 2>&1 || true
		rm -rf "$work"
	fi
	exit "$status"
}
trap cleanup EXIT INT TERM

if is_release "$from"; then
	write_env "$released" "${from#v}"
else
	step "building it"
	git -C "$repo" worktree add --detach "$work/from" "$from^{commit}" >/dev/null 2>&1 || fail "no such git ref"
	build "from-$3" "$work/from"
	write_env "$prefix" "from-$3"
fi

step "starting it"
dc up -d --wait --wait-timeout 300 --no-build --quiet-pull >/dev/null || fail "it didn't become healthy"
write_data
before=$(schema_version)
step "wrote an account, a workspace and a secret with 2 versions (schema $before)"

set_images "$prefix" to
dc up -d --wait --wait-timeout 300 --no-build >/dev/null || fail "the upgrade didn't become healthy"
after=$(schema_version)
[ "$(dc exec -T postgres psql -U vaultly -d vaultly -tAc 'SELECT dirty FROM schema_migrations')" = f ] || fail "schema is dirty"
step "upgraded: schema $before -> $after"

read_data
api PATCH "/vaults/$vault/secrets/$secret" '{"fields":{"key":"sk_after"}}' "$access" "$ws" >/dev/null
[ "$(status)" = 200 ] || fail "edit after the upgrade: $(status) $(cat "$work/body")"
step "PASS: the secret and its history read back, it can be edited, and sign-in still asks for the second factor"
