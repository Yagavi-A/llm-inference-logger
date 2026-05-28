"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { listInferenceLogs, type InferenceLogRecord } from "@/lib/api";
import { ACTIVE_CONVERSATION_KEY } from "@/lib/ids";

const SESSION_KEY = "llm_logger_session_id";

export default function LogsPage() {
  const [sessionId, setSessionId] = useState("");
  const [conversationId, setConversationId] = useState("");
  const [logs, setLogs] = useState<InferenceLogRecord[]>([]);
  const [status, setStatus] = useState("Loading...");

  async function load(currentSession: string, convFilter: string) {
    setStatus("Loading...");
    try {
      const data = await listInferenceLogs({
        sessionId: currentSession || undefined,
        conversationId: convFilter || undefined,
        limit: 100,
      });
      setLogs(data.logs ?? []);
      setStatus(data.logs?.length ? "" : "No inference logs found yet. Send a chat message first.");
    } catch (err) {
      setStatus(err instanceof Error ? err.message : "Failed to load logs");
    }
  }

  useEffect(() => {
    const sid = localStorage.getItem(SESSION_KEY) ?? "";
    const activeConv = localStorage.getItem(ACTIVE_CONVERSATION_KEY) ?? "";
    setSessionId(sid);
    setConversationId(activeConv);
    load(sid, activeConv);
  }, []);

  return (
    <main className="logsPage">
      <h1>Inference Logs</h1>
      <p style={{ color: "#9aacd3" }}>
        Structured metadata from every model call (ingested via Kafka into PostgreSQL).
        Copy a conversation ID from the{" "}
        <Link href="/" style={{ color: "#6ba3ff" }}>
          Chat
        </Link>{" "}
        sidebar or header to filter.
      </p>

      <div className="composer" style={{ margin: "16px 0", maxWidth: 1100, gridTemplateColumns: "1fr 1fr auto auto" }}>
        <input
          placeholder="Session ID (optional)"
          value={sessionId}
          onChange={(e) => setSessionId(e.target.value)}
        />
        <input
          placeholder="Conversation ID (optional)"
          value={conversationId}
          onChange={(e) => setConversationId(e.target.value)}
        />
        <button
          className="secondaryBtn"
          type="button"
          onClick={() => {
            const active = localStorage.getItem(ACTIVE_CONVERSATION_KEY) ?? "";
            setConversationId(active);
            load(sessionId, active);
          }}
        >
          Use active chat
        </button>
        <button className="primaryBtn" type="button" onClick={() => load(sessionId, conversationId)}>
          Refresh
        </button>
      </div>

      {status && <p className="status">{status}</p>}

      <div className="logsTableWrap">
        <table className="logsTable">
          <thead>
            <tr>
              <th>Time</th>
              <th>Conversation ID</th>
              <th>Provider</th>
              <th>Model</th>
              <th>Status</th>
              <th>Latency</th>
              <th>Tokens</th>
              <th>Input preview</th>
              <th>Output preview</th>
            </tr>
          </thead>
          <tbody>
            {logs.map((log) => (
              <tr key={log.id}>
                <td>{new Date(log.createdAt).toLocaleString()}</td>
                <td>
                  <span className="monoId" title={log.conversationId}>
                    {log.conversationId}
                  </span>
                </td>
                <td>{log.provider}</td>
                <td>{log.model}</td>
                <td className={log.status === "success" ? "statusSuccess" : "statusError"}>
                  {log.status}
                </td>
                <td>{log.latencyMs}ms</td>
                <td>{log.totalTokens ?? "—"}</td>
                <td>{log.inputPreview}</td>
                <td>{log.outputPreview || log.errorMessage || "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </main>
  );
}
