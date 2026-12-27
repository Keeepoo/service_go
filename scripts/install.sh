#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
for tool in kind kubectl helm docker; do command -v "$tool" >/dev/null; done
export KUBECONFIG="${KUBECONFIG:-$PWD/telemetry.kubeconfig}"
if ! kind get clusters | grep -qx telemetry-final; then
 kind create cluster --name telemetry-final --config k8s/kind.yaml
fi
kind get kubeconfig --name telemetry-final > "$KUBECONFIG"
docker build -t telemetry-service:v1 .
kind load docker-image telemetry-service:v1 --name telemetry-final
kubectl create namespace telemetry --dry-run=client -o yaml | kubectl apply -f -
helm repo add bitnami https://charts.bitnami.com/bitnami
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo add grafana https://grafana.github.io/helm-charts
helm repo add nginx-stable https://helm.nginx.com/stable
helm repo update
helm upgrade --install redis bitnami/redis --version 28.3.20 -n telemetry -f k8s/redis-values.yaml
kubectl apply -f k8s/app.yaml
kubectl apply -f k8s/metrics-server.yaml
# Local Kind only: kubelet uses self-signed certificates. Never copy blindly to cloud.
kubectl -n kube-system patch deployment metrics-server --type=json -p '[{"op":"add","path":"/spec/template/spec/containers/0/args/-","value":"--kubelet-insecure-tls"}]'
helm upgrade --install monitoring prometheus-community/prometheus --version 31.3.1 -n monitoring --create-namespace -f monitoring/prometheus-values.yaml
helm upgrade --install grafana grafana/grafana --version 10.5.15 -n monitoring -f monitoring/grafana-values.yaml
helm upgrade --install nginx nginx-stable/nginx-ingress --version 2.9.2 -n ingress --create-namespace -f k8s/nginx-values.yaml
kubectl -n telemetry rollout status deployment/telemetry --timeout=300s
