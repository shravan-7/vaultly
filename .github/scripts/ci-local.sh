#!/usr/bin/env bash
# Runs the checks of .github/workflows/ci.yml (and the sign-off check of
# dco.yml) on this computer, before a pull request does. `make ci` runs it.
#
#   ci-local.sh              the jobs a pull request of this branch would run
#   ci-local.sh JOB...       these, as ci.yml names them
#   ci-local.sh all          all of them
#
# What a pull request would run is read from ci.yml too: its path filters and
# each job's `if`, against what the branch and the working files change. With
# no changes at all, as on main, it's everything.
#
# As CI does, it starts from a clean checkout: a copy of the working files,
# uncommitted ones too, but nothing git ignores. So no .env, no stale
# node_modules, and a dev server here isn't disturbed. Versions (Go, linters,
# service images) are read from the files CI reads them from, and a job
# ci.yml has that this script doesn't is an error, so the two can't drift
# apart unnoticed.
#
# How much runs at once depends on the computer's CPUs and free memory;
# E2E_WORKERS sets the number of browser tests.
#
# Not here: the half of the "action" job that needs a GitHub runner, and
# CodeQL. Needs Docker, Go, Node (.nvmrc), jq and openssl, and the network.
set -euo pipefail

# Bash reads a script as it runs it, so an edit meanwhile would change this
# run. It reads up to the closing brace, the file's last line, before it starts.
# shellcheck disable=SC2329 # the jobs are called by name
{

repo=$(git rev-parse --show-toplevel)
cd "$repo"
ci=.github/workflows/ci.yml
cache="${XDG_CACHE_HOME:-$HOME/.cache}/vaultly-ci/$(printf %s "$repo" | cksum | cut -d' ' -f1)"
src="$cache/src"   # the copy; keeps node_modules and build caches between runs
logs="$cache/logs"
export GOBIN="$cache/bin"
# Another checkout's results name its files, which no exclusion matches.
export GOLANGCI_LINT_CACHE="$cache/golangci"
export CI=true

# from_ci REGEX: what REGEX's group matches first in ci.yml.
from_ci() {
	local found
	found=$(sed -nE "s#.*$1.*#\\1#p" "$repo/$ci" | head -1)
	[ -n "$found" ] || { echo "ci-local: no match for '$1' in $ci" >&2; exit 1; }
	echo "$found"
}
use_go() { GOTOOLCHAIN="go$(sed -n 's/^go //p' "$src/$1/go.mod")"; export GOTOOLCHAIN; }
golangci() {
	go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(from_ci 'version: (v2[0-9.]+)')"
	# Waits for another golangci-lint, an editor's say, instead of failing.
	"$GOBIN/golangci-lint" run --timeout=5m --allow-serial-runners
}
govulncheck() { go run "golang.org/x/vuln/cmd/govulncheck@$(from_ci 'GOVULNCHECK_VERSION: (v[0-9.]+)')" ./...; }

# clamp N MIN MAX
clamp() { echo $(($1 < $2 ? $2 : $1 > $3 ? $3 : $1)); }
cpus=$(getconf _NPROCESSORS_ONLN)
# Gigabytes free now; half of all there is where /proc doesn't say.
memory=$(awk '/^MemAvailable/ {print int($2 / 1048576)}' /proc/meminfo 2>/dev/null ||
	echo $(($(sysctl -n hw.memsize) / 2147483648)))
roomy() { [ "$cpus" -ge 8 ] && [ "$memory" -ge 8 ]; }

# Vaultly's own repository, also from a fork that calls it upstream.
remote=origin
git rev-parse -q --verify upstream/main >/dev/null && remote=upstream

# The branch's own changes are what isn't on main yet.
base() { git merge-base "$remote/main" HEAD; }

# --- which jobs the changes call for, as ci.yml decides it ------------------

# changed PATTERN...: whether the branch or the working files change a file
# that matches. A rename counts as both its names.
changed() {
	local tracked untracked
	tracked=$(git diff --name-only --no-renames "$since" -- "$@") || exit 1
	untracked=$(git ls-files --others --exclude-standard -- "$@") || exit 1
	[ -n "$tracked$untracked" ]
}

# patterns FILTER: the paths of a filter of the "changes" job.
patterns() {
	awk -v name="$1:" '
		/^ *filters: \|$/ { on = 1; indent = index($0, "f"); next }
		on && NF && match($0, /[^ ]/) <= indent { exit }
		on && $1 != "-" { mine = ($1 == name); next }
		on && mine { sub(/^ *- */, ""); gsub(/\047|"/, ""); print }
	' "$ci"
}

# affected OUTPUT: whether that output of the "changes" job would be true.
affected() {
	local filters filter found pattern
	filters=$(sed -nE "/^    outputs:/,/^    steps:/s/^      $1: (.*)/\1/p" "$ci" |
		grep -oE 'steps\.filter\.outputs\.[a-z-]+' | sed 's/.*\.//') || true
	[ -n "$filters" ] || { echo "ci-local: found no output '$1' of the changes job in $ci" >&2; exit 1; }
	for filter in $filters; do
		found=$(patterns "$filter")
		[ -n "$found" ] || { echo "ci-local: found no paths of the filter '$filter' in $ci" >&2; exit 1; }
		while IFS= read -r pattern; do
			if changed ":(glob)$pattern"; then return 0; fi
		done <<<"$found"
	done
	return 1
}

# called_for JOB: whether a pull request with these changes would run it. An
# `if` this can't read runs the job.
called_for() {
	local condition term='needs\.changes\.outputs\.[a-z-]+ == .true.' output
	condition=$(awk -v job="  $1:" '$0 == job { on = 1; next } on && /^  [^ ]/ { exit }
		on && sub(/^    if: /, "") { print; exit }' "$ci")
	[[ $condition =~ ^$term( \|\| $term)*$ ]] || return 0
	while IFS= read -r output; do
		if affected "$output"; then return 0; fi
	done < <(grep -oE 'outputs\.[a-z-]+' <<<"$condition" | sed 's/.*\.//')
	return 1
}

# --- the jobs, by their ids in ci.yml ---------------------------------------

job_web() {
	cd "$src/apps/web"
	npm run type-check
	npm run lint:ci
	npm run unused
	npm run format:check
	npm test
	npm run build
}

job_api() {
	use_go apps/api
	cd "$src/apps/api"
	go test -race ./...
	go build ./...
	# Not in ci.yml: the Makefile's own targets, which it doesn't use.
	make build-api build-worker
}

job_fuzz() {
	use_go apps/api
	cd "$src"
	.github/scripts/fuzz.sh 30s "$(clamp $((cpus / 4)) 1 4)"
}

job_api-lint() {
	use_go apps/api
	cd "$src/apps/api"
	golangci
}

job_api-integration() {
	use_go apps/api
	cd "$src/apps/api"
	# CI runs the suite in one go. Its tests share a database, so here it's
	# split over a few processes, each with containers of its own.
	local n bin="$cache/bin/integration.test" i pids failed=0
	n=$(clamp $((cpus / 4)) 1 4)
	go test -tags=integration -c -o "$bin" ./tests/integration
	(cd tests/integration && "$bin" -test.list '^Test') | grep '^Test' >"$logs/tests.txt"
	go test -tags=integration ./internal/repository/postgres/... ./internal/dbsetup/... ./internal/export/... ./internal/keyprovider/... &
	pids=$!
	for i in $(seq 1 "$n"); do
		(cd tests/integration && "$bin" -test.timeout 10m -test.run "^($(awk -v n="$n" -v i="$i" 'NR % n == i - 1' "$logs/tests.txt" | paste -sd'|' -))\$" >"$logs/integration-$i.log" 2>&1) &
		pids="$pids $!"
	done
	for i in $pids; do wait "$i" || failed=1; done
	tail -n 3 "$logs"/integration-*.log
	return "$failed"
}

job_api-compat() {
	use_go apps/api
	local spec=apps/api/internal/api/swagger/openapi.yaml at tmp
	at=$(base) tmp=$(mktemp -d)
	go install "github.com/oasdiff/oasdiff@$(from_ci 'oasdiff/oasdiff@(v[0-9.]+)')"
	export OASDIFF="$GOBIN/oasdiff"
	.github/scripts/api-compat.test.sh
	.github/scripts/release-notes.test.sh
	.github/scripts/release-notes.sh "$(sed -n 's/^## \[\([0-9][^]]*\)\].*/\1/p' CHANGELOG.md | head -1)"
	git show "$at:$spec" >"$tmp/base.yaml"
	git show "$at:CHANGELOG.md" >"$tmp/base-changelog.md"
	.github/scripts/api-compat.sh "$tmp/base.yaml" "$src/$spec" "$tmp/base-changelog.md" "$src/CHANGELOG.md"
	rm -r "$tmp"
}

job_cli() {
	use_go apps/cli
	cd "$src/apps/cli"
	go test -race ./...
	golangci
	local target
	for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
		GOOS="${target%/*}" GOARCH="${target#*/}" CGO_ENABLED=0 go build -o /dev/null ./cmd/vaultly
	done
	govulncheck
}

job_action() {
	cd "$src"
	node --test actions/secrets/index.test.mjs
}

job_audit() {
	use_go apps/api
	(cd "$src/apps/api" && govulncheck)
	cd "$src/apps/web"
	npm audit --omit=dev --audit-level=moderate
}

job_restore() {
	local version
	# Its stack has one name, and is removed at the end: not someone else's.
	if [ -n "$(docker ps -aq --filter label=com.docker.compose.project=vaultly-restore)" ]; then
		echo "The restore test's stack (vaultly-restore) exists already: another run's, or one that KEEP=1 left."
		return 1
	fi
	version=$(git ls-remote --tags --refs "$remote" 'v*.*.*' | sed 's#.*/##' | grep -E '^v[0-9.]+$' | sort -V | tail -1)
	"$src/deploy/backup-test.sh" "$version"
}

job_upgrade() {
	if [ -n "$(docker ps -aq --filter name=^vaultly-upgrade)" ]; then
		echo "An upgrade test's stack (vaultly-upgrade-*) exists already: another run's, or one that KEEP=1 left."
		return 1
	fi
	"$src/deploy/upgrade-test.sh"
}

job_kubernetes() {
	use_go apps/api
	"$repo/.github/scripts/kube-tools.sh" "$GOBIN"
	export PATH="$GOBIN:$PATH"
	cd "$src"
	helm lint --strict deploy/helm/vaultly -f deploy/helm/test/values.yaml --set url=https://vault.example.com
	deploy/helm/test/refuses.sh
	deploy/helm/kind-test.sh
}

# Its own Postgres, Redis and Mailpit on free ports, and keys for this run
# only: nothing of the development stack is used.
job_e2e() {
	use_go apps/api
	local pg redis mail key
	services=""
	trap 'docker rm -f $services >/dev/null 2>&1' EXIT
	pg=$(docker run -d --rm -e POSTGRES_DB=vaultly -e POSTGRES_USER=vaultly -e POSTGRES_PASSWORD=vaultly \
		-p 127.0.0.1::5432 "$(from_ci 'image: (postgres:.*)')")
	services="$pg"
	redis=$(docker run -d --rm -p 127.0.0.1::6379 "$(from_ci 'image: (redis:.*)')")
	services="$services $redis"
	mail=$(docker run -d --rm -e MP_SMTP_DISABLE_RDNS=true -p 127.0.0.1::1025 -p 127.0.0.1::8025 \
		"$(from_ci 'image: (axllent/mailpit:.*)')")
	services="$services $mail"
	port() { docker port "$1" "$2/tcp" | head -1 | sed 's/.*://'; }

	local tries=0
	# Over TCP: while it sets itself up, Postgres listens on its socket only.
	until docker exec "$pg" pg_isready -q -h 127.0.0.1 -U vaultly -d vaultly &&
		docker exec "$redis" redis-cli ping >/dev/null && docker exec "$mail" /mailpit readyz >/dev/null; do
		tries=$((tries + 1))
		[ "$tries" -lt 60 ] || { echo "the services didn't start"; return 1; }
		sleep 1
	done

	DATABASE_URL="postgres://vaultly:vaultly@localhost:$(port "$pg" 5432)/vaultly?sslmode=disable"
	REDIS_URL="redis://localhost:$(port "$redis" 6379)"
	MAILPIT_SMTP="localhost:$(port "$mail" 1025)"
	MAILPIT_API="http://localhost:$(port "$mail" 8025)/api/v1"
	key=$(openssl genrsa 2048 2>/dev/null)
	JWT_PRIVATE_KEY=$(openssl base64 -A <<<"$key")
	JWT_PUBLIC_KEY=$(openssl rsa -pubout <<<"$key" 2>/dev/null | openssl base64 -A)
	VAULT_MASTER_KEY=$(openssl rand -hex 32)
	E2E_WORKERS=${E2E_WORKERS:-$(clamp $((cpus / 2 < memory ? cpus / 2 : memory)) "$(from_ci 'E2E_WORKERS: "([0-9]+)"')" 10)}
	export DATABASE_URL REDIS_URL MAILPIT_SMTP MAILPIT_API JWT_PRIVATE_KEY JWT_PUBLIC_KEY VAULT_MASTER_KEY E2E_WORKERS
	cd "$src/apps/web"
	# Chromium only, unless asked: CI runs the others too.
	npx playwright install "${E2E_BROWSER:-chromium}"
	if ! npm run test:e2e -- --reporter=list; then
		# The next run starts over; what fails now and then is worth keeping.
		local kept
		kept="$logs/e2e-failed-$(date +%Y%m%d-%H%M%S)"
		mkdir "$kept"
		cp -R test-results "$logs/e2e.log" "$kept"
		cp ../api/bin/*.log "$kept"
		echo "Traces and server logs: $kept"
		return 1
	fi
}

job_dco() { .github/scripts/check-dco.sh "$(base)"; }

# --- running them -----------------------------------------------------------

in_ci=$(sed -nE 's/^ *needs: \[changes, (.*)\]$/\1/p' "$ci" | tr -d ,)
[ -n "$in_ci" ] || { echo "ci-local: found no jobs in $ci" >&2; exit 1; }
everything="$in_ci dco"
asked="$*"
[ "$asked" != all ] || asked=$everything
for job in $in_ci $asked; do
	declare -F "job_$job" >/dev/null || { echo "ci-local: no job '$job' here; add job_$job to $0 if ci.yml has it" >&2; exit 1; }
done
wanted=" ${asked:-$everything} "
skipped=""

# choose leaves out of `wanted` what the changes don't call for. This script
# is to `make ci` what the workflow is to CI: a change to it runs everything.
choose() {
	local job
	since=$(base) || { echo "ci-local: no $remote/main to compare with; running everything" >&2; return 0; }
	changed . || return 0
	! changed .github/scripts/ci-local.sh || return 0
	wanted=" "
	for job in $everything; do
		if called_for "$job"; then wanted="$wanted$job "; else skipped="$skipped $job"; fi
	done
}

# prepare makes the clean copy and installs the web app's packages if the
# lockfile changed.
prepare() {
	mkdir -p "$src" "$logs" "$GOBIN"
	find "$src" \( -name node_modules -o -name .next -o -name .next-e2e \) -prune -o ! -type d -exec rm -f {} +
	# Next's types for each page outlive the page: another branch's fail this one.
	rm -rf "$src"/apps/web/.next*/types "$src"/apps/web/.next*/dev/types
	git ls-files -z --cached --others --exclude-standard |
		while IFS= read -r -d '' f; do
			case $f in */) ;; *) if [ -e "$f" ] || [ -L "$f" ]; then printf '%s\0' "$f"; fi ;; esac
		done | tar -c --null -T - -f - | tar -x -C "$src" -f -
	case $wanted in *" web "* | *" e2e "*)
		cd "$src/apps/web"
		if ! cmp -s package-lock.json node_modules/.ci-lock; then
			npm ci --no-audit --no-fund >"$logs/npm-ci.log" 2>&1 || { cat "$logs/npm-ci.log"; exit 1; }
			cp package-lock.json node_modules/.ci-lock
		fi
		cd "$repo"
		;;
	esac
}

# run JOB...: those that are wanted, one after another.
run() {
	local job start status
	for job in "$@"; do
		case $wanted in *" $job "*) ;; *) continue ;; esac
		start=$(date +%s) status=0
		# A process of its own, where set -e holds: it doesn't inside `||`. The
		# copy's script, which nobody edits.
		CI_LOCAL_JOB=$job "$BASH" "$src/.github/scripts/ci-local.sh" >"$logs/$job.log" 2>&1 || status=$?
		if [ "$status" -eq 0 ]; then
			printf '  ok    %-16s %4ss\n' "$job" $(($(date +%s) - start))
		else
			printf '  FAIL  %-16s %4ss  %s\n' "$job" $(($(date +%s) - start)) "$logs/$job.log"
			echo "$job" >>"$logs/failed"
		fi
	done
}

