#!/usr/bin/env bash
# Crée le cluster Minikube, installe Argo CD et branche l'app-of-apps.
# Idempotent : peut être relancé sans casse.
set -euo pipefail

PROFILE="${PROFILE:-gitops}"
CPUS="${CPUS:-4}"
MEMORY="${MEMORY:-8192}"
K8S_VERSION="${K8S_VERSION:-stable}"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"

log() { printf '\033[1;34m▶ %s\033[0m\n' "$*"; }

for bin in minikube kubectl; do
  command -v "$bin" >/dev/null || { echo "❌ $bin introuvable"; exit 1; }
done

log "Cluster Minikube '$PROFILE' (${CPUS} CPU / ${MEMORY} Mo)"
if ! minikube status -p "$PROFILE" >/dev/null 2>&1; then
  minikube start -p "$PROFILE" --cpus "$CPUS" --memory "$MEMORY" \
    --kubernetes-version "$K8S_VERSION" --driver "${DRIVER:-docker}"
fi
kubectl config use-context "$PROFILE" >/dev/null

log "Addons : ingress + metrics-server (pour le HPA)"
minikube addons enable ingress -p "$PROFILE"
minikube addons enable metrics-server -p "$PROFILE"
kubectl -n ingress-nginx rollout status deploy/ingress-nginx-controller --timeout=180s

log "Installation d'Argo CD (server-side apply : CRDs volumineuses)"
kubectl apply --server-side --force-conflicts -k "$ROOT_DIR/bootstrap/argocd"
kubectl -n argocd rollout status deploy/argocd-server --timeout=300s
kubectl -n argocd rollout status deploy/argocd-repo-server --timeout=300s
kubectl -n argocd rollout status deploy/argocd-applicationset-controller --timeout=300s

log "App-of-apps : à partir d'ici, tout vient de Git"
kubectl apply -f "$ROOT_DIR/bootstrap/root-app.yaml"

IP="$(minikube ip -p "$PROFILE")"
PASS="$(kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d)"

cat <<MSG

✅ Bootstrap terminé.

1) Ajoute dans /etc/hosts (driver docker sur macOS/Windows : utilise 127.0.0.1 + 'minikube tunnel -p $PROFILE') :
   $IP argocd.minikube.local grafana.minikube.local hello-dev.minikube.local hello.minikube.local

2) Argo CD  → http://argocd.minikube.local   (admin / $PASS)
   Grafana  → http://grafana.minikube.local  (admin / voir 'make grafana-pass')
   App dev  → http://hello-dev.minikube.local
   App prod → http://hello.minikube.local     (sync manuel)

MSG
