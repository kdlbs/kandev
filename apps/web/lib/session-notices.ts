import type { SessionNotice, TaskSession } from "@/lib/types/http";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

const SESSION_NOTICE_MESSAGE_PREFIX = "session-notice:";
const COPILOT = "copilot-acp";

export function sessionNoticeMessageId(sessionId: string, noticeKey: string): string {
  return `${SESSION_NOTICE_MESSAGE_PREFIX}${sessionId}:${noticeKey}`;
}

export function isSessionNoticeMessageId(id: string): boolean {
  return id.startsWith(SESSION_NOTICE_MESSAGE_PREFIX);
}

export function mergeSessionNotices(
  existing: SessionNotice[] | undefined,
  incoming: SessionNotice[] | undefined,
): SessionNotice[] | undefined {
  if (!incoming?.length) return existing;
  const byKey = new Map(existing?.map((notice) => [notice.key, notice]));
  let changed = false;
  for (const notice of incoming) {
    const current = byKey.get(notice.key);
    if (current && current.revision >= notice.revision) continue;
    byKey.set(notice.key, notice);
    changed = true;
  }
  return changed ? Array.from(byKey.values()).sort(compareNoticeOrder) : existing;
}

function compareNoticeOrder(left: SessionNotice, right: SessionNotice): number {
  const leftTime = parseStrictRfc3339Timestamp(left.first_at) ?? BigInt(0);
  const rightTime = parseStrictRfc3339Timestamp(right.first_at) ?? BigInt(0);
  if (leftTime !== rightTime) return leftTime < rightTime ? -1 : 1;
  if (left.key === right.key) return 0;
  return left.key < right.key ? -1 : 1;
}

/** Project earlier session detail and WebSocket payloads onto the same row keys. */
export function readSessionNotices(session: TaskSession | undefined): SessionNotice[] | undefined {
  if (!session) return undefined;
  const legacy: SessionNotice[] = [];
  if (session.copilot_managed_plugins_warning_at) {
    legacy.push({
      key: `condition:${COPILOT}:managed_plugins`,
      agent_type: COPILOT,
      severity: "warning",
      condition: "managed_plugins",
      first_at: session.copilot_managed_plugins_warning_at,
      revision: 0,
    });
  }
  return mergeSessionNotices(session.session_notices, legacy);
}
