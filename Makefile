.PHONY: up down tidy build migrate-diff migrate-apply helm-install helm-uninstall test e2e e2e-no-setup

# ─── Local Docker Compose ─────────────────────────────────────────────────────

up:
	docker compose -f deploy/docker-compose.yml up --build -d

down:
	docker compose -f deploy/docker-compose.yml down -v

logs:
	docker compose -f deploy/docker-compose.yml logs -f

# ─── Go ───────────────────────────────────────────────────────────────────────

tidy:
	go mod tidy

build:
	go build ./apps/manager ./apps/scraper ./apps/saver

test:
	go test ./...

# e2e: builds the stack, runs all e2e tests, then tears it down.
e2e:
	go test ./e2e/... -v -timeout 15m

# e2e-no-setup: runs e2e tests against an already-running stack (make up first).
e2e-no-setup:
	E2E_NO_SETUP=1 go test ./e2e/... -v -timeout 10m

# ─── Atlas Migrations ─────────────────────────────────────────────────────────

# Generate a new migration from GORM model changes.
migrate-diff:
	DATABASE_URL="postgres://wiki:wiki@localhost:5433/wikidb?sslmode=disable" \
	  atlas migrate diff --env local --config migrations/atlas.hcl

# Apply pending migrations against a running local Postgres.
migrate-apply:
	atlas migrate apply \
	  --url "postgres://wiki:wiki@localhost:5433/wikidb?sslmode=disable" \
	  --dir "file://migrations"

# ─── Kubernetes / Helm ────────────────────────────────────────────────────────

# Build and load images into the local cluster (minikube example).
images:
	docker build -f apps/manager/Dockerfile  -t temporal-wiki/manager:latest  .
	docker build -f apps/scraper/Dockerfile  -t temporal-wiki/scraper:latest  .
	docker build -f apps/saver/Dockerfile    -t temporal-wiki/saver:latest    .
	docker build -f migrations/Dockerfile    -t temporal-wiki/migrate:latest  .
	minikube image load temporal-wiki/manager:latest
	minikube image load temporal-wiki/scraper:latest
	minikube image load temporal-wiki/saver:latest
	minikube image load temporal-wiki/migrate:latest

helm-install: images
	helm dependency update deploy/helm/temporal-wiki
	helm upgrade --install temporal-wiki deploy/helm/temporal-wiki \
	  --namespace temporal-wiki --create-namespace \
	  --values deploy/helm/temporal-wiki/values.yaml

helm-uninstall:
	helm uninstall temporal-wiki --namespace temporal-wiki
