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

export async function readWorkspaceActivity(
  workspaceId: string,
  cursor: string,
  signal: AbortSignal,
): Promise<WorkspaceActivityPage> {
  const query = new URLSearchParams({ view: "recent" });
  if (cursor) query.set("cursor", cursor);
  const page = await fetchJson<WorkspaceActivityPage>(
    `/api/v1/office/workspaces/${encodeURIComponent(workspaceId)}/activity?${query}`,
    { init: { signal } },
  );
  if (!Array.isArray(page?.events) || typeof page.next_cursor !== "string") {
    // i18n-exempt: transport diagnostic; rendered copy is localized.
    throw new Error("Unsupported workspace activity projection");
  }
  return page;
}
