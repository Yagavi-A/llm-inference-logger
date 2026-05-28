# LLM Inference Logger

End-to-end chatbot with inference logging, Kafka ingestion, PostgreSQL storage, and Prometheus/Grafana observability.

## What you get


| Feature                                 | Where                                                                      |
| --------------------------------------- | -------------------------------------------------------------------------- |
| Multi-turn chat                         | [http://localhost:3002](http://localhost:3002)                             |
| List / cancel / resume conversations    | Chat UI sidebar                                                            |
| Inference logs in-app (no SQL required) | [http://localhost:3002/logs](http://localhost:3002/logs)                   |
| Conversation IDs in UI                  | Sidebar, chat header, logs table                                           |
| Multi-provider LLM                      | `PROVIDER_NAME` in `.env` (Groq, OpenAI, Anthropic, Gemini)                |
| Optional streaming (SSE)                | Checkbox on chat (off by default; Groq may not support it)                 |
| Event pipeline                          | Kafka → ingestion service → Postgres                                       |
| Dashboards                              | Grafana [http://localhost:3001](http://localhost:3001) (`admin` / `admin`) |


## Architecture

```text
Next.js (Chat + /logs)
      ↓
Go backend (chat-service) :8080
      ↓
pkg/llmwrapper → provider adapter → LLM API
      ↓
Kafka topic: inference-logs
      ↓
Go ingestion-service :8081 → PostgreSQL

Prometheus scrapes /metrics on both Go services → Grafana
```

## One-command setup

```bash
cp .env.example .env
# Edit .env - set OPENAI_API_KEY (Groq key when PROVIDER_NAME=groq)

docker compose up --build -d
```

## Local self-hosted Kubernetes (minimal)

This repo includes a minimal local k8s deployment in `k8s/local-self-hosted.yaml` (frontend, backend, ingestion-service, postgres, zookeeper, kafka).

### Prerequisites
- A local cluster (`minikube`, `k3d`, or `kind`)
- `kubectl`
- Docker images built locally:

```bash
docker compose build backend ingestion-service frontend
```

If using `kind`, load images into the cluster:

```bash
kind load docker-image llm-inference-logger-backend:latest
kind load docker-image llm-inference-logger-ingestion-service:latest
kind load docker-image llm-inference-logger-frontend:latest
```

### Deploy

```bash
kubectl apply -f k8s/local-self-hosted.yaml
kubectl apply -f k8s/secret.example.yaml
```

Edit secret with your real key:

```bash
kubectl -n llm-logger edit secret llm-secrets
```

### Access locally

```bash
kubectl -n llm-logger port-forward svc/backend 8080:8080
kubectl -n llm-logger port-forward svc/frontend 3002:3002
```

Open:
- Frontend: http://localhost:3002
- Backend health: http://localhost:8080/health

### Verify pods

```bash
kubectl -n llm-logger get pods
kubectl -n llm-logger get svc
```


| Service     | URL                                                                          |
| ----------- | ---------------------------------------------------------------------------- |
| Frontend    | [http://localhost:3002](http://localhost:3002) (or set `FRONTEND_PORT=3000`) |
| Backend API | [http://localhost:8080](http://localhost:8080)                               |
| Ingestion   | [http://localhost:8081](http://localhost:8081)                               |
| Prometheus  | [http://localhost:9090](http://localhost:9090)                               |
| Grafana     | [http://localhost:3001](http://localhost:3001)                               |


### Fresh database (dev)

If schema errors or you want a clean slate:

```bash
docker compose down -v && docker compose up --build -d
```

## Provider configuration (`.env`)


| `PROVIDER_NAME`             | Keys / settings                                                                                         |
| --------------------------- | ------------------------------------------------------------------------------------------------------- |
| `groq` (default in example) | `OPENAI_API_KEY`, `OPENAI_BASE_URL=https://api.groq.com/openai/v1`, `OPENAI_MODEL=llama-3.1-8b-instant` |
| `openai`                    | Same vars, OpenAI URLs                                                                                  |
| `anthropic`                 | `ANTHROPIC_API_KEY`, `OPENAI_MODEL=claude-3-5-haiku-20241022`                                           |
| `gemini`                    | `GEMINI_API_KEY`, `OPENAI_MODEL=gemini-2.0-flash`                                                       |

`MAX_OUTPUT_TOKENS` applies across adapters (default `256`) and is recommended to control latency/cost.


## UI routes

- `/` — Chat. Shows conversation ID in header; short ID in sidebar.
- `/logs` — Inference logs table (provider, model, status, latency, tokens, previews). Filter by conversation ID or click **Use active chat**.

## Streaming (SSE)

- **Off by default** — full reply appears at once (works reliably with Groq).
- **On** — tokens appear incrementally. Some providers/models return `feature not supported`; the UI can fall back to non-streaming.

## API (backend)


| Method   | Path                                                    |
| -------- | ------------------------------------------------------- |
| POST     | `/api/session`                                          |
| GET/POST | `/api/conversations`                                    |
| GET      | `/api/conversations/{id}/messages`                      |
| POST     | `/api/conversations/{id}/chat`                          |
| POST     | `/api/conversations/{id}/chat/stream`                   |
| POST     | `/api/conversations/{id}/cancel`                          |
| POST     | `/api/conversations/{id}/resume`                          |
| GET      | `/api/inference-logs?sessionId=&conversationId=&limit=` |
| GET      | `/metrics`                                              |


## Project layout

```text
frontend/                 # Next.js — chat + inference logs pages
services/chat-service/    # Go API + LLM wrapper
services/ingestion-service/
pkg/llmwrapper/           # Provider adapters + Kafka logging
pkg/store/                # Postgres
pkg/redact/               # PII masking on log previews
pkg/metrics/              # Prometheus
infra/postgres/init.sql
infra/prometheus/
infra/grafana/
```

## Schema

- **conversations** — session, title, status (`active` / `cancelled`)
- **chat_messages** — role, content, ordered by time
- **inference_logs** — one row per LLM call (`log_id` unique), latency, tokens, redacted previews

## Prometheus troubleshooting

**Empty query result** for `rate(http_requests_total[1m])` usually means:

1. **Evaluation time is in the past** — In the Graph UI, use **Evaluation time → now** (or enable **Use local time**). A fixed timestamp with no traffic in the previous minute returns nothing.
2. **No recent traffic** — Send a few chat messages or open `/logs` and click Refresh, then re-run the query.
3. **Prefer a range** — Switch to the **Graph** tab, set range to **Last 15 minutes**, query:
  ```promql
   sum(rate(http_requests_total[1m])) by (job)
  ```

Check targets: **Status → Targets** — `backend` and `ingestion-service` should be **UP**.

Useful queries:

```promql
sum(rate(http_requests_total[1m])) by (job)
sum(rate(llm_requests_total[1m])) by (status)
histogram_quantile(0.95, sum(rate(llm_request_duration_seconds_bucket[5m])) by (le))
rate(kafka_messages_consumed_total[1m])
rate(ingestion_records_stored_total[1m])
```

## Demo checklist

1. `docker compose up --build -d`
2. Chat — send messages (streaming off)
3. **Inference Logs** — show rows for your conversation ID
4. Grafana — LLM Go Services dashboard
5. Optional: Prometheus targets + one query above

## Tests

```bash
go test ./...
```

Covers PII redaction, ingestion validation, provider selection, and chat-service HTTP handlers (mocked store + LLM).

## Submission

Send to `work@ollive.ai`: repo URL, `ARCHITECTURE_NOTES.md`, demo link/screenshots.