if [ -n "${CI_LOCAL_JOB:-}" ]; then
	"job_$CI_LOCAL_JOB"
	exit
fi

# One run at a time: they share the copy, the logs and the list of failures.
if other=$(cat "$cache/running" 2>/dev/null) && kill -0 "$other" 2>/dev/null; then
	echo "ci-local: another run is still going here (process $other, from $cache/running)" >&2
	exit 1
fi
mkdir -p "$cache"
echo $$ >"$cache/running"
trap 'rm -f "$cache/running"' EXIT

node=$(node -p 'process.versions.node.split(".")[0]')
[ "$node" = "$(cat .nvmrc)" ] || echo "ci-local: this is Node $node; CI uses $(cat .nvmrc)" >&2
git fetch -q "$remote" main 2>/dev/null || echo "ci-local: couldn't fetch main; comparing with the one here" >&2
[ -n "$asked" ] || choose
prepare
rm -f "$logs/failed"
trap 'trap - INT TERM; kill 0' INT TERM
echo "Running CI's checks here:$wanted(logs in $logs)"
# Side by side what this computer can take. But the browser tests never
# overlap the jobs that start and stop containers: Chromium drops what it's
# loading (ERR_NETWORK_CHANGED) when a container that stops takes its network
# interface with it.
run api-lint cli dco api-compat &
run web &
run api fuzz audit action &
if roomy; then
	(
		run api-integration &
		run restore upgrade kubernetes &
		wait
		run e2e
	) &
	wait
else
	run api-integration restore upgrade kubernetes &
	wait
	run e2e
fi

if [ -s "$logs/failed" ]; then
	while read -r job; do
		echo
		echo "=== $job (the end of $logs/$job.log)"
		tail -40 "$logs/$job.log"
	done <"$logs/failed"
	echo
	echo "Failed: $(tr '\n' ' ' <"$logs/failed")- run one again with: make ci JOBS=<name>"
	exit 1
fi
echo "All passed."
[ -z "$skipped" ] || echo "Skipped, as CI would for these changes:$skipped (make ci JOBS=all runs them)"
exit
}
