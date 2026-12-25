#!/bin/sh
# npm start: the built app (npm run build), served the way the image serves it:
# the same Caddyfile and the same Caddy (docker/web.Dockerfile). Needs Docker.
#
#   PORT         on this computer, 3000 unless set
#   WEB_DIST     what to serve, dist unless set
#   SOURCE_URL, CONNECT_SRC   as for the image
set -eu
cd "$(dirname "$0")/.."
image=$(sed -n 's/^FROM \(caddy:[^ ]*\).*/\1/p' ../../docker/web.Dockerfile)
exec docker run --rm --init --read-only --tmpfs /tmp -e XDG_DATA_HOME=/tmp -e PORT=3000 \
	-p "127.0.0.1:${PORT:-3000}:3000" \
	-e "SOURCE_URL=${SOURCE_URL:-}" -e "CONNECT_SRC=${CONNECT_SRC:-}" \
	-v "$PWD/${WEB_DIST:-dist}:/srv:ro" -v "$PWD/Caddyfile:/etc/caddy/Caddyfile:ro" "$image"
