# argocd-minikube-gitops

Plateforme GitOps complète sur un cluster Kubernetes local (Minikube), pilotée par **Argo CD**.
Une seule commande `kubectl apply` à la main ; tout le reste (Argo CD lui-même, la plateforme, les applications et leurs environnements) est décrit dans Git et réconcilié en continu.

```mermaid
flowchart LR
  dev[Développeur] -- push code --> GH[(GitHub repo)]
  GH -- workflow ci --> CI[GitHub Actions<br/>test · build · push]
  CI -- image sha-xxxx --> GHCR[(GHCR)]
  CI -- commit tag dans overlays/dev --> GH
  GH -- poll 60 s --> ARGO[Argo CD]
  subgraph Minikube
    ARGO --> ROOT[root app-of-apps]
    ROOT --> PLAT[platform<br/>argocd · sealed-secrets · monitoring]
    ROOT --> AS[ApplicationSet]
    AS --> D[hello-gitops-dev<br/>auto-sync]
    AS --> P[hello-gitops-prod<br/>sync manuel]
  end
  GHCR -. pull .-> D & P
```

## Ce que le projet démontre

| Pratique | Où |
|---|---|
| Bootstrap minimal + **app-of-apps** | `bootstrap/root-app.yaml` → `gitops/` |
| **Argo CD auto-géré** (upgrade = 1 ligne dans Git) | `gitops/platform/argocd.yaml` |
| **AppProjects** avec moindre privilège (repos, namespaces, ressources cluster) | `gitops/projects/` |
| **Sync waves** : projets → plateforme → apps | annotations `argocd.argoproj.io/sync-wave` |
| **ApplicationSet** (git directory generator) : 1 dossier = 1 environnement | `gitops/apps/hello-gitops-appset.yaml` |
| Politique de sync différente par env (`templatePatch`) | dev auto + self-heal, prod manuel |
| **Kustomize** base / overlays, HPA + PDB en prod | `apps/hello-gitops/deploy/` |
| CI qui **ne touche jamais le cluster** : elle commit le tag, Argo CD déploie | `.github/workflows/ci.yaml` |
| **Promotion par Pull Request** dev → prod | `.github/workflows/promote.yaml` |
| Charts Helm tiers gérés par Argo CD (versions épinglées) | sealed-secrets, kube-prometheus-stack |
| Observabilité : `/metrics` + ServiceMonitor scrapé par Prometheus | `servicemonitor.yaml` |
| Conteneur durci : distroless, non-root, rootfs read-only, caps drop | `Dockerfile`, `deployment.yaml` |

## Arborescence

```
bootstrap/
  argocd/            # install Argo CD v3.6.6 (kustomize) + ingress + réglages
  root-app.yaml      # app-of-apps, seul objet appliqué à la main
gitops/
  projects/          # AppProjects platform & apps            (wave -2)
  platform/          # argocd, sealed-secrets, monitoring      (wave -1)
  apps/              # ApplicationSet des apps métier          (wave 0)
apps/hello-gitops/
  src/               # API Go (stdlib) + tests + Dockerfile
  deploy/base/       # Deployment, Service, Ingress, ServiceMonitor
  deploy/overlays/   # dev, prod
scripts/             # bootstrap.sh, destroy.sh
.github/workflows/   # ci, promote-to-prod
```

## Prérequis

- Minikube ≥ 1.34, kubectl, Docker (driver par défaut)
- 4 CPU / 8 Go de RAM pour Minikube (Prometheus est le plus gourmand)
- Un fork / repo GitHub à toi. Si ton user n'est pas `k2nl`, remplace partout :
  ```bash
  grep -rl k2nl . | xargs sed -i 's/k2nl/<ton-user>/g'
  ```

## Démarrage

```bash
git push origin main             # Argo CD lit le repo distant, pas ton disque
make up                          # cluster + addons + Argo CD + root app
make image                       # image 'bootstrap' buildée dans Minikube (avant la 1re CI)
make status                      # suit la convergence
```

Puis ajoute la ligne `/etc/hosts` affichée par le script et ouvre :

| Service | URL | Identifiants |
|---|---|---|
| Argo CD | http://argocd.minikube.local | `admin` / `make argocd-pass` |
| Grafana | http://grafana.minikube.local | `admin` / `make grafana-pass` |
| App dev | http://hello-dev.minikube.local | — |
| App prod | http://hello.minikube.local | — (après `make sync-prod`) |

Sans ingress : `make ui` puis http://localhost:8080.

### Côté GitHub (une fois)

1. *Settings → Actions → General* : **Read and write permissions** + **Allow GitHub Actions to create and approve pull requests**.
2. Après le 1er run de la CI, passe le package `hello-gitops` en **public** dans GHCR (sinon il faut un `imagePullSecret`).
3. Si le repo est privé, déclare-le dans Argo CD : `argocd repo add https://github.com/<user>/argocd-minikube-gitops.git --username <user> --password <PAT>`.

## Scénarios de démo (pour un entretien)

**1. Déploiement continu en dev**
Modifie le message dans `main.go`, push. La CI teste, build `sha-abc1234`, commit le tag dans `overlays/dev`. ~1 min plus tard Argo CD déploie : `curl hello-dev.minikube.local`.

**2. Self-heal**
```bash
kubectl -n hello-gitops-dev scale deploy hello-gitops --replicas=5
kubectl -n hello-gitops-dev delete svc hello-gitops
```
Argo CD remet l'état déclaré dans Git en quelques secondes.

**3. Promotion contrôlée en prod**
*Actions → promote-to-prod → Run workflow* ouvre une PR qui recopie le tag dev en prod. Merge → `hello-gitops-prod` passe *OutOfSync* → `make sync-prod` (ou bouton Sync).

**4. Rollback**
`git revert <commit deploy(prod)>` puis sync. Le rollback est un commit comme un autre, donc audité.

**5. Ajouter un environnement**
`cp -r apps/hello-gitops/deploy/overlays/dev apps/hello-gitops/deploy/overlays/staging`, adapte namespace/host, push → l'ApplicationSet crée `hello-gitops-staging` sans aucune autre modif. (le namespace `hello-gitops-staging` est déjà autorisé par le projet `apps`).

**6. Secret chiffré dans Git**
```bash
kubectl create secret generic hello-secret -n hello-gitops-dev \
  --from-literal=API_KEY=s3cr3t --dry-run=client -o yaml \
  | kubeseal -o yaml > apps/hello-gitops/deploy/overlays/dev/sealed-secret.yaml
```
Ajoute-le aux `resources` de l'overlay, push : seul le controller du cluster peut le déchiffrer.

**7. Upgrade d'Argo CD**
Change `v3.6.6` dans `bootstrap/argocd/kustomization.yaml`, push. Argo CD se met à jour lui-même.

## Observabilité

Prometheus découvre le `ServiceMonitor` de l'app. Dans Grafana → Explore :
```promql
sum by (namespace) (rate(hello_gitops_requests_total[1m]))
```
Petit générateur de trafic : `while true; do curl -s hello-dev.minikube.local >/dev/null; sleep 0.2; done`

## Pistes d'évolution

- **Argo CD Image Updater** à la place du commit de tag par la CI
- **Argo Rollouts** : canary en prod avec analyse Prometheus
- **Notifications** Argo CD → Slack / Discord
- **SSO** (Dex + GitHub OAuth) et RBAC par équipe
- **cert-manager** + TLS local (mkcert)
- **Kyverno** : politiques (images signées, pas de `:latest`, limits obligatoires)
- Multi-cluster : un 2e profil Minikube enregistré dans Argo CD comme cluster « prod »

## Nettoyage

```bash
make down
```
