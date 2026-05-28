"use client";

import { FormEvent, useEffect, useState } from "react";
import {
  cancelConversation,
  createConversation,
  createSession,
  getMessages,
  listConversations,
  resumeConversation,
  sendChat,
  sendChatStream,
  type ChatMessage,
  type Conversation,
} from "@/lib/api";
import { ACTIVE_CONVERSATION_KEY, shortId } from "@/lib/ids";

const SESSION_KEY = "llm_logger_session_id";

export default function HomePage() {
  const [sessionId, setSessionId] = useState("");
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [title, setTitle] = useState("No conversation selected");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState("");
  const [status, setStatus] = useState("");
  const [loading, setLoading] = useState(false);
  const [useStreaming, setUseStreaming] = useState(false);

  useEffect(() => {
    async function boot() {
      let sid = localStorage.getItem(SESSION_KEY);
      if (!sid) {
        const created = await createSession();
        sid = created.sessionId;
        localStorage.setItem(SESSION_KEY, sid);
      }
      setSessionId(sid);
      const data = await listConversations(sid);
      setConversations(data.conversations ?? []);
    }
    boot().catch((err) => setStatus(err instanceof Error ? err.message : "Boot failed"));
  }, []);

  async function refreshConversations(currentSession = sessionId) {
    if (!currentSession) return;
    const data = await listConversations(currentSession);
    setConversations(data.conversations);
  }

  async function selectConversation(conversation: Conversation) {
    try {
      setActiveId(conversation.id);
      localStorage.setItem(ACTIVE_CONVERSATION_KEY, conversation.id);
      setTitle(conversation.title);
      const data = await getMessages(conversation.id);
      setMessages(data.messages ?? []);
      setStatus("");
      await refreshConversations();
    } catch (err) {
      setStatus(err instanceof Error ? err.message : "Failed to load conversation");
    }
  }

  async function handleNewConversation() {
    if (!sessionId) return;
    try {
      const created = await createConversation(sessionId, "New conversation");
      await refreshConversations();
      await selectConversation(created);
    } catch (err) {
      setStatus(err instanceof Error ? err.message : "Failed to create conversation");
    }
  }

  async function handleSend(event: FormEvent) {
    event.preventDefault();
    if (!sessionId || !input.trim()) return;

    let conversationId = activeId;
    if (!conversationId) {
      const created = await createConversation(sessionId, "New conversation");
      conversationId = created.id;
      setActiveId(created.id);
      localStorage.setItem(ACTIVE_CONVERSATION_KEY, created.id);
      setTitle(created.title);
    }

    const userText = input.trim();
    setInput("");
    setLoading(true);
    setStatus(useStreaming ? "Streaming..." : "Thinking...");
    try {
      let latencyMs = 0;
      let totalTokens: number | undefined;
      if (useStreaming) {
        setMessages((prev) => [...prev, { role: "user", content: userText }, { role: "assistant", content: "" }]);
        const metrics = await sendChatStream(sessionId, conversationId, userText, (chunk) => {
          setMessages((prev) => {
            const copy = [...prev];
            const last = copy[copy.length - 1];
            if (last?.role === "assistant") {
              copy[copy.length - 1] = { ...last, content: last.content + chunk };
            }
            return copy;
          });
        });
        latencyMs = metrics.latencyMs;
        totalTokens = metrics.usage?.total_tokens;
      } else {
        const result = await sendChat(sessionId, conversationId, userText);
        const refreshed = await getMessages(conversationId);
        setMessages(refreshed.messages ?? []);
        latencyMs = result.metrics?.latencyMs ?? 0;
        totalTokens = result.metrics?.usage?.total_tokens;
      }
      setStatus(
        `Latency: ${latencyMs || "n/a"}ms${totalTokens ? ` • total tokens: ${totalTokens}` : ""}${useStreaming ? " • streamed" : ""}`
      );
      await refreshConversations();
    } catch (err) {
      const msg = err instanceof Error ? err.message : "Request failed";
      if (useStreaming && /not supported|feature not/i.test(msg)) {
        setUseStreaming(false);
        setStatus("Streaming unavailable for this provider. Streaming has been turned off; please send again.");
        setInput(userText);
        return;
      }
      setStatus(msg);
    } finally {
      setLoading(false);
    }
  }

  async function handleCancel() {
    if (!activeId) return;
    await cancelConversation(activeId);
    setStatus("Conversation cancelled");
    await refreshConversations();
  }

  async function handleResume() {
    if (!activeId) return;
    await resumeConversation(activeId);
    setStatus("Conversation resumed");
    await refreshConversations();
  }

  return (
    <main className="layout">
      <aside className="sidebar">
        <div className="sidebarHeader">
          <h1>Conversations</h1>
          <button className="primaryBtn" onClick={handleNewConversation}>
            + New
          </button>
        </div>
        <ul className="conversationList">
          {conversations.map((conv) => (
            <li
              key={conv.id}
              className={`conversationItem ${conv.id === activeId ? "active" : ""}`}
              onClick={() => selectConversation(conv)}
            >
              <strong>{conv.title}</strong>
              <div className="convMeta">
                <small>{conv.status}</small>
                <br />
                <span className="monoId" title={conv.id}>
                  {shortId(conv.id)}
                </span>
              </div>
            </li>
          ))}
        </ul>
      </aside>

      <section className="chatPanel">
        <header className="chatHeader">
          <div>
            <h2 style={{ margin: 0 }}>{title}</h2>
            {activeId && (
              <p className="monoId" style={{ margin: "4px 0 0" }} title={activeId}>
                Conversation ID: {activeId}
              </p>
            )}
          </div>
          <div className="actions">
            <button className="secondaryBtn" onClick={handleResume}>
              Resume
            </button>
            <button className="dangerBtn" onClick={handleCancel}>
              Cancel
            </button>
          </div>
        </header>

        <div className="messages">
          {messages.map((msg, idx) => (
            <div key={idx} className={`message ${msg.role}`}>
              {msg.content}
            </div>
          ))}
        </div>

        <label className="streamToggle">
          <input
            type="checkbox"
            checked={useStreaming}
            onChange={(e) => setUseStreaming(e.target.checked)}
          />
          Stream responses (SSE)
        </label>

        <form className="composer" onSubmit={handleSend}>
          <input
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder="Type your message..."
            disabled={loading}
          />
          <button className="primaryBtn" type="submit" disabled={loading}>
            Send
          </button>
        </form>
        <p className="status">{status}</p>
      </section>
    </main>
  );
}
