import { useMemo, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import type { WorkloadRunObservation } from "@/lib/types/background-work";

/** Bounds the output one paused view collects beyond the store's window. */
const MAX_HELD_OUTPUT = 1024 * 1024;

type OutputView = {
  /** Session, workload and run the text belongs to. */
  key: string;
  text: string;
  /** Code units of this generation that precede `text`. */
  start: number;
  generation: number | undefined;
  truncated: boolean;
};

type ClearAnchor = {
  key: string;
  generation: number | undefined;
  end: number;
};

/**
 * Extends paused output with the live text that follows it. Returns `held`
 * itself when nothing can be added, so a render-time update settles.
 */
function extendHeldOutput(held: OutputView | null, live: OutputView): OutputView {
  if (held?.key !== live.key) return live;
  const sameGeneration = held.generation === live.generation;
  if (!held.text) {
    const unchanged = sameGeneration && !live.text && held.start === live.start;
    return unchanged ? held : live;
  }
  if (held.text.length >= MAX_HELD_OUTPUT) return held;
  if (!sameGeneration && !live.text.startsWith(held.text)) return held;
  const start = sameGeneration ? held.start : live.start;
  const nextIndex = start + held.text.length - live.start;
  // Output between the held text and the live window was already evicted.
  if (nextIndex < 0) return held;
  if (sameGeneration && nextIndex >= live.text.length) return held;
  return {
    ...held,
    start,
    generation: live.generation,
    text: (held.text + live.text.slice(nextIndex)).slice(0, MAX_HELD_OUTPUT),
  };
}

function isBehind(view: OutputView, live: OutputView): boolean {
  if (view.generation !== live.generation) return true;
  return view.start + view.text.length < live.start + live.text.length;
}

function filterLines(text: string, search: string): string {
  if (!search.trim()) return text;
  const query = search.toLowerCase();
  return text
    .split("\n")
    .filter((line) => line.toLowerCase().includes(query))
    .join("\n");
}

/**
 * Selects the output one detail view shows. The store's window drops its start
 * as output arrives, so a paused view keeps its own text and only appends.
 */
export function useClearedOutput(
  sessionId: string,
  workload: WorkloadRunObservation,
  search: string,
  paused: boolean,
) {
  const outputWindow = useAppStore(
    (state) => state.backgroundWork?.outputWindowsBySessionId?.[sessionId]?.[workload.work_id],
  );
  const [clearAnchor, setClearAnchor] = useState<ClearAnchor | null>(null);
  const [held, setHeld] = useState<OutputView | null>(null);

  const key = JSON.stringify([sessionId, workload.work_id, workload.run_id]);
  const output = workload.output || "";
  const evicted = outputWindow?.evicted ?? 0;
  const generation = outputWindow?.generation;
  const anchored = clearAnchor?.key === key && clearAnchor.generation === generation;
  const cleared = anchored ? Math.max(0, Math.min(output.length, clearAnchor.end - evicted)) : 0;
  const live: OutputView = {
    key,
    text: output.slice(cleared),
    start: evicted + cleared,
    generation,
    truncated: Boolean(workload.output_truncated),
  };

  const nextHeld = paused ? extendHeldOutput(held, live) : null;
  if (nextHeld !== held) setHeld(nextHeld);
  const view = nextHeld ?? live;
  const displayOutput = useMemo(() => filterLines(view.text, search), [view.text, search]);

  const clear = () => {
    setHeld(null);
    setClearAnchor({ key, generation, end: evicted + output.length });
  };
  return {
    displayOutput,
    truncated: view.truncated,
    newerOutputHidden: isBehind(view, live),
    clear,
  };
}
