#!/bin/sh
# Prints CHANGELOG.md's section for VERSION (without its heading), for the
# GitHub release. Fails if there's none or it's empty: a release needs notes.
# From 1.0 on it also fails if the section has breaking API changes and the
# version isn't a new major one (docs/API_STABILITY.md), unless every one is
# a security fix ("- **Security:** ...").
#
#   .github/scripts/release-notes.sh 1.2.3 [CHANGELOG.md]
set -eu

version=${1:?usage: release-notes.sh VERSION [CHANGELOG]}
file=${2:-CHANGELOG.md}

# The section ends at the next version heading, or at the link references
# Keep a Changelog puts at the end ("[1.0.0]: https://..."). Trailing blank
# lines are dropped.
notes=$(awk -v v="$version" '
	/^## \[/ {
		if (found) exit
		if (index($0, "## [" v "]") == 1) { found = 1; next }
	}
	found && /^\[[^]]+\]: / { exit }
	found { print }
' "$file" | sed -e :a -e '/^[[:space:]]*$/{$d;N;ba' -e '}')

if [ -z "$(printf '%s' "$notes" | tr -d '[:space:]')" ]; then
	echo "release-notes: $file has no section for $version (add \"## [$version] - YYYY-MM-DD\")" >&2
	exit 1
fi

# Breaking API changes: every line but a wrapped one's rest, bullet or not
# ("- None." isn't one).
breaking=$(printf '%s\n' "$notes" | awk '
	/^### / { on = (tolower($0) ~ /^###[[:space:]]+breaking api changes[[:space:]]*$/); next }
	!on || /^[[:space:]]*$/ { blank = 1; next }
	!blank && !/^[[:space:]]*[-*] / { next }
	{ blank = 0 }
	/^[[:space:]]*([-*] )?[Nn]one\.?[[:space:]]*$/ || /^[-*] \*\*Security:\*\*/ { next }
	{ print }
')
if [ -n "$breaking" ] && ! printf '%s\n' "$version" | grep -qE '^(0\.|[0-9]+\.0\.0(-|$))'; then
	echo "release-notes: $version breaks the API, which only a new major version may do (docs/API_STABILITY.md):" >&2
	printf '%s\n' "$breaking" >&2
	exit 1
fi
printf '%s\n' "$notes"
