import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import type { AttentionKind } from "./control-attention";
import type { TaskSignal } from "./control-signals";

export type PillState = TaskSignal | AttentionKind;
export type ControlTone = "error" | "delayed" | "running" | "info" | "idle";

/** Literal classes on the theme's semantic tokens, whole so Tailwind can see them. */
const TONE_SURFACE: Record<ControlTone, string> = {
  error: "border-destructive/40 bg-destructive/10 text-destructive",
  delayed: "border-warning/40 bg-warning/10 text-warning",
  running: "border-success/40 bg-success/10 text-success",
  info: "border-info/40 bg-info/10 text-info",
  idle: "border-border bg-muted text-muted-foreground",
};

export function toneSurfaceClass(tone: ControlTone): string {
  return TONE_SURFACE[tone];
}

const TONES: Record<PillState, ControlTone> = {
  repeat: "error",
  failed: "delayed",
  config: "idle",
  running: "running",
  waiting: "info",
  held: "info",
  queued: "info",
  noSession: "idle",
  other: "idle",
};

const LABEL_KEYS: Record<PillState, string> = {
  repeat: "sidebar:controlSummary.state.repeat",
  failed: "sidebar:controlSummary.state.failed",
  config: "sidebar:controlSummary.state.config",
  running: "sidebar:controlSummary.state.running",
  waiting: "sidebar:controlSummary.state.waiting",
  held: "sidebar:controlSummary.stage.held",
  queued: "sidebar:controlSummary.state.queued",
  noSession: "sidebar:controlSummary.state.noSession",
  other: "sidebar:controlSummary.state.other",
};

export function pillLabelKey(state: PillState): string {
  return LABEL_KEYS[state];
}

/** A small state chip whose color comes from the shared status tones. */
export function ControlStatusPill({ state, className }: { state: PillState; className?: string }) {
  const { t } = useTranslation();
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center whitespace-nowrap rounded border px-1.5 py-0.5 text-[11px] font-medium",
        TONE_SURFACE[TONES[state]],
        className,
      )}
      data-state={state}
    >
      {t(LABEL_KEYS[state])}
    </span>
  );
}
