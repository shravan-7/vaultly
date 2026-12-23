#!/usr/bin/env bash
# Runs every Go fuzz test (`func Fuzz…`) of the API and the CLI for a while
# each: `go test` alone runs only their seeds, and takes one at a time.
#
#   fuzz.sh [DURATION [AT_ONCE]]    30s each and 2 at once, unless given
#
# An input that fails is printed, and written to the package's
# testdata/fuzz: commit it with the fix, and every `go test` tries it again.
set -euo pipefail

cd "$(dirname "$0")/../.."
export DURATION=${1:-30s}
at_once=${2:-2}
FUZZ_LOGS=$(mktemp -d)
export FUZZ_LOGS
trap 'rm -rf "$FUZZ_LOGS"' EXIT

# An input that reaches new code is shrunk first, for up to a minute by
# default. What's encrypted differs each time, so some never settle, and
# shrinking them would take all of a test's time: hence -fuzzminimizetime.
fuzz() { # MODULE PACKAGE NAME
	local log="$FUZZ_LOGS/$3-$RANDOM" input
	if (cd "$1" && go test -run '^$' -fuzz "^$3\$" -fuzztime "$DURATION" -fuzzminimizetime 100x -parallel 2 "$2") >"$log" 2>&1; then
		echo "ok    $1 $2 $3: $(grep -o 'execs: [0-9]*' "$log" | tail -1)"
		return 0
	fi
	{
		echo "FAIL  $1 $2 $3"
		tail -60 "$log"
		input=$(sed -n 's/^ *Failing input written to //p' "$log" | head -1)
		[ -z "$input" ] || { echo "--- $input"; head -c 4000 "$1/$2/$input"; }
	} >&2
	return 1
}
export -f fuzz

targets=$(grep -rnoE --include='*_test.go' '^func Fuzz[A-Za-z0-9_]*' apps/api apps/cli |
	sed -E 's#^(apps/[a-z]*)/(.*)/[^/]*:[0-9]+:func (.*)$#\1 ./\2 \3#' | sort)
[ -n "$targets" ] || { echo "fuzz: found no fuzz tests" >&2; exit 1; }
echo "$(wc -l <<<"$targets") fuzz tests, $DURATION each, $at_once at once"
xargs -P "$at_once" -L1 bash -c 'fuzz "$@"' fuzz <<<"$targets"
