import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { formatNumber } from "@/lib/i18n/formats";
import { toneSurfaceClass } from "./control-status-pill";
import type { WorkspaceFigures } from "./control-signals";
import type { ControlSignals } from "./use-control-signals";

export const ATTENTION_ANCHOR = "control-attention";

/** One sentence that says what state the visible workspaces are in. */
export function ControlStatusStrip({ signals }: { signals: ControlSignals }) {
  const { t } = useTranslation();
  const attention = signals.attention.length;
  let tone: "delayed" | "running" | "idle" = "running";
  let text = t("sidebar:controlSummary.strip.clear");
  if (signals.loading) {
    tone = "idle";
    text = t("common:loading");
  } else if (attention > 0) {
    tone = "delayed";
    text = t("sidebar:controlSummary.strip.attention", { count: attention });
  } else if (signals.total.inProgress > 0 && signals.total.running === 0) {
    tone = "idle";
    text = t("sidebar:controlSummary.strip.waiting");
  }
  return (
    <div
      role="status"
      className={cn(
        "flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg border px-4 py-3 text-sm",
        toneSurfaceClass(tone),
      )}
      data-testid="control-status-strip"
      data-tone={tone}
    >
      <p className="min-w-0 flex-1">{text}</p>
      {!signals.loading && !signals.complete && (
        <p className="w-full text-xs">{t("sidebar:controlSummary.strip.partial")}</p>
      )}
      {!signals.loading && attention > 0 && (
        <a className="text-sm underline underline-offset-4" href={`#${ATTENTION_ANCHOR}`}>
          {t("sidebar:controlSummary.strip.openAttention")}
        </a>
      )}
    </div>
  );
}

function Kpi({
  label,
  value,
  delayed,
  note,
}: {
  label: string;
  value: number;
  delayed?: boolean;
  note?: ReactNode;
}) {
  return (
    <section className="grid content-start gap-1 rounded-lg border p-3" data-testid="control-kpi">
      <h3 className="text-xs text-muted-foreground">{label}</h3>
      <p className={cn("text-2xl font-semibold tabular-nums", delayed && "text-warning")}>
        {formatNumber(value)}
      </p>
      {note ? (
        <p className="truncate text-xs text-muted-foreground" title={String(note)}>
          {note}
        </p>
      ) : null}
    </section>
  );
}

/** "AIWS 2 · MPM 1": the workspaces that carry a figure, largest first. */
function breakdown(
  signals: ControlSignals,
  names: Record<string, string>,
  key: keyof WorkspaceFigures,
): string {
  return Object.entries(signals.figures)
    .filter(([, figures]) => (figures?.[key] ?? 0) > 0)
    .sort(([, a], [, b]) => (b?.[key] ?? 0) - (a?.[key] ?? 0))
    .slice(0, 3)
    .map(([id, figures]) => `${names[id] ?? id} ${formatNumber(figures?.[key] ?? 0)}`)
    .join(" · ");
}

/** The recorded figures summed over the readable workspaces. */
export function ControlKpis({
  signals,
  names,
}: {
  signals: ControlSignals;
  names: Record<string, string>;
}) {
  const { t } = useTranslation();
  const { total } = signals;
  return (
    <div
      className="grid gap-3 [grid-template-columns:repeat(auto-fit,minmax(10rem,1fr))]"
      data-testid="control-kpis"
    >
      <Kpi
        label={t("sidebar:controlSummary.kpi.running")}
        value={total.running}
        note={breakdown(signals, names, "running")}
      />
      <Kpi label={t("sidebar:controlSummary.kpi.inProgress")} value={total.inProgress} />
      <Kpi label={t("sidebar:controlSummary.kpi.waitingInput")} value={total.waitingInput} />
      <Kpi
        label={t("sidebar:controlSummary.kpi.queued")}
        value={total.queued}
        delayed={total.queued > 0}
        note={breakdown(signals, names, "queued")}
      />
      <Kpi
        label={t("sidebar:controlSummary.kpi.completed")}
        value={total.completed24h}
        note={breakdown(signals, names, "completed24h")}
      />
      <Kpi
        label={t("sidebar:controlSummary.kpi.moves")}
        value={total.moves24h}
        note={breakdown(signals, names, "moves24h")}
      />
    </div>
  );
}
