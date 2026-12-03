import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { formatDateTime } from "@/lib/i18n/formats";
import { useNativeHistory } from "@/hooks/domains/coordinator/use-control-native";
import { useIntegratedControl } from "./integrated-control-provider";
import { ControlReadState } from "./control-read-state";
import { ControlFilterChips } from "./control-filter-chips";
import { ControlHistoryEventRow, ControlStepMoveRunRow, eventLabel } from "./control-history-row";
import {
  historyItems,
  mergeHistories,
  repeatedMoves,
  type ControlEvent,
} from "./control-step-moves";

const EVENT_DISPLAY_LIMIT = 50;
/** Routine office records that say nothing happened; listed only on request. */
const QUIET_KINDS = ["run_idle_skipped"];

/** The recorded last 24 hours of the visible workspaces, newest first. */
export function ControlHistory({ workspaceId }: { workspaceId?: string }) {
  const { t } = useTranslation();
  const control = useIntegratedControl();
  const workspaces = (control?.data?.workspaces ?? []).filter(
    (w) => !workspaceId || w.id === workspaceId,
  );
  const names = Object.fromEntries(workspaces.map((w) => [w.id, w.name]));
  const result = useNativeHistory(
    workspaces.map((w) => w.id),
    control?.data,
  );
  const events = useMemo(
    () => mergeHistories((result.data ?? []).map((row) => row.data)),
    [result.data],
  );
  return (
    <section
      className="space-y-3"
      data-testid="control-history"
      aria-busy={result.status === "loading" || Boolean(result.refreshing)}
    >
      {(result.status !== "ready" || result.stale) && <ControlReadState {...result} />}
      {result.data?.some((w) => Boolean(w.data)) && (
        <ControlHistoryList events={events} workspaceNames={names} />
      )}
      {result.data
        ?.filter((w) => w.status !== "ready")
        .map((w) => (
          <div key={w.id} className="flex items-center text-xs text-muted-foreground">
            <span>{names[w.id]}</span>
            <ControlReadState {...w} />
          </div>
        ))}
      <details className="text-xs text-muted-foreground" data-testid="control-history-coverage">
        <summary className="min-h-7 cursor-pointer [@media(pointer:coarse)]:min-h-11">
          {t("sidebar:controlHistory.sourceCoverage")}
        </summary>
        <p className="mt-1">{t("sidebar:controlHistory.coverageNote")}</p>
        {result.data?.map((w) =>
          w.data ? (
            <div key={w.id} className="mt-2">
              <p>
                {names[w.id]} · {formatDateTime(w.data.generated_at)}
                {w.data.truncated && ` · ${t("sidebar:controlHistory.truncated")}`}
              </p>
              <dl className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-0.5">
                {Object.entries(w.data.sources).map(([name, s]) => (
                  <div key={name} className="contents">
                    <dt className="break-words">{name}</dt>
                    <dd className="tabular-nums">
                      {s.state === "known"
                        ? `${s.returned}/${s.total ?? t("common:unknown")}`
                        : t("common:unknown")}
                      {s.truncated && ` · ${t("sidebar:controlHistory.truncated")}`}
                    </dd>
                  </div>
                ))}
              </dl>
            </div>
          ) : null,
        )}
      </details>
    </section>
  );
}

type EventFilter = string;

/** Counts each kind that arrived; "all" counts what the unfiltered list shows. */
function countKinds(events: ControlEvent[], listed: number) {
  const counts = new Map<string, number>();
  for (const event of events) counts.set(event.kind, (counts.get(event.kind) ?? 0) + 1);
  return [
    { kind: "all", count: listed },
    ...[...counts.entries()].map(([kind, count]) => ({ kind, count })),
  ];
}

/**
 * One row per event: when, what kind, what it was about. Chips count each kind
 * and filter the list; a task's consecutive step moves fold into one row, and
 * routine office runs stay out until a reader asks for them.
 */
export function ControlHistoryList({
  events,
  workspaceNames,
}: {
  events: ControlEvent[];
  workspaceNames: Record<string, string>;
}) {
  const { t } = useTranslation();
  const [kind, setKind] = useState<EventFilter>("all");
  const [showQuiet, setShowQuiet] = useState(false);
  const [showAll, setShowAll] = useState(false);
  const quiet = events.filter((event) => QUIET_KINDS.includes(event.kind)).length;
  const listed = useMemo(
    () =>
      showQuiet || kind !== "all" ? events : events.filter((e) => !QUIET_KINDS.includes(e.kind)),
    [events, showQuiet, kind],
  );
  const items = useMemo(
    () => historyItems(kind === "all" ? listed : listed.filter((event) => event.kind === kind)),
    [listed, kind],
  );
  const repeating = useMemo(() => new Set(repeatedMoves(events).keys()), [events]);
  const visible = showAll ? items : items.slice(0, EVENT_DISPLAY_LIMIT);
  return (
    <div className="rounded-lg border" data-testid="control-history-list">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
        <h2 className="text-sm font-semibold">{t("sidebar:controlHistory.title")}</h2>
        <ControlFilterChips
          chips={countKinds(events, listed.length).map(({ kind: value, count }) => ({
            value,
            count,
            label: eventLabel(t, value),
          }))}
          selected={kind}
          onSelect={setKind}
          testId="control-history-kind"
        />
      </div>
      <div className="flex flex-wrap items-center gap-3 border-b px-4 py-2 text-xs text-muted-foreground">
        <span data-testid="control-history-count">
          {t("sidebar:controlHistory.showingOf", { shown: visible.length, total: items.length })}
        </span>
        {kind === "all" && quiet > 0 && (
          <button
            type="button"
            aria-pressed={showQuiet}
            onClick={() => setShowQuiet((value) => !value)}
            className="min-h-7 cursor-pointer rounded-full border px-2.5 [@media(pointer:coarse)]:min-h-11"
            data-testid="control-history-quiet"
          >
            {t(
              showQuiet
                ? "sidebar:controlHistory.hideRoutine"
                : "sidebar:controlHistory.showRoutine",
              { routine: quiet },
            )}
          </button>
        )}
      </div>
      {visible.length === 0 ? (
        <p className="px-4 py-6 text-center text-sm text-muted-foreground">
          {t("sidebar:controlHistory.empty")}
        </p>
      ) : (
        <div className="divide-y">
          {visible.map((item) =>
            item.type === "moves" ? (
              <ControlStepMoveRunRow
                key={`moves:${item.taskId}:${item.end}`}
                item={item}
                workspaceNames={workspaceNames}
                repeating={repeating.has(item.taskId)}
              />
            ) : (
              <ControlHistoryEventRow
                key={`${item.event.workspace_id}:${item.event.id}`}
                event={item.event}
                workspaceNames={workspaceNames}
              />
            ),
          )}
        </div>
      )}
      {!showAll && items.length > EVENT_DISPLAY_LIMIT && (
        <Button
          variant="link"
          className="cursor-pointer [@media(pointer:coarse)]:min-h-11"
          onClick={() => setShowAll(true)}
          data-testid="control-history-show-all"
        >
          {t("sidebar:controlHistory.showAll")}
        </Button>
      )}
    </div>
  );
}
