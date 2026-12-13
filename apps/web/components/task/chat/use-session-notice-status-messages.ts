import { useMemo } from "react";
import { readSessionNotices, sessionNoticeMessageId } from "@/lib/session-notices";
import type { Message, TaskSession } from "@/lib/types/http";

export function useSessionNoticeStatusMessages(
  session: TaskSession | undefined,
): Message[] | undefined {
  return useMemo(() => {
    if (!session) return undefined;
    return readSessionNotices(session)?.map((notice) => ({
      id: sessionNoticeMessageId(session.id, notice.key),
      session_id: session.id,
      task_id: session.task_id,
      author_type: "agent",
      type: "status",
      created_at: notice.first_at,
      content: notice.title ?? notice.description ?? "",
      metadata: { kind: "session_notice", session_notice: notice },
    }));
  }, [session]);
}
