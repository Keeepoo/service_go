#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
users="${1:-500}"
case "$users" in 500|1200) ;; *) echo 'Usage: scripts/load_docker.sh 500|1200' >&2; exit 2;; esac
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
prefix="${stamp}-docker${users}"
mkdir -p evidence
python3 scripts/watch_hpa.py "evidence/${prefix}-hpa.txt" 330 &
watch_pid=$!
trap 'kill "$watch_pid" 2>/dev/null || true' EXIT
# Generator and Kind share the Docker VM network. Traffic still passes through NGINX.
docker run --rm --name telemetry-locust --network kind --user "$(id -u):$(id -g)" \
  -e TARGET_HOST_HEADER=localhost \
  -v "$PWD/loadtest:/mnt/locust:ro" -v "$PWD/evidence:/evidence" \
  locustio/locust:2.33.2 -f /mnt/locust/locust_fast.py --headless \
  -H http://telemetry-final-control-plane:30080 -u "$users" -r 100 -t 5m \
  --csv "/evidence/${prefix}" --csv-full-history --html "/evidence/${prefix}.html" \
  2>&1 | tee "evidence/${prefix}.log"
