import { useEffect, useState } from "react";
import {
  readWorkspaceActivity,
  type WorkspaceActivityEvent,
} from "@/lib/api/domains/workspace-activity-api";

export function useActivityPages(workspaceId: string) {
  const [events, setEvents] = useState<WorkspaceActivityEvent[]>([]);
  const [request, setRequest] = useState({ cursor: "" });
  const [next, setNext] = useState("");
  const [status, setStatus] = useState<"loading" | "ready" | "failed">("loading");

  useEffect(() => {
    const controller = new AbortController();
    void readWorkspaceActivity(workspaceId, request.cursor, controller.signal).then(
      (page) => {
        if (controller.signal.aborted) return;
        setEvents((previous) => (request.cursor ? [...previous, ...page.events] : page.events));
        setNext(page.next_cursor);
        setStatus("ready");
      },
      () => {
        if (!controller.signal.aborted) setStatus("failed");
      },
    );
    return () => controller.abort();
  }, [workspaceId, request]);

  function read(cursor: string) {
    setStatus("loading");
    setRequest({ cursor });
  }

  return { events, status, next, read, retry: () => read(request.cursor) };
}
