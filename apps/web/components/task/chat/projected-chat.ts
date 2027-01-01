import { useMemo } from "react";
import { useAppStore } from "@/components/state-provider";
import { useSessionMessages } from "@/hooks/domains/session/use-session-messages";
import { useSessionTimeline } from "@/hooks/domains/session/use-session-timeline";
import { buildTodoItems, type RenderItem } from "@/hooks/use-processed-messages";
import { isPassthroughSession } from "@/lib/session/is-passthrough-session";
import { placeAgentRequests } from "@/lib/subagents/agent-requests";
import type { Message } from "@/lib/types/http";
import type { SubagentRun } from "@/lib/types/subagent-run";
import type { SessionTimelineState } from "@/lib/types/session-timeline";

const EMPTY: Message[] = [];
const NO_RUNS: SubagentRun[] = [];

export function useNativeHistory(
  id: string | null,
  detailActive: boolean,
  session: Parameters<typeof isPassthroughSession>[0],
  needsMessageHistory = false,
) {
  const compact = !needsMessageHistory && !isPassthroughSession(session);
  const hasRaw = useAppStore(
    (state) =>
      !!id &&
      state.messages.metaBySession[id]?.historyInitialized === true &&
      !state.messages.timelineBySession?.[id],
  );
  const candidate = !!id && compact && !hasRaw;
  const timeline = useSessionTimeline(id, candidate && detailActive);
  const active = candidate && !timeline.legacy;
  const raw = useSessionMessages(active ? null : id, { detailActive: detailActive && !active });
  if (!active) return { ...raw, timeline: undefined };
  return historyState(timeline);
}

function historyState(timeline: ReturnType<typeof useSessionTimeline>) {
  const { data, error, pending, retryHistory } = timeline;
  const loading = !data && !error;
  const refreshing = !!data && pending;
  const ready = loading ? ("loading" as const) : ("ready" as const);
  return {
    timeline: data,
    messages: data?.messages ?? EMPTY,
    isLoading: loading,
    isInitialMessagesLoading: loading,
    // Until a window arrives, a failed read must not count as a placed transcript.
    historyRefreshPending: !data || refreshing,
    cachedHistoryRefreshPending: refreshing,
    historyInitialized: !!data,
    hasMore: data?.has_more ?? false,
    oldestCursor: data?.before ?? null,
    historyStatus: error ? ("unavailable" as const) : ready,
    historyError: error,
    retryHistory,
  };
}

// The row that fixes an item's place: a message, or a locally grouped background tool.
function anchorId(item: RenderItem) {
  if (item.type === "message") return item.message.id;
  return item.type === "turn_group" && !item.projected ? item.messages[0]?.id : undefined;
}

// Insert each summary before the next surviving original row. Synthetic
// preparation, local warnings and footer controls retain their native owners.
export function projectChatRows(items: RenderItem[], timeline: SessionTimelineState) {
  const before = new Map<string, RenderItem[]>();
  let groups: RenderItem[] = [];
  const keys = new Set(items.map(anchorId));
  for (const row of timeline.rows) {
    if (row.type === "activity_group") {
      const coverage = timeline.timeline_coverage?.[row.turn_id];
      groups.push({
        type: "turn_group",
        id: row.id,
        turnId: row.turn_id,
        messages: [],
        projected: row,
        completeCoverage: !!(
          coverage?.contiguous &&
          coverage.start_complete &&
          coverage.end_complete
        ),
      });
    } else if (groups.length && keys.has(row.id)) {
      before.set(row.id, groups);
      groups = [];
    }
  }
  const output: RenderItem[] = [];
  for (const item of items) {
    const anchor = anchorId(item);
    if (anchor) output.push(...(before.get(anchor) ?? []));
    output.push(item);
  }
  output.push(...groups);
  return output;
}

/** The latest plan can precede the loaded window; reader facts still carry it. */
export function useReaderTodos<T>(timeline: SessionTimelineState | undefined, loaded: T) {
  const facts = useMemo(
    () => (timeline ? buildTodoItems(timeline.readerMessages) : undefined),
    [timeline],
  );
  return facts ?? loaded;
}

export function useProjectedChatRows(
  sessionId: string | null,
  items: RenderItem[],
  timeline?: SessionTimelineState,
) {
  const runs = useAppStore((state) =>
    sessionId ? state.subagents?.runsBySessionId[sessionId] : undefined,
  );
  const rows = useMemo(
    () => (timeline ? projectChatRows(items, timeline) : items),
    [items, timeline],
  );
  return useMemo(() => placeAgentRequests(rows, runs ?? NO_RUNS), [rows, runs]);
}
