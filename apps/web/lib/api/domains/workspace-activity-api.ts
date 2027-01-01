import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";
import { fetchJson } from "../client";

export type WorkspaceActivityEvent = {
  id: string;
  kind: string;
  task_id?: string;
  session_id?: string;
  title?: string;
  occurred_at: string;
};

type WorkspaceActivityPage = { events: WorkspaceActivityEvent[]; next_cursor: string };

function isActivityEvent(value: unknown): value is WorkspaceActivityEvent {
  if (!value || typeof value !== "object") return false;
  const event = value as Record<string, unknown>;
  return (
    typeof event.id === "string" &&
    event.id.length > 0 &&
    typeof event.kind === "string" &&
    typeof event.occurred_at === "string" &&
    parseStrictRfc3339Timestamp(event.occurred_at) !== null &&
    [event.title, event.task_id, event.session_id].every(
      (field) => field === undefined || typeof field === "string",
    )
  );
}

export async function readWorkspaceActivity(
  workspaceId: string,
  cursor: string,
  signal: AbortSignal,
): Promise<WorkspaceActivityPage> {
  const query = new URLSearchParams({ view: "recent" });
  if (cursor) query.set("cursor", cursor);
  const page = await fetchJson<WorkspaceActivityPage>(
    `/api/v1/office/workspaces/${encodeURIComponent(workspaceId)}/activity?${query}`,
    { cache: "no-store", init: { signal } },
  );
  if (
    !Array.isArray(page?.events) ||
    !page.events.every(isActivityEvent) ||
    typeof page.next_cursor !== "string"
  ) {
    // i18n-exempt: transport diagnostic; rendered copy is localized.
    throw new Error("Unsupported workspace activity projection");
  }
  return page;
}
