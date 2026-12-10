#!/usr/bin/env bash
set -euo pipefail
PROFILE="${PROFILE:-gitops}"
read -r -p "Supprimer le cluster Minikube '$PROFILE' ? [y/N] " ok
[[ "$ok" =~ ^[yY]$ ]] && minikube delete -p "$PROFILE"
