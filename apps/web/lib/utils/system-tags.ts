import type { Message } from "@/lib/types/http";

/**
 * Strip internal `<kandev-system>...</kandev-system>` blocks from a message
 * body. These wrap context the backend injects but never wants surfaced to the
 * user (e.g. ambient task IDs, MCP session info). Used by the chat message
 * renderer and the queued-message preview so both consistently hide them.
 */
export function stripSystemTags(text: string): string {
  return text.replace(/<kandev-system>[\s\S]*?<\/kandev-system>/g, "").trim();
}

// Voice matches replies against the full stored prompt. Only remove the
// plugin-generated suffix from the copy used by chat and its actions.
const voiceRequestSuffix =
  /\n\n\[voice request [0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\]\s*$/;

export function stripVoiceRequest(content: string, source: unknown): string {
  return source === "plugin:kandev-plugin-voice"
    ? content.replace(voiceRequestSuffix, "")
    : content;
}

export function visiblePrompt(message: Message): Message {
  if (message.author_type !== "user") return message;
  const content = stripVoiceRequest(message.content, message.metadata?.source);
  return content === message.content ? message : { ...message, content };
}
