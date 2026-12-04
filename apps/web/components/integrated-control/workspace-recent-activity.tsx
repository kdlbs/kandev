import { useEffect, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import {
  readWorkspaceActivity,
  type WorkspaceActivityEvent,
} from "@/lib/api/domains/workspace-activity-api";
import { formatDateTime } from "@/lib/i18n/formats";
import { linkToTask } from "@/lib/links";

type Workspace = { id: string; name: string };

export function WorkspaceRecentActivity({
  workspaces,
  revision,
}: {
  workspaces: Workspace[];
  revision: number;
}) {
  const { t } = useTranslation();
  const titleId = useId();
  const [selected, setSelected] = useState("");
  const workspaceId =
    workspaces.find((workspace) => workspace.id === selected)?.id ?? workspaces[0]?.id;
  if (!workspaceId) return null;
  return (
    <section aria-labelledby={titleId} className="space-y-2 rounded-md border p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id={titleId} className="font-medium">
          {t("sidebar:workspaceActivity.title")}
        </h2>
        <label className="flex items-center gap-2 text-sm">
          {t("sidebar:workspaceActivity.workspace")}
          <select
            className="max-w-44 rounded border bg-background px-2 py-1"
            value={workspaceId}
            onChange={(event) => setSelected(event.target.value)}
          >
            {workspaces.map((workspace) => (
              <option key={workspace.id} value={workspace.id}>
                {workspace.name}
              </option>
            ))}
          </select>
        </label>
      </div>
      <ActivityList key={`${workspaceId}:${revision}`} workspaceId={workspaceId} />
    </section>
  );
}

function useActivityPages(workspaceId: string) {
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

function ActivityList({ workspaceId }: { workspaceId: string }) {
  const { t } = useTranslation();
  const { events, next, status, read, retry } = useActivityPages(workspaceId);
  return (
    <>
      {events.length > 0 && (
        <ul className="divide-y">
          {events.map((event) => (
            <ActivityRow key={event.id} event={event} />
          ))}
        </ul>
      )}
      {status === "loading" && <p role="status">{t("common:loading")}</p>}
      {status === "ready" && events.length === 0 && (
        <p role="status">{t("sidebar:workspaceActivity.empty")}</p>
      )}
      {status === "failed" && (
        <div className="flex items-center gap-2" role="status">
          <p>{t("sidebar:workspaceActivity.error")}</p>
          <Button variant="ghost" onClick={retry}>
            {t("sidebar:integratedControl.refresh")}
          </Button>
        </div>
      )}
      {status === "ready" && next && (
        <Button variant="outline" onClick={() => read(next)}>
          {t("sidebar:workspaceActivity.more")}
        </Button>
      )}
    </>
  );
}

function ActivityRow({ event }: { event: WorkspaceActivityEvent }) {
  const { t } = useTranslation();
  const kind = t(`sidebar:workspaceActivity.kind.${event.kind}`);
  const label = event.title || kind;
  return (
    <li className="flex flex-wrap items-baseline justify-between gap-x-3 py-2 text-sm">
      <span className="min-w-0 break-words">
        {event.task_id ? (
          <Link
            className="underline-offset-4 hover:underline"
            href={linkToTask(event.task_id, { sessionId: event.session_id })}
          >
            {label}
          </Link>
        ) : (
          label
        )}
        {event.title && <span className="ml-2 text-muted-foreground">{kind}</span>}
      </span>
      <time className="text-xs text-muted-foreground" dateTime={event.occurred_at}>
        {formatDateTime(event.occurred_at)}
      </time>
    </li>
  );
}
