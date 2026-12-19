#!/usr/bin/env bash
# The API compatibility check (Slice 8.4, docs/API_STABILITY.md).
#
#   api-compat.sh BASE_SPEC HEAD_SPEC BASE_CHANGELOG HEAD_CHANGELOG
#
# Compares a pull request's openapi.yaml with its base branch's using
# oasdiff. A breaking change passes only if the pull request also adds to
# CHANGELOG.md's "### Breaking API changes" under [Unreleased]: the entry
# that tells API clients what broke and what to do. Exits 1 otherwise.
#
# OASDIFF names the oasdiff binary (default: oasdiff on PATH).
set -euo pipefail

base_spec=$1 head_spec=$2 base_log=$3 head_log=$4
oasdiff=${OASDIFF:-oasdiff}

# The lines of [Unreleased]'s "### Breaking API changes", blank lines out.
breaking_entry() {
	awk '
		/^## / { unreleased = ($0 ~ /^## \[Unreleased\]/); section = 0; next }
		/^### / { section = unreleased && ($0 ~ /^### Breaking API changes[[:space:]]*$/); next }
		section && NF { print }
	' "$1"
}

if [ ! -s "$base_spec" ]; then
	echo "The base branch has no OpenAPI document; nothing to compare."
	exit 0
fi
if cmp -s "$base_spec" "$head_spec"; then
	echo "openapi.yaml is unchanged."
	exit 0
fi

report=$(mktemp)
trap 'rm -f "$report"' EXIT
status=0
"$oasdiff" breaking "$base_spec" "$head_spec" --fail-on ERR --format text >"$report" 2>&1 || status=$?
cat "$report"

case $status in
0)
	echo "No breaking changes to the API."
	exit 0
	;;
1) ;;
*)
	# oasdiff couldn't load a document. If it's the base's, there's
	# nothing to compare with; if it's this branch's, that's an error.
	if "$oasdiff" breaking "$head_spec" "$head_spec" >/dev/null 2>&1; then
		echo "::warning::The base branch's openapi.yaml doesn't load, so this change can't be checked against it."
		exit 0
	fi
	echo "::error file=apps/api/internal/api/swagger/openapi.yaml::openapi.yaml doesn't load (see above)."
	exit 1
	;;
esac

added=$(diff <(breaking_entry "$base_log") <(breaking_entry "$head_log") | grep -c '^>' || true)
if [ "$added" -gt 0 ]; then
	echo "Breaking changes above; CHANGELOG.md's [Unreleased] \"Breaking API changes\" describes them."
	exit 0
fi
echo "::error file=CHANGELOG.md::This changes the API incompatibly (above). Add what broke, and what clients should do instead, under \"### Breaking API changes\" in [Unreleased] (docs/API_STABILITY.md), or keep the old shape."
exit 1
