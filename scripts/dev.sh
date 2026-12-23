#!/usr/bin/env bash
# Runs the API, the worker and the web app together: `make dev`. Each line says
# whose it is. Ctrl-C stops them all, and so does any one of them stopping.
#
#   dev.sh [api] [worker] [web]    only these
set -euo pipefail
cd "$(dirname "$0")/.."

[ -f apps/api/.env ] && [ -f apps/web/.env.local ] || {
	echo "dev: no settings yet. Run: make setup" >&2
	exit 1
}

# The services write to a pipe here, but it ends in this terminal.
if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then export FORCE_COLOR=1; fi

# service NAME COLOR DIR COMMAND...
service() {
	local name=$1 color=$2 dir=$3 mark
	shift 3
	set +m # no "Done" notices
	# Stays until both sides of the pipe have ended; those start out with
	# the usual answer to a signal again.
	trap : INT TERM
	mark=$(printf '%-6s |' "$name")
	[ -z "${FORCE_COLOR:-}" ] || mark=$(printf '\033[%sm%s\033[0m' "$color" "$mark")
	(
		cd "$dir"
		"$@" 2>&1 </dev/null || echo "$name stopped (exit code $?)"
	) | (
		# Stays until the service has said its last.
		trap '' INT TERM
		while IFS= read -r line || [ -n "$line" ]; do printf '%s %s\n' "$mark" "$line"; done
	)
}

groups=""
stop() {
	trap '' INT TERM
	for group in $groups; do kill -TERM -- "-$group" 2>/dev/null || true; done
	wait
}
trap 'stop; exit 0' INT TERM

[ $# -gt 0 ] || set -- api worker web
# Job control puts each service in a process group of its own, to signal with
# all that it starts.
set -m
for name in "$@"; do
	case $name in
	api) service api 34 apps/api go run ./cmd/api & ;;
	worker) service worker 35 apps/api go run ./cmd/worker & ;;
	web) service web 32 apps/web npm run dev & ;;
	*)
		echo "dev: no service '$name' (api, worker, web)" >&2
		stop
		exit 2
		;;
	esac
	groups="$groups $!"
done
set +m

while :; do
	for group in $groups; do
		kill -0 "$group" 2>/dev/null || {
			echo "dev: one of them stopped; stopping the others" >&2
			stop
			exit 1
		}
	done
	sleep 1
done
