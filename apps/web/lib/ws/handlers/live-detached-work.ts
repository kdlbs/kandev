type MessageMetadata = Record<string, unknown> | undefined;

export type BackgroundWorkMessage = {
  metadata?: unknown;
};

function metadataRecord(message: BackgroundWorkMessage): MessageMetadata {
  const metadata = message.metadata;
  if (!metadata || typeof metadata !== "object") return undefined;
  return metadata as Record<string, unknown>;
}

/**
 * Reports whether a tool message is an active detached background card whose
 * outcome must remain open until the provider settles it. Unknown ownership and
 * ended background work no longer claim liveness.
 */
export function hasActiveDetachedBackgroundWork(metadata: MessageMetadata): boolean {
  if (metadata?.status === "unknown") return false;
  const normalized = metadata?.normalized;
  if (!normalized || typeof normalized !== "object") return false;
  const backgroundWork = (normalized as { background_work?: unknown }).background_work;
  if (!backgroundWork || typeof backgroundWork !== "object") return false;
  const work = backgroundWork as { detached?: unknown; ended?: unknown };
  return work.detached === true && work.ended !== true;
}

export function activeDetachedBackgroundCardIds(
  messages: Iterable<BackgroundWorkMessage>,
): Set<string> {
  const ids = new Set<string>();
  for (const message of messages) {
    const metadata = metadataRecord(message);
    if (!hasActiveDetachedBackgroundWork(metadata)) continue;
    const toolCallId = metadata?.tool_call_id;
    if (typeof toolCallId === "string" && toolCallId) ids.add(toolCallId);
  }
  return ids;
}

/**
 * Checks whether a running child tool's direct parent is a live detached card.
 * Messages from the store are evaluated first, then same-session same-frame
 * incoming updates in arrival order, so a queued parent completion or unknown
 * retirement wins.
 */
export function isLiveDetachedChildTool(
  metadata: MessageMetadata,
  sessionMessages: Iterable<BackgroundWorkMessage>,
  incomingMessages: Iterable<BackgroundWorkMessage> = [],
): boolean {
  const parentToolCallId = metadata?.parent_tool_call_id;
  if (typeof parentToolCallId !== "string" || !parentToolCallId) return false;
  let active = false;
  for (const message of [...sessionMessages, ...incomingMessages]) {
    const candidate = metadataRecord(message);
    if (candidate?.tool_call_id !== parentToolCallId) continue;
    active = hasActiveDetachedBackgroundWork(candidate);
  }
  return active;
}
