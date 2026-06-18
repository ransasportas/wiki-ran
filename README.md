# temporal-wiki

A distributed Wikipedia link-graph scanner built on [Temporal](https://temporal.io). Given a Wikipedia page URL, the system crawls all article links it references and persists them to Postgres.

## How it works

```
[Client]
   │
   ▼  POST /api/v1/scans
[Manager]  ────────────────────────► [Temporal Server]
   │  starts WikiScanWorkflow               │
   │                          ┌────────────┤
   │                          ▼            ▼
   │                   [Scraper (x2)]  [Saver (x2)]
   │                   wiki-scrape-tq  wiki-save-tq
   │                   Fetches page    Writes results
   │                   Returns URLs    to Postgres
   │
   ▼  GET /api/v1/scans/:id
[Manager reads Postgres]
```

**Three services, two task queues:**

| Service | Role | Temporal queue |
|---------|------|---------------|
| **Manager** | REST API + workflow orchestrator | `wiki-workflow-tq` |
| **Scraper** (Service 1) | HTTP-fetches Wikipedia, extracts article links | `wiki-scrape-tq` |
| **Saver** (Service 2) | Writes scan results to Postgres | `wiki-save-tq` |

Temporal provides fault tolerance — if any service crashes mid-workflow, work is automatically retried on a surviving replica when it comes back up.

---

## Folder structure

```
temporal-wiki/
│
├── apps/                        # Deployable services — each owns its entrypoint + Dockerfile
│   │                            # + any private packages (enforced by Go's internal/ rule)
│   │
│   ├── manager/
│   │   ├── main.go              # Starts REST API + registers WikiScanWorkflow worker
│   │   ├── Dockerfile           # Multi-stage build → distroless runtime
│   │   └── internal/api/
│   │       ├── service.go       # Business logic: Create/Get/List scan, Ping
│   │       ├── handlers.go      # HTTP translation: parse → call service → respond
│   │       ├── errors.go        # APIError type + ErrBadRequest/NotFound/Internal/Unavailable
│   │       └── server.go        # Gin router, handle() middleware, request logger
│   │
│   ├── scraper/
│   │   ├── main.go              # Registers ScrapeActivity worker
│   │   └── Dockerfile
│   │
│   └── saver/
│       ├── main.go              # Registers SaveActivity worker
│       └── Dockerfile
│
├── shared/                      # Cross-cutting packages imported by multiple apps
│   ├── config/
│   │   └── config.go            # All config loaded from env vars with defaults
│   │
│   ├── db/
│   │   ├── models.go            # ScanRequest + ScanResult GORM models (UUID PKs)
│   │   └── db.go                # Opens Postgres connection with pool settings
│   │
│   ├── temporal/
│   │   ├── shared.go            # Task queue names + shared input/output types
│   │   ├── workflow.go          # WikiScanWorkflow: Scrape → Save, marks failed on error
│   │   ├── scrape_activity.go   # ScrapeActivities — HTTP fetch + HTML parse
│   │   ├── save_activity.go     # SaveActivities — idempotent Postgres write + MarkScanFailed
│   │   └── errors.go            # Non-retryable Temporal error helpers
│   │
│   └── wikipedia/
│       └── parser.go            # Stream-tokenizes HTML, extracts /wiki/* links
│
├── migrations/
│   ├── atlas.hcl                # Atlas project config (GORM external schema provider)
│   ├── Dockerfile               # Builds the automate binary for the K8s pre-install Job
│   ├── automate/
│   │   └── main.go              # Runs GORM AutoMigrate — used by Docker Compose + K8s Job
│   ├── migrate/
│   │   └── main.go              # Atlas schema exporter — dev tool, called by atlas CLI only
│   └── *.sql                    # Generated migration files (committed to VCS)
│
├── deploy/
│   ├── docker-compose.yml       # Full local stack (postgres, temporal, all services)
│   └── helm/temporal-wiki/
│       ├── Chart.yaml           # Declares Temporal subchart dependency
│       ├── values.yaml          # Replica counts, image tags, HPA config, resource limits
│       └── templates/
│           ├── _helpers.tpl
│           ├── configmap.yaml           # Non-secret env vars
│           ├── secret.yaml              # DB credentials
│           ├── migrate-job.yaml         # Helm pre-install/pre-upgrade hook (runs automate)
│           ├── manager-deployment.yaml  # + service, ingress, hpa
│           ├── scraper-deployment.yaml  # + hpa
│           ├── saver-deployment.yaml    # + hpa
│           └── postgres-*.yaml          # deployment, service, pvc
│
├── e2e/
│   └── e2e_test.go              # End-to-end tests against the full docker-compose stack
│
├── go.mod
├── Makefile
└── README.md
```

---

## REST API

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/api/v1/scans` | Submit a Wikipedia URL to scan |
| `GET` | `/api/v1/scans/:id` | Get scan status and results |
| `GET` | `/api/v1/scans` | List recent scans (paginated, `?page=N`) |
| `GET` | `/healthz` | Liveness probe |
| `GET` | `/readyz` | Readiness probe (checks DB) |

---

## Running locally with Docker Compose

### Prerequisites

- [Docker Desktop](https://www.docker.com/products/docker-desktop/) (or Docker + Docker Compose v2)

### Start the full stack

```bash
make up
```

This builds and starts:
- `postgres` — database (host port 5433, internal port 5432)
- `temporal` — Temporal dev server backed by the same Postgres (port 7233)
- `temporal-ui` — Temporal Web UI (port 8080)
- `migrate` — one-shot job that applies Atlas migrations and exits
- `scraper-1`, `scraper-2` — two Scraper replicas
- `saver-1`, `saver-2` — two Saver replicas
- `manager-1` (port 8081), `manager-2` (port 8082) — two Manager replicas

Wait ~30 seconds for Temporal to finish initialising, then:

### Submit a scan

```bash
curl -X POST http://localhost:8081/api/v1/scans \
  -H "Content-Type: application/json" \
  -d '{"page_url": "https://en.wikipedia.org/wiki/Go_(programming_language)"}'
```

Response:

```json
{"page_url":"https://en.wikipedia.org/wiki/Go_(programming_language)","scan_id":"a1b2c3...","status":"running"}
```

### Poll for results

```bash
curl http://localhost:8081/api/v1/scans/<scan_id>
```

Once the workflow completes (typically 5–10 seconds):

```json
{
  "scan_id": "a1b2c3...",
  "page_url": "https://en.wikipedia.org/wiki/Go_(programming_language)",
  "status": "done",
  "linked_urls": [
    "https://en.wikipedia.org/wiki/Programming_language",
    "https://en.wikipedia.org/wiki/Concurrency_(computer_science)",
    ...
  ],
  "created_at": "2025-01-01T00:00:00Z"
}
```

### View workflows in the Temporal UI

Open [http://localhost:8080](http://localhost:8080) to see running and completed workflows, event histories, and retry state.

### Test fault tolerance

Kill a scraper mid-flight and verify the workflow completes via the surviving replica:

```bash
docker compose -f deploy/docker-compose.yml stop scraper-1

curl -X POST http://localhost:8081/api/v1/scans \
  -H "Content-Type: application/json" \
  -d '{"page_url": "https://en.wikipedia.org/wiki/Temporal_logic"}'
# → workflow completes on scraper-2
```

### Stop the stack

```bash
make down   # stops all containers and removes volumes
```

### Other useful commands

```bash
make logs           # follow logs for all services
make tidy           # go mod tidy
make build          # compile all three binaries locally
```

---

## Running locally with Kubernetes + Helm (minikube)

### Prerequisites

- [minikube](https://minikube.sigs.k8s.io/docs/start/) — `brew install minikube`
- [Helm](https://helm.sh/docs/intro/install/) — `brew install helm`
- [kubectl](https://kubernetes.io/docs/tasks/tools/) — `brew install kubectl`

### 1. Start minikube

```bash
minikube start --cpus 4 --memory 6g
```

### 2. Build images and load into minikube

```bash
make images
```

This builds all four Docker images (`manager`, `scraper`, `saver`, `migrate`) and loads them directly into the minikube Docker daemon so no registry is needed.

### 3. Add the Temporal Helm repository

```bash
helm repo add temporal https://helm.release.temporal.io
helm repo update
```

### 4. Install the chart

```bash
make helm-install
```

This runs:

```bash
helm dependency update deploy/helm/temporal-wiki   # pulls Temporal subchart
helm upgrade --install temporal-wiki deploy/helm/temporal-wiki \
  --namespace temporal-wiki --create-namespace \
  --values deploy/helm/temporal-wiki/values.yaml
```

Before any pod starts, Helm runs the **pre-install `migrate` Job** (see `templates/migrate-job.yaml`) to apply database migrations. Helm will wait for the Job to complete before proceeding.

### 5. Verify everything is running

```bash
kubectl get pods -n temporal-wiki
```

Expected output (all `Running`):

```
NAME                                          READY   STATUS      RESTARTS
temporal-wiki-manager-<hash>                  1/1     Running     0
temporal-wiki-manager-<hash>                  1/1     Running     0
temporal-wiki-scraper-<hash>                  1/1     Running     0
temporal-wiki-scraper-<hash>                  1/1     Running     0
temporal-wiki-saver-<hash>                    1/1     Running     0
temporal-wiki-saver-<hash>                    1/1     Running     0
temporal-wiki-postgres-<hash>                 1/1     Running     0
temporal-wiki-temporal-frontend-<hash>        1/1     Running     0
...
temporal-wiki-migrate-<hash>                  0/1     Completed   0
```

### 6. Access the Manager API

```bash
kubectl port-forward svc/temporal-wiki-manager 8081:8081 -n temporal-wiki
```

Then use the same `curl` commands as in the Docker Compose section above.

### 7. Access the Temporal Web UI

```bash
kubectl port-forward svc/temporal-wiki-temporal-web 8080:8080 -n temporal-wiki
```

Open [http://localhost:8080](http://localhost:8080).

### 8. Scale services up or down

```bash
kubectl scale deployment temporal-wiki-scraper --replicas=5 -n temporal-wiki
```

Or update `values.yaml` and re-run `helm upgrade`:

```bash
helm upgrade temporal-wiki deploy/helm/temporal-wiki \
  --namespace temporal-wiki \
  --set scraper.replicaCount=5
```

### 9. Uninstall

```bash
make helm-uninstall
```

---

## Managing database migrations (Atlas)

Migrations are SQL files generated by [Atlas](https://atlasgo.io) from the GORM model definitions in `shared/db/models.go`.

### Install Atlas

```bash
brew install ariga/tap/atlas
```

### Generate a migration after changing GORM models

```bash
# Requires a running Postgres and Docker (Atlas uses a Docker dev database for diffing)
make migrate-diff
```

This runs `atlas migrate diff --env local` which:
1. Calls `go run ./migrations/migrate` to read the current GORM schema
2. Diffs it against the last applied migration
3. Writes a new `.sql` file to `migrations/`

Commit the generated file alongside the model change.

### Apply migrations manually

```bash
# Against local Postgres (started by docker-compose)
make migrate-apply
```

In production (Docker Compose and Kubernetes), migrations are applied automatically by the `migrate` service / Job before any application pods start.

---

## End-to-end tests

The test suite lives in `e2e/e2e_test.go` and covers four scenarios:

| Test | What it proves |
|------|---------------|
| `TestStatusTransitions` | POST returns `running` immediately; GET eventually returns `done` |
| `TestResultsNonEmpty` | Linked URLs are stored in Postgres and are valid Wikipedia article paths |
| `TestFaultTolerance` | Workflow completes on `scraper-2` when `scraper-1` is stopped before the scan |
| `TestConcurrentScans` | Four scans submitted simultaneously all reach `done` with non-empty results |

### Option A — let the test manage the stack (self-contained)

```bash
make e2e
# go test ./e2e/... -v -timeout 15m
```

`TestMain` runs `docker compose up --build -d`, waits up to 4 minutes for the Manager's `/healthz` to respond, then runs the tests, and finally tears the stack down with `docker compose down -v`.

### Option B — run against an already-running stack

```bash
make up          # start the stack manually
# ... wait for it to be ready ...
make e2e-no-setup
# E2E_NO_SETUP=1 go test ./e2e/... -v -timeout 10m
```

> **Note:** `TestFaultTolerance` is automatically skipped when `E2E_NO_SETUP=1` because it needs to control the docker-compose services.

---

## Environment variables

All services are configured exclusively through environment variables. Defaults are set in `shared/config/config.go`.

| Variable | Default | Used by |
|----------|---------|---------|
| `TEMPORAL_HOST` | `localhost:7233` | all |
| `TEMPORAL_NAMESPACE` | `default` | all |
| `DB_HOST` | `localhost` | Manager, Saver |
| `DB_PORT` | `5432` | Manager, Saver |
| `DB_USER` | `wiki` | Manager, Saver |
| `DB_PASSWORD` | `wiki` | Manager, Saver |
| `DB_NAME` | `wikidb` | Manager, Saver |
| `DB_SSLMODE` | `disable` | Manager, Saver |
| `LISTEN_ADDR` | `:8081` | Manager |
| `MAX_CONCURRENT_WORKFLOWS` | `10` | Manager |
| `MAX_CONCURRENT_ACTIVITIES` | `10` | Scraper, Saver |
| `WIKIPEDIA_TIMEOUT` | `20s` | Scraper |
