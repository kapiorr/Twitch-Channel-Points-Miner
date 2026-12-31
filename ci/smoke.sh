#!/bin/sh
# Starts the published image the way the README tells people to: compose.yaml,
# the example config and a ./data folder owned by the current user. Fails when
# the miner does not come up or cannot write to ./data.
#
#   ci/smoke.sh                   the image compose.yaml names
#   ci/smoke.sh <image>@<digest>  this one in its place
set -u
cd "$(dirname "$0")/.."

override=$(mktemp)
trap 'rm -f "$override"' EXIT
if [ -n "${1:-}" ]; then
	printf 'services:\n  twitch-miner:\n    image: %s\n' "$1" >"$override"
else
	echo 'services: {}' >"$override"
fi
compose() {
	docker compose -f compose.yaml -f "$override" "$@"
}

mkdir -p data
cp config.example.json data/config.json
PUID=$(id -u)
PGID=$(id -g)
export PUID PGID

compose pull --quiet
compose up -d

started=1
for _ in 1 2 3 4 5 6 7 8 9 10; do
	if compose logs 2>&1 | grep -q "Dashboard listening on http://0.0.0.0:5000"; then
		started=0
		break
	fi
	sleep 0.5
done
compose logs 2>&1 | head -5
compose down

if [ "$started" -ne 0 ]; then
	echo "::error::the published image did not start with compose.yaml"
	exit 1
fi
if [ ! -d data/analytics ]; then
	echo "::error::the container could not write to ./data"
	exit 1
fi
echo "the image starts and writes to ./data"
