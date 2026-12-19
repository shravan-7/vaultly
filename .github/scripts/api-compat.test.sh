#!/usr/bin/env bash
# shellcheck disable=SC2016 # changelog lines with literal `code`, and a literal $ref
# Tests for api-compat.sh, run by CI before the check itself:
#   .github/scripts/api-compat.test.sh
# Needs oasdiff (OASDIFF, or on PATH) and jq.
set -euo pipefail

here=$(dirname "$0")
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

# spec FILE [FIELD] [OLD-PATH]: a vault endpoint, with an optional
# response field, and an optional second path.
spec() {
	cat >"$1" <<EOF
openapi: 3.1.0
info: { title: t, version: "1" }
paths:
  /api/v1/vaults:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                type: object
                properties:
                  id: { type: string }
${2:-}
${3:-}
EOF
}
field='                  extra: { type: string }'
status_enum='                  status: { type: string, enum: [active] }'
status_enum_more='                  status: { type: string, enum: [active, trashed] }'
old='  /api/v1/old:
    get:
      responses:
        "200": { description: ok }'
old_sunset='  /api/v1/old:
    get:
      deprecated: true
      x-sunset: "2020-01-01"
      responses:
        "200": { description: ok }'
old_future='  /api/v1/old:
    get:
      deprecated: true
      x-sunset: "2099-01-01"
      responses:
        "200": { description: ok }'

# changelog FILE [BREAKING-SECTION-BODY]
changelog() {
	printf '# Changelog\n\n## [Unreleased]\n\n### Added\n\n- a thing that was added\n%s\n## [0.2.0] - 2026-12-18\n\n### Breaking API changes\n\n- an old entry, already released\n' "${2:-}" >"$1"
}
section() { printf '\n### Breaking API changes\n\n%s\n' "$1"; }

failures=0
# expect WANT-EXIT NAME BASE-SPEC HEAD-SPEC BASE-LOG HEAD-LOG
expect() {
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

spec "$dir/plain.yaml"
sed 's/description: ok/description: fine/' "$dir/plain.yaml" >"$dir/plain-reworded.yaml"
{
	cat "$dir/plain.yaml"
	printf 'components:\n  schemas:\n    Unused: { type: string }\n'
} >"$dir/plain-component.yaml"
spec "$dir/field.yaml" "$field"
spec "$dir/enum.yaml" "$status_enum"
spec "$dir/enum-more.yaml" "$status_enum_more"
spec "$dir/old.yaml" "" "$old"
spec "$dir/old-sunset.yaml" "" "$old_sunset"
spec "$dir/old-future.yaml" "" "$old_future"
printf 'openapi: 3.1.0\npaths:\n  /x:\n    get:\n      responses:\n        "200": { $ref: "#/components/responses/Nope" }\n' >"$dir/broken.yaml"

changelog "$dir/none.md"
changelog "$dir/entry.md" "$(section '- `GET /api/v1/old` is gone; use `GET /api/v1/vaults`.')"
changelog "$dir/entry-reworded.md" "$(section '- `GET /api/v1/old` is gone: use `GET /api/v1/vaults`.')"
changelog "$dir/placeholder.md" "$(section '- None.')"
changelog "$dir/security.md" "$(section '- **Security:** `GET /api/v1/old` leaked tokens and is gone.')"
changelog "$dir/two.md" "$(section $'- `GET /api/v1/old` is gone; use `GET /api/v1/vaults`.\n- The `extra` field is gone from `GET /api/v1/vaults`.')"

p=$dir
expect 0 "only a description changed" "$p/plain.yaml" "$p/plain-reworded.yaml" "$p/none.md" "$p/none.md"
expect 0 "an unused schema component removed" "$p/plain-component.yaml" "$p/plain.yaml" "$p/none.md" "$p/none.md"
expect 0 "unchanged" "$p/old.yaml" "$p/old.yaml" "$p/none.md" "$p/none.md"
expect 0 "an added path" "$p/plain.yaml" "$p/old.yaml" "$p/none.md" "$p/none.md"
expect 0 "an added response field" "$p/plain.yaml" "$p/field.yaml" "$p/none.md" "$p/none.md"
expect 1 "a path removed undeprecated, no entry" "$p/old.yaml" "$p/plain.yaml" "$p/none.md" "$p/none.md"
expect 1 "a path removed undeprecated, with an entry" "$p/old.yaml" "$p/plain.yaml" "$p/none.md" "$p/entry.md"
expect 0 "a path removed undeprecated, for security" "$p/old.yaml" "$p/plain.yaml" "$p/none.md" "$p/security.md"
expect 1 "a path removed before its sunset, with an entry" "$p/old-future.yaml" "$p/plain.yaml" "$p/none.md" "$p/entry.md"
expect 1 "a path removed after its sunset, no entry" "$p/old-sunset.yaml" "$p/plain.yaml" "$p/none.md" "$p/none.md"
expect 0 "a path removed after its sunset, with an entry" "$p/old-sunset.yaml" "$p/plain.yaml" "$p/none.md" "$p/entry.md"
expect 0 "a value added to a response's list of values" "$p/enum.yaml" "$p/enum-more.yaml" "$p/none.md" "$p/none.md"
expect 1 "a value removed from a response's list of values" "$p/enum-more.yaml" "$p/enum.yaml" "$p/none.md" "$p/none.md"
expect 1 "a response field removed, no entry" "$p/field.yaml" "$p/plain.yaml" "$p/none.md" "$p/none.md"
expect 1 "a response field removed, the entry already there" "$p/field.yaml" "$p/plain.yaml" "$p/entry.md" "$p/entry.md"
expect 1 "a response field removed, a placeholder entry" "$p/field.yaml" "$p/plain.yaml" "$p/none.md" "$p/placeholder.md"
expect 0 "a response field removed, a new entry" "$p/field.yaml" "$p/plain.yaml" "$p/entry.md" "$p/two.md"
expect 0 "a response field removed, an old entry reworded counts as new" "$p/field.yaml" "$p/plain.yaml" "$p/entry.md" "$p/entry-reworded.md"
expect 0 "a base that doesn't load" "$p/broken.yaml" "$p/old.yaml" "$p/none.md" "$p/none.md"
expect 1 "a head that doesn't load" "$p/old.yaml" "$p/broken.yaml" "$p/none.md" "$p/none.md"
expect 0 "no base spec" "$p/missing.yaml" "$p/old.yaml" "$p/none.md" "$p/none.md"

[ "$failures" = 0 ] || {
	echo "$failures failed"
	exit 1
}
