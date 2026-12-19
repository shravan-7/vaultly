#!/usr/bin/env bash
# The API compatibility check (Slice 8.4, docs/API_STABILITY.md).
#
#   api-compat.sh BASE_SPEC HEAD_SPEC BASE_CHANGELOG HEAD_CHANGELOG
#
# Compares a pull request's openapi.yaml with its base branch's using
# oasdiff, and exits 1 when:
#
# - the change breaks clients (any oasdiff warning or error, anything
#   removed at any level, or a deleted path or operation, which oasdiff
#   doesn't report once its x-sunset has passed) and the pull request
#   doesn't add an entry under CHANGELOG.md's [Unreleased]
#   "### Breaking API changes": what broke and what to do instead;
# - something is removed without being deprecated first, or before its
#   x-sunset date. An entry doesn't excuse that; only an entry marked
#   "- **Security:**" does (the policy's one exception);
# - this branch's openapi.yaml doesn't load.
#
# OASDIFF names the oasdiff binary (default: oasdiff on PATH). Needs jq.
set -euo pipefail

base_spec=$1 head_spec=$2 base_log=$3 head_log=$4
oasdiff=${OASDIFF:-oasdiff}
spec_path=apps/api/internal/api/swagger/openapi.yaml

# The entries of [Unreleased]'s "### Breaking API changes": list items
# with something to say, one per line.
breaking_entries() {
	awk '
		/^## / { unreleased = ($0 ~ /^## \[Unreleased\]/); section = 0; next }
		/^### / { section = unreleased && ($0 ~ /^### Breaking API changes[[:space:]]*$/); next }
		section && /^[-*] / && length($0) >= 12 { print }
	' "$1" | sort -u
}

loads() { "$oasdiff" diff "$1" "$1" --format json >/dev/null 2>&1; }

if [ ! -s "$base_spec" ]; then
	echo "The base branch has no OpenAPI document; nothing to compare."
	exit 0
fi
if cmp -s "$base_spec" "$head_spec"; then
	echo "openapi.yaml is unchanged."
	exit 0
fi
if ! loads "$head_spec"; then
	"$oasdiff" diff "$head_spec" "$head_spec" >/dev/null || true
	echo "::error file=$spec_path::openapi.yaml doesn't load (above)."
	exit 1
fi
if ! loads "$base_spec"; then
	echo "::warning::The base branch's openapi.yaml doesn't load, so this change can't be checked against it."
	exit 0
fi

changes=$("$oasdiff" changelog "$base_spec" "$head_spec" --format json)
deleted=$("$oasdiff" diff "$base_spec" "$head_spec" --format json |
	jq -r '[(.paths.deleted // [])[], ((.endpoints.deleted // [])[] | "\(.method) \(.path)")] | .[]')
"$oasdiff" changelog "$base_spec" "$head_spec" --format text || true
if [ -n "$deleted" ]; then
	echo "Deleted:"
	# shellcheck disable=SC2001 # indents each line
	sed 's/^/  /' <<<"$deleted"
fi

# What the policy calls compatible, oasdiff doesn't always: a new value in
# a response's list of values (clients must handle ones they don't know).
# And removing a schema component or a tag changes no request or response
# by itself (a change that does is reported on the operation).
compatible='^(response-property-enum-value-added|api-schema-removed|api-tag-removed)$'
needs_entry=$(jq -r --arg ok "$compatible" '[(. // [])[] | select(.id | test($ok) | not) | select(.level >= 2 or (.id | test("removed")))] | length' <<<"$changes")
early=$(jq -r '[(. // [])[] | select(.id | test("removed-(without-deprecation|before-sunset)"))] | length' <<<"$changes")
if [ "${needs_entry:-0}" = 0 ] && [ -z "$deleted" ]; then
	echo "No breaking changes to the API."
	exit 0
fi

added=$(comm -13 <(breaking_entries "$base_log") <(breaking_entries "$head_log"))
if [ -z "$added" ]; then
	echo "::error file=CHANGELOG.md::This changes the API incompatibly (above). Add what broke, and what clients should do instead, as a new item under \"### Breaking API changes\" in [Unreleased] (docs/API_STABILITY.md), or keep the old shape."
	exit 1
fi
if [ "${early:-0}" != 0 ] && ! grep -q '^[-*] \*\*Security:\*\*' <<<"$added"; then
	echo "::error file=$spec_path::This removes something that wasn't deprecated, or before its x-sunset date. Deprecate it first and remove it in a later release (docs/API_STABILITY.md); for a security fix, mark the changelog item \"- **Security:**\"."
	exit 1
fi
echo "Breaking changes above; CHANGELOG.md's [Unreleased] \"Breaking API changes\" describes them:"
printf '%s\n' "$added"
