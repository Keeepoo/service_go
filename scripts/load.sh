#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
users="${1:-500}"
case "$users" in 500|1200) ;; *) echo 'Usage: scripts/load.sh 500|1200' >&2; exit 2;; esac
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
prefix="evidence/${stamp}-fast${users}"
mkdir -p evidence
curl --fail --silent "${BASE_URL:-http://localhost:18080}/readyz"
python3 scripts/watch_hpa.py "${prefix}-hpa.txt" 330 &
watch_pid=$!
trap 'kill "$watch_pid" 2>/dev/null || true' EXIT
locust -f loadtest/locust_fast.py --headless -H "${BASE_URL:-http://localhost:18080}" \
  -u "$users" -r 100 -t 5m --csv "$prefix" --csv-full-history --html "${prefix}.html" \
  2>&1 | tee "${prefix}.log"
