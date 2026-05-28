const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

export type Conversation = {
  id: string;
  sessionId: string;
  title: string;
  status: string;
  createdAt: string;
  updatedAt: string;
};

export type ChatMessage = {
  role: "user" | "assistant" | "system";
  content: string;
};

export type InferenceLogRecord = {
  id: string;
  logId: string;
  sessionId: string;
  conversationId: string;
  provider: string;
  model: string;
  requestStartedAt: string;
  requestEndedAt: string;
  latencyMs: number;
  status: string;
  promptTokens?: number;
  completionTokens?: number;
  totalTokens?: number;
  inputPreview: string;
  outputPreview: string;
  errorMessage?: string;
  createdAt: string;
};

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_URL}${path}`, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });
  let data: Record<string, unknown> = {};
  try {
    data = await res.json();
  } catch {
    throw new Error(`API returned non-JSON (${res.status}). Is the backend running at ${API_URL}?`);
  }
  if (!res.ok) {
    throw new Error((data.error as string) ?? `Request failed (${res.status})`);
  }
  return data as T;
}

export async function createSession() {
  return request<{ sessionId: string }>("/api/session", { method: "POST" });
}

export async function createConversation(sessionId: string, title: string) {
  return request<Conversation>("/api/conversations", {
    method: "POST",
    body: JSON.stringify({ sessionId, title }),
  });
}

export async function listConversations(sessionId: string) {
  return request<{ conversations: Conversation[] }>(
    `/api/conversations?sessionId=${encodeURIComponent(sessionId)}`
  );
}

export async function getMessages(conversationId: string) {
  return request<{ conversation: Conversation; messages: ChatMessage[] }>(
    `/api/conversations/${conversationId}/messages`
  );
}

export async function listInferenceLogs(params: {
  sessionId?: string;
  conversationId?: string;
  limit?: number;
}) {
  const q = new URLSearchParams();
  if (params.sessionId) q.set("sessionId", params.sessionId);
  if (params.conversationId) q.set("conversationId", params.conversationId);
  if (params.limit) q.set("limit", String(params.limit));
  return request<{ logs: InferenceLogRecord[] }>(`/api/inference-logs?${q.toString()}`);
}

export async function sendChat(sessionId: string, conversationId: string, message: string) {
  return request<{ message: ChatMessage; metrics: { latencyMs: number; usage?: { total_tokens?: number } } }>(
    `/api/conversations/${conversationId}/chat`,
    {
      method: "POST",
      body: JSON.stringify({ sessionId, message }),
    }
  );
}

export async function sendChatStream(
  sessionId: string,
  conversationId: string,
  message: string,
  onChunk: (text: string) => void
): Promise<{ latencyMs: number; usage?: { total_tokens?: number } }> {
  const res = await fetch(`${API_URL}/api/conversations/${conversationId}/chat/stream`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ sessionId, message }),
  });
  if (!res.ok || !res.body) {
    const err = await res.json().catch(() => ({}));
    throw new Error((err as { error?: string }).error ?? `Stream failed (${res.status})`);
  }

  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let metrics: { latencyMs: number; usage?: { total_tokens?: number } } = { latencyMs: 0 };

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const parts = buffer.split("\n\n");
    buffer = parts.pop() ?? "";
    for (const part of parts) {
      const line = part.trim();
      if (!line.startsWith("data: ")) continue;
      const payload = JSON.parse(line.slice(6)) as {
        type: string;
        content?: string;
        error?: string;
        metrics?: { latencyMs: number; usage?: { total_tokens?: number } };
      };
      if (payload.type === "chunk" && payload.content) {
        onChunk(payload.content);
      }
      if (payload.type === "error") {
        throw new Error(payload.error ?? "Stream error");
      }
      if (payload.type === "done" && payload.metrics) {
        metrics = payload.metrics;
      }
    }
  }
  return metrics;
}

export async function cancelConversation(conversationId: string) {
  return request<{ ok: boolean }>(`/api/conversations/${conversationId}/cancel`, { method: "POST" });
}

export async function resumeConversation(conversationId: string) {
  return request<{ ok: boolean }>(`/api/conversations/${conversationId}/resume`, { method: "POST" });
}
