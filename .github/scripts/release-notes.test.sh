#!/bin/sh
# Tests for release-notes.sh, run by CI: .github/scripts/release-notes.test.sh
set -eu

here=$(dirname "$0")
file=$(mktemp)
trap 'rm -f "$file"' EXIT
failures=0

# try WANT VERSION [ITEM]: whether VERSION may be released (yes or no) with
# ITEM under "Breaking API changes".
try() {
	{
		printf '# Changelog\n\n## [Unreleased]\n\n## [%s] - 2027-01-01\n\n### Added\n\n- a thing\n' "$2"
		[ -z "${3:-}" ] || printf '\n### Breaking API changes\n\n%s\n' "$3"
		printf '\n## [0.9.0] - 2026-12-01\n\n### Breaking API changes\n\n- an old one\n'
	} >"$file"
	got=yes
	"$here/release-notes.sh" "$2" "$file" >/dev/null 2>&1 || got=no
	if [ "$got" != "$1" ]; then
		echo "FAIL: $2 with \"${3:-}\": got $got, want $1"
		failures=$((failures + 1))
	fi
}

try yes 0.10.0 '- GET /x is gone'
try yes 1.0.0 '- GET /x is gone'
try yes 2.0.0-rc.1 '- GET /x is gone'
try no 1.1.0 '- GET /x is gone'
try no 1.0.1 '- GET /x is gone'
try no 10.2.0 '- GET /x is gone'
try yes 1.1.0 '- **Security:** GET /x is gone'
try no 1.1.0 "$(printf '%s\n' '- **Security:** one' '- another')"
try no 1.1.0 'GET /x is gone, with no bullet'
try no 1.1.0 '  - GET /x is gone, indented'
try no 1.1.0-rc.0.0 '- GET /x is gone'
try yes 1.1.0 "$(printf '%s\n' '- **Security:** GET /x is' '  gone, on two lines')"
try yes 1.1.0 '- None.'
try yes 1.1.0

if "$here/release-notes.sh" 9.9.9 "$file" >/dev/null 2>&1; then
	echo "FAIL: a version with no section"
	failures=$((failures + 1))
fi
[ "$failures" -eq 0 ] || exit 1
echo "release-notes.sh: all cases pass"
