# Architecture Notes

## System overview

```text
┌─────────────┐     ┌──────────────┐     ┌─────────────┐
│  Next.js    │────▶│ chat-service │────▶│ LLM provider│
│  /  /logs   │     │   :8080      │     │ Groq/OpenAI │
└─────────────┘     └──────┬───────┘     │ Anthropic   │
                           │             │ Gemini      │
                           │ publish     └─────────────┘
                           ▼
                    ┌──────────────┐
                    │    Kafka     │
                    │ inference-   │
                    │    logs      │
                    └──────┬───────┘
                           │ consume
                           ▼
                    ┌──────────────┐     ┌────────────┐
                    │  ingestion   │────▶│ PostgreSQL │
                    │   :8081      │     └────────────┘
                    └──────────────┘

     chat-service & ingestion-service
              │ /metrics
              ▼
        ┌────────────┐     ┌─────────┐
        │ Prometheus │────▶│ Grafana │
        └────────────┘     └─────────┘
```

## Ingestion flow

1. User sends a message from Next.js (`POST /chat` or `/chat/stream`).
2. Backend stores the user message in `chat_messages`.
3. `pkg/llmwrapper` calls the configured **provider adapter**.
4. Wrapper builds an inference log: `logId`, provider, model, latency, tokens, status, **redacted** input/output previews.
5. Log is published to Kafka (`inference-logs`), with retries; failures go to `inference-logs-dlq`.
6. Ingestion service validates JSON, inserts into `inference_logs` (`ON CONFLICT (log_id) DO NOTHING`).
7. Assistant message saved; response returned to UI.
8. **Inference Logs** page loads data via `GET /api/inference-logs` (filter by `conversationId`).

## Logging strategy

- One Kafka event per LLM call (success or error).
- Previews truncated (~280 chars) and passed through `pkg/redact` (email, phone, API-key patterns).
- Chat path does not block on Postgres for logs (DB writes happen in the ingestion service), but Kafka publish itself is synchronous from the wrapper (with a few retries), so it can add a small amount of latency.
- UI exposes logs without requiring `psql` or Grafana.

## Multi-provider support


| `PROVIDER_NAME`                | Package                    | Notes                                              |
| ------------------------------ | -------------------------- | -------------------------------------------------- |
| `groq`, `openai`, `openrouter` | `OpenAICompatibleProvider` | Chat Completions; streaming via SSE when supported |
| `anthropic`, `claude`          | `AnthropicProvider`        | Messages API                                       |
| `gemini`, `google`             | `GeminiProvider`           | `generateContent`; streams full reply in one chunk |


Env-based selection only (no runtime provider picker in UI).

## Streaming

- Backend: `POST /api/conversations/{id}/chat/stream` returns **Server-Sent Events** (`data: {"type":"chunk",...}`).
- Frontend: optional checkbox; **default off** because Groq often returns `feature not supported` for stream on some models.
- Non-streaming path: single JSON response with full assistant text + metrics.

## PII redaction

Applied in `pkg/llmwrapper` before Kafka publish on `inputPreview` and `outputPreview`. Not applied to full `chat_messages` content (only log previews).

## Failure handling


| Scenario                              | Behavior                                                  |
| ------------------------------------- | --------------------------------------------------------- |
| LLM provider error                    | `502` to client; error log to Kafka when publish succeeds |
| Kafka publish fails (after 3 retries) | Logged; copy to DLQ topic; `kafka_publish_errors_total`   |
| Invalid Kafka message                 | Skipped; offset committed                                 |
| DB insert fails                       | Offset not committed; Kafka redelivers                    |
| Duplicate `logId`                     | `ingestion_duplicates_skipped_total`                      |
| Successful log, NULL `error_message`  | Stored as SQL NULL; API scans into nullable field         |


**Not implemented (acceptable for assignment):** DLQ replay worker, distributed tracing, auth, Gemini native token streaming.

## Observability

- **Metrics:** `http_requests_total`, `llm_requests_total`, `llm_request_duration_seconds`, `kafka_messages_consumed_total`, `ingestion_records_stored_total`, publish/DLQ/duplicate counters.
- **Prometheus** scrapes `backend:8080` and `ingestion-service:8081` every 15s.
- **Grafana** dashboard: HTTP rate, LLM latency p95, errors, Kafka throughput.

**Prometheus empty `rate()` results:** Usually wrong evaluation time (past instant with no samples in the `[1m]` window) or no recent HTTP traffic. Query at **now** or use Graph over **Last 15 minutes** after using the app.

## Scaling considerations

- Horizontally scale `chat-service` and `ingestion-service`.
- Kafka buffers ingest spikes; consumer group allows multiple ingestion replicas (same `log_id` idempotency required).
- Postgres → managed DB + read replica for analytics.
- Prometheus/Grafana → long-term storage (Thanos/Mimir) if needed.

## Database schema (summary)


| Table            | Purpose                                        |
| ---------------- | ---------------------------------------------- |
| `conversations`  | Session-scoped threads; `active` / `cancelled` |
| `chat_messages`  | Full message history for context + UI          |
| `inference_logs` | Per-call metadata; unique `log_id`             |


Tradeoff: log previews are not full prompts - by design for size and privacy.