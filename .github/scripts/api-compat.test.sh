#!/usr/bin/env bash
# Tests for api-compat.sh, run by CI before the check itself:
#   .github/scripts/api-compat.test.sh
# Needs oasdiff (OASDIFF, or on PATH).
set -euo pipefail

here=$(dirname "$0")
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

spec() { # spec FILE [extra path]
	cat >"$1" <<EOF
openapi: 3.1.0
info: { title: t, version: "1" }
paths:
  /api/v1/vaults:
    get:
      responses:
        "200": { description: ok }
$2
EOF
}
changelog() { # changelog FILE BREAKING-LINES
	printf '# Changelog\n\n## [Unreleased]\n\n### Added\n\n- a thing\n%s\n## [0.2.0] - 2026-12-18\n\n### Breaking API changes\n\n- old, released\n' "$2" >"$1"
}

failures=0
expect() { # expect WANT-EXIT NAME BASE-SPEC HEAD-SPEC BASE-LOG HEAD-LOG
	local want=$1 name=$2 got=0
	shift 2
	"$here/api-compat.sh" "$@" >"$dir/out" 2>&1 || got=$?
	if [ "$got" = "$want" ]; then
		echo "ok   $name"
	else
		echo "FAIL $name: exit $got, want $want"
		sed 's/^/     /' "$dir/out"
		failures=$((failures + 1))
	fi
}

extra='  /api/v1/old:
    get:
      responses:
        "200": { description: ok }'
spec "$dir/with-old.yaml" "$extra"
spec "$dir/without-old.yaml" ""
# shellcheck disable=SC2016 # a literal $ref, not a variable
printf 'openapi: 3.1.0\npaths:\n  /x:\n    get:\n      responses:\n        "200": { $ref: "#/components/responses/Nope" }\n' >"$dir/broken.yaml"
changelog "$dir/log-none.md" ""
changelog "$dir/log-entry.md" $'\n### Breaking API changes\n\n- `GET /api/v1/old` is gone; use `GET /api/v1/vaults`.\n'

expect 0 "unchanged" "$dir/with-old.yaml" "$dir/with-old.yaml" "$dir/log-none.md" "$dir/log-none.md"
expect 0 "an added path" "$dir/without-old.yaml" "$dir/with-old.yaml" "$dir/log-none.md" "$dir/log-none.md"
expect 1 "a removed path, no entry" "$dir/with-old.yaml" "$dir/without-old.yaml" "$dir/log-none.md" "$dir/log-none.md"
expect 0 "a removed path, with an entry" "$dir/with-old.yaml" "$dir/without-old.yaml" "$dir/log-none.md" "$dir/log-entry.md"
expect 1 "a removed path, an entry already there" "$dir/with-old.yaml" "$dir/without-old.yaml" "$dir/log-entry.md" "$dir/log-entry.md"
expect 0 "a base that doesn't load" "$dir/broken.yaml" "$dir/with-old.yaml" "$dir/log-none.md" "$dir/log-none.md"
expect 1 "a head that doesn't load" "$dir/with-old.yaml" "$dir/broken.yaml" "$dir/log-none.md" "$dir/log-none.md"
expect 0 "no base spec" "$dir/missing.yaml" "$dir/with-old.yaml" "$dir/log-none.md" "$dir/log-none.md"

[ "$failures" = 0 ] || { echo "$failures failed"; exit 1; }
