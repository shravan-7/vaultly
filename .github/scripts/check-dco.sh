#!/bin/sh
# DCO check (ADR-056, CONTRIBUTING.md): every commit in BASE..HEAD, merges
# aside, carries a "Signed-off-by:" trailer for its author.
#
#   .github/scripts/check-dco.sh BASE [HEAD]
#
# History from before Vaultly went open source isn't signed off; the check
# only ever sees a pull request's own commits.
set -eu

base=${1:?usage: check-dco.sh BASE [HEAD]}
head=${2:-HEAD}
bad=0
count=0

for sha in $(git rev-list --no-merges "$base..$head"); do
	count=$((count + 1))
	author=$(git log -1 --format='%an <%ae>' "$sha")
	if git log -1 --format='%(trailers:key=Signed-off-by,valueonly)' "$sha" | grep -qxF "$author"; then
		continue
	fi
	bad=$((bad + 1))
	echo "DCO: $(git log -1 --format='%h %s' "$sha")"
	echo "     needs: Signed-off-by: $author"
done

if [ "$bad" -gt 0 ]; then
	echo
	echo "DCO: $bad of $count commits aren't signed off by their author."
	echo "Sign them off with: git rebase --signoff $base && git push --force-with-lease"
	echo "(see CONTRIBUTING.md, \"Developer Certificate of Origin\")"
	exit 1
fi
echo "DCO: all $count commits are signed off."
