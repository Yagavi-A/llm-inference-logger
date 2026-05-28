export const ACTIVE_CONVERSATION_KEY = "llm_logger_active_conversation_id";

export function shortId(id: string, visible = 8) {
  if (!id) return "";
  if (id.length <= visible) return id;
  return `${id.slice(0, visible)}…`;
}
