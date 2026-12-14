#!/bin/sh
# Prints CHANGELOG.md's section for VERSION (without its heading), for the
# GitHub release. Fails if there's none or it's empty: a release needs notes.
#
#   .github/scripts/release-notes.sh 1.2.3 [CHANGELOG.md]
set -eu

version=${1:?usage: release-notes.sh VERSION [CHANGELOG]}
file=${2:-CHANGELOG.md}

notes=$(awk -v v="$version" '
	/^## \[/ {
		if (found) exit
		if (index($0, "## [" v "]") == 1) { found = 1; next }
	}
	found { print }
' "$file")

if [ -z "$(printf '%s' "$notes" | tr -d '[:space:]')" ]; then
	echo "release-notes: $file has no section for $version (add \"## [$version] - YYYY-MM-DD\")" >&2
	exit 1
fi
printf '%s\n' "$notes"
