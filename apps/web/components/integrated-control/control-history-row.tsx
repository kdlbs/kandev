import type { TFunction } from "i18next";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { linkToTask } from "@/lib/links";
import { cn } from "@/lib/utils";
import { occurredTime, relativeTime, sessionStateLabel } from "./control-format";
import { ControlStatusPill, toneSurfaceClass, type ControlTone } from "./control-status-pill";
import { STEP_MOVE_KIND, type ControlEvent, type HistoryItem } from "./control-step-moves";

const EVENT_LABEL_KEYS: Record<string, string> = {
  task_created: "sidebar:controlHistory.kind.taskCreated",
  task_moved: "sidebar:controlHistory.kind.taskMoved",
  task_completed: "sidebar:controlHistory.kind.taskCompleted",
  session_started: "sidebar:controlHistory.kind.sessionStarted",
  session_finished: "sidebar:controlHistory.kind.sessionFinished",
  automation_run_created: "sidebar:controlHistory.kind.automationRun",
  run_idle_skipped: "sidebar:controlHistory.kind.runIdleSkipped",
  run_cancelled_stale: "sidebar:controlHistory.kind.runCancelledStale",
};

/** A kind's label; an office activity action without wording keeps its own code. */
export function eventLabel(t: TFunction, kind: string) {
  if (kind === "all") return t("office:all");
  const key = EVENT_LABEL_KEYS[kind];
  return key ? t(key) : kind;
}

function eventTone(event: ControlEvent): ControlTone {
  if (event.kind === "task_completed") return "running";
  if (event.kind === "session_finished" && event.state === "FAILED") return "error";
  if (event.kind === "task_created" || event.kind === "session_started") return "info";
  return "idle";
}

/**
 * What a row is about when the record carries no title: an office run reads as
 * an automatic office run, anything else by its kind. A raw id is never the
 * subject a reader is shown.
 */
function eventSubject(t: TFunction, event: ControlEvent): string {
  if (event.title) return event.title;
  if (event.kind.startsWith("run_")) return t("sidebar:controlHistory.officeRun");
  return eventLabel(t, event.kind);
}

function eventState(t: TFunction, event: ControlEvent): string {
  if (!event.state) return "";
  return event.kind === "session_finished" ? sessionStateLabel(t, event.state) : event.state;
}

const ROW_CLASS =
  "flex flex-wrap items-center gap-3 px-4 py-2 text-sm [@media(pointer:coarse)]:min-h-11";

function EventTime({ at }: { at: string }) {
  return (
    <span
      className="shrink-0 whitespace-nowrap text-xs tabular-nums text-muted-foreground"
      title={relativeTime(at)}
      data-testid="control-history-time"
    >
      {occurredTime(at)}
    </span>
  );
}

function KindBadge({ label, tone }: { label: string; tone: ControlTone }) {
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center rounded border px-1.5 py-0.5 text-[11px] font-medium",
        toneSurfaceClass(tone),
      )}
    >
      {label}
    </span>
  );
}

export function ControlHistoryEventRow({
  event,
  workspaceNames,
}: {
  event: ControlEvent;
  workspaceNames: Record<string, string>;
}) {
  const { t } = useTranslation();
  const state = eventState(t, event);
  const content = (
    <>
      <EventTime at={event.occurred_at} />
      <KindBadge label={eventLabel(t, event.kind)} tone={eventTone(event)} />
      <span className="min-w-0 flex-1 truncate">
        <span className="mr-1.5 text-xs text-muted-foreground">
          {workspaceNames[event.workspace_id]}
        </span>
        {eventSubject(t, event)}
        {state && <span className="ml-1.5 text-xs text-muted-foreground">{state}</span>}
      </span>
    </>
  );
  return event.task_id ? (
    <Link
      href={linkToTask(
        event.task_id,
        event.session_id ? { sessionId: event.session_id } : undefined,
      )}
      className={`${ROW_CLASS} cursor-pointer hover:bg-muted/50`}
      data-testid="control-history-event"
      data-kind={event.kind}
    >
      {content}
    </Link>
  ) : (
    <div className={ROW_CLASS} data-testid="control-history-event" data-kind={event.kind}>
      {content}
    </div>
  );
}

/** A task's consecutive step moves as one line, expandable to each move. */
export function ControlStepMoveRunRow({
  item,
  workspaceNames,
  repeating,
}: {
  item: Extract<HistoryItem, { type: "moves" }>;
  workspaceNames: Record<string, string>;
  /** The task crossed the repeat rule somewhere in the window. */
  repeating: boolean;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const newest = item.events[0];
  return (
    <div data-testid="control-history-move-run">
      <div className={ROW_CLASS}>
        <EventTime at={item.end} />
        {repeating ? (
          <ControlStatusPill state="repeat" />
        ) : (
          <KindBadge label={eventLabel(t, STEP_MOVE_KIND)} tone="idle" />
        )}
        <span className="min-w-0 flex-1 truncate">
          <span className="mr-1.5 text-xs text-muted-foreground">
            {workspaceNames[newest.workspace_id]}
          </span>
          <Link className="underline-offset-4 hover:underline" href={linkToTask(item.taskId)}>
            {newest.title || t("common:unknown")}
          </Link>
          <span className="ml-1.5 text-muted-foreground">
            {t("sidebar:controlHistory.moveRun", {
              moves: item.events.length,
              start: occurredTime(item.start),
              end: occurredTime(item.end),
            })}
          </span>
        </span>
        <button
          type="button"
          className="min-h-7 cursor-pointer text-xs text-primary [@media(pointer:coarse)]:min-h-11"
          aria-expanded={open}
          onClick={() => setOpen((value) => !value)}
        >
          {t(open ? "sidebar:controlHistory.hideMoves" : "sidebar:controlHistory.showMoves")}
        </button>
      </div>
      {open && (
        <ul className="flex flex-wrap gap-x-3 gap-y-1 px-4 pb-2 pl-16 font-mono text-xs text-muted-foreground">
          {item.events.map((event) => (
            <li key={event.id}>{occurredTime(event.occurred_at)}</li>
          ))}
        </ul>
      )}
    </div>
  );
}
