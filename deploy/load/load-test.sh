#!/bin/sh
# The performance baseline (Slice 11.4, docs/PERFORMANCE.md): starts a stack
# from this checkout, fills one workspace, loads it with k6, and prints the
# latencies and what Postgres spent its time on.
#
#   deploy/load/load-test.sh
#
# SECRETS (20000, in 20 vaults) and PEOPLE (50) set the size, and RUNS (3) how
# often it's loaded: compare them before believing one. Takes about six minutes,
# over one for each run. Run it on a machine that does nothing else.
# The stack is removed on exit (KEEP=1 leaves it up); its images stay. With
# ANYWAY=1, wrong answers don't end it. Needs Docker with Compose, curl and
# openssl.
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
work=$(mktemp -d)
chmod 755 "$work"
name=load
project=vaultly-load
prefix=vaultly-load
http_port=${HTTP_PORT:-58080}
https_port=${HTTPS_PORT:-58443}
mailpit_port=${MAILPIT_PORT:-58025}
secrets=${SECRETS:-20000}
people=${PEOPLE:-50}
runs=${RUNS:-3}
vaults=20
k6=grafana/k6:2.4.0@sha256:3d8e5c7f1d53ec59408c2ffbd9943602a0985ffcbd4a2430ec00f3ffca89796e
# shellcheck source-path=SCRIPTDIR source=../smoke/stack.sh
. "$here/smoke/stack.sh"
dc() {
	docker compose -p "$project" --env-file "$env_file" -f "$here/docker-compose.yml" \
		-f "$here/smoke/compose.smoke.yml" -f "$here/load/compose.load.yml" "$@"
}
sql() { dc exec -T postgres psql -U vaultly -d vaultly -v ON_ERROR_STOP=1 -qtA "$@"; }

if [ -n "$(docker ps -aq --filter "label=com.docker.compose.project=$project")" ]; then
	fail "the stack $project exists already, from KEEP=1 or another run: docker compose -p $project down -v"
fi

cleanup() {
	status=$?
	if [ "${KEEP:-}" = 1 ]; then
		echo "load: KEEP=1, leaving the stack ($url, settings in $env_file)"
	else
		[ "$status" -eq 0 ] || dc logs --tail 30 api >&2 || true
		dc down -v --remove-orphans >/dev/null 2>&1 || true
		rm -rf "$work"
	fi
	exit "$status"
}
trap cleanup EXIT INT TERM

step "building and starting the stack"
write_env "$prefix" test
# One client asks for everyone here.
cat >>"$env_file" <<EOT
RATE_LIMIT_AUTH_RPM=10000000
RATE_LIMIT_USER_RPM=10000000
EOT
repo=$(dirname "$here")
docker build -q -f "$repo/docker/server.Dockerfile" --target api -t "$prefix-api:test" "$repo/apps/api" >/dev/null
docker build -q -f "$repo/docker/server.Dockerfile" --target worker -t "$prefix-worker:test" "$repo/apps/api" >/dev/null
docker build -q -f "$repo/docker/web.Dockerfile" -t "$prefix-web:test" "$repo/apps/web" >/dev/null
dc up -d --wait --quiet-pull >"$work/up.log" 2>&1 || fail "the stack didn't start: $(tail -20 "$work/up.log")"

step "writing $secrets secrets in $vaults vaults, and $people people"
write_data
i=0
while [ "$i" -lt "$vaults" ]; do
	i=$((i + 1))
	api POST /vaults "{\"name\":\"Team $i\"}" "$access" "$ws" >/dev/null
	id=$(field id)
	[ -n "$id" ] || fail "vault: $(cat "$work/body")"
	echo "$id" >>"$work/vaults"
	# An import, as someone moving in would do it.
	awk -v n=$((secrets / vaults)) -v v="$i" 'BEGIN {
		split("Stripe,AWS,GitHub,Postgres,Redis,Datadog,Sentry,Twilio,Cloudflare,Slack", s, ",")
		split("production,staging,development", e, ",")
		printf "{\"format\":\"csv\",\"mapping\":{\"type\":\"api_key\",\"label\":\"label\",\"fields\":{\"key\":\"key\"},\"description\":\"about\",\"tags\":\"tags\"},\"content\":\"label,key,about,tags\\n"
		for (i = 1; i <= n; i++) {
			w = s[i % 10 + 1]; x = e[i % 3 + 1]
			printf "%s %s %d-%05d,sk_%d_%d,Used by service %d of team %d,%s;%s\\n", w, x, v, i, v, i, i % 97, v, tolower(w), x
		}
		print "\"}"
	}' >"$work/import.json"
	c -o "$work/body" -w '%{http_code}' -H 'Content-Type: application/json' -H "Authorization: Bearer $access" \
		-H "X-Workspace-Id: $ws" -d "@$work/import.json" "$url/api/v1/vaults/$id/imports" >"$work/status"
	[ "$(status)" = 201 ] || fail "import: $(status) $(head -c 400 "$work/body")"
done
# Members with the owner's password and half the vaults each: inviting them all
# by email would test nothing more.
sql >"$work/people" <<EOT
BEGIN;
CREATE TEMP TABLE p AS SELECT n, gen_random_uuid() AS id FROM generate_series(1, $people) n;
INSERT INTO users (id, email, full_name, password_hash, email_verified_at)
	SELECT p.id, 'person' || n || '@example.com', 'Person ' || n, o.password_hash, now()
	FROM p, users o WHERE o.email = '$email';
INSERT INTO workspace_memberships (workspace_id, user_id, role) SELECT '$ws', id, 'member' FROM p;
INSERT INTO vault_memberships (workspace_id, vault_id, user_id, granted_by)
	SELECT '$ws', v.id, p.id, o.id
	FROM p, users o, (SELECT id, row_number() OVER (ORDER BY id) AS r FROM vaults WHERE name LIKE 'Team %') v
	WHERE o.email = '$email' AND (v.r + p.n) % 2 = 0;
SELECT json_build_object('url', '$url', 'workspace', '$ws', 'password', '$password',
	'searches', json_build_array('Stripe', 'production', 'service 42', 'datadog', 'team 1', 'st'),
	'people', (SELECT json_agg(json_build_object('email', u.email, 'vaults', g.vaults)) FROM p JOIN users u USING (id),
		LATERAL (SELECT json_agg(vault_id) AS vaults FROM vault_memberships WHERE user_id = p.id) g));
COMMIT;
VACUUM ANALYZE;
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
EOT
grep '^{' "$work/people" >"$work/data.json"
chmod 644 "$work/data.json"

# What the build and the import wrote goes to disk now, not under the load.
sql -c CHECKPOINT
sync
sleep 10
sql -c 'SELECT pg_stat_statements_reset()' >/dev/null
run=0
while [ "$run" -lt "$runs" ]; do
	run=$((run + 1))
	step "run $run of $runs: 105 requests a second for 30 s, then each alone for 8 s"
	docker run --rm --network host -v "$work/data.json:/work/data.json:ro" -v "$here/load/load.js:/load.js:ro" \
		"$k6" run --quiet /load.js >"$work/report" 2>"$work/k6.log" || {
		cat "$work/report"
		[ -n "${ANYWAY:-}" ] || fail "k6: $(tail -20 "$work/k6.log")"
	}
	echo
	cat "$work/report"
	echo
done

echo "Queries that took the most of Postgres's time (mean ms, max ms, calls, query):"
sql -F ' | ' -c "SELECT round(mean_exec_time::numeric, 2), round(max_exec_time::numeric, 1), calls,
	left(regexp_replace(query, '\s+', ' ', 'g'), 90)
	FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 12"
