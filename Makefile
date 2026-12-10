PROFILE ?= gitops
IMAGE   ?= ghcr.io/k2nl/hello-gitops
export PROFILE

.PHONY: help up image status sync-prod argocd-pass grafana-pass ui test validate down

help: ## Affiche cette aide
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n",$$1,$$2}'

up: ## Crée le cluster + Argo CD + app-of-apps
	./scripts/bootstrap.sh

image: ## Build l'image dans Minikube (tag 'bootstrap', avant la 1re CI)
	minikube -p $(PROFILE) image build -t $(IMAGE):bootstrap --build-opt=build-arg=VERSION=local apps/hello-gitops/src

status: ## État des Applications Argo CD
	kubectl -n argocd get applications -o custom-columns=NAME:.metadata.name,SYNC:.status.sync.status,HEALTH:.status.health.status,REV:.status.sync.revision

sync-prod: ## Synchronise la prod (déclenchement manuel volontaire)
	kubectl -n argocd patch application hello-gitops-prod --type merge \
	  -p '{"operation":{"initiatedBy":{"username":"make"},"sync":{"prune":true}}}'

argocd-pass: ## Mot de passe admin Argo CD
	@kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d; echo

grafana-pass: ## Mot de passe admin Grafana
	@kubectl -n monitoring get secret monitoring-grafana -o jsonpath='{.data.admin-password}' | base64 -d; echo

ui: ## Port-forward Argo CD sur localhost:8080 (sans ingress)
	kubectl -n argocd port-forward svc/argocd-server 8080:80

test: ## Tests Go
	cd apps/hello-gitops/src && go test -race ./...

validate: ## kustomize build de chaque overlay
	@for o in apps/*/deploy/overlays/*; do echo "== $$o"; kubectl kustomize $$o >/dev/null && echo OK; done

down: ## Supprime le cluster
	./scripts/destroy.sh
