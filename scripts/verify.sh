#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
go test -count=1 -v ./...
go vet ./...
python3 scripts/smoke.py
kubectl -n telemetry get pods,hpa,ingress
