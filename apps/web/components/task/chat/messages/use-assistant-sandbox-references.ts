import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Message } from "@/lib/types/http";
import type { SessionTimelineState } from "@/lib/types/session-timeline";
import { readTimelinePage } from "@/lib/api/domains/session-api";
import { useOptionalAppStore, useOptionalAppStoreApi } from "@/components/state-provider";
import type { AssistantMarkdownContextValue } from "@/components/shared/assistant-markdown-context";
import {
  analyzeAssistantTurnWindow,
  hydrateAssistantTurnSandboxWindow,
  type AssistantTurnSandboxAnalysis,
} from "./assistant-sandbox-references";

const EMPTY_MESSAGES: Message[] = [];
const NO_ANALYSIS: AssistantTurnSandboxAnalysis = {
  complete: true,
  hydratable: false,
  anchorMessageId: null,
  map: new Map(),
};
const EMPTY_CONTEXT: AssistantMarkdownContextValue = {
  resolveSandboxTarget: () => null,
  pending: false,
};
const SANDBOX_MARKDOWN_DESTINATION = /\]\(\s*<?sandbox:|\[[^\]]+\]:\s*<?sandbox:|<sandbox:/i;

function hasSandboxMarkdownReference(content: string): boolean {
  return SANDBOX_MARKDOWN_DESTINATION.test(content);
}

type HydrationState = {
  key: string;
  status: "loading" | "settled" | "failed";
};

const MAX_PROJECTED_LOOKUPS = 10;

// A publication can precede the loaded timeline window. Read older projected
// pages for this reply only, without adding rows to the transcript.
function useEarlierTurnRows(
  sessionId: string,
  turnId: string | undefined,
  timeline: SessionTimelineState | undefined,
  needed: boolean,
) {
  const [result, setResult] = useState<{
    key: string;
    rows: Message[];
    complete: boolean;
  } | null>(null);
  const cursor =
    needed && turnId && timeline?.has_more && !timeline.timeline_coverage?.[turnId]?.start_complete
      ? timeline.before
      : undefined;
  const key = `${sessionId}\u0000${turnId}\u0000${cursor}`;

  useEffect(() => {
    if (!cursor) return;
    const controller = new AbortController();
    async function read() {
      const rows: Message[] = [];
      let before = cursor;
      let complete = false;
      for (let page = 0; before && page < MAX_PROJECTED_LOOKUPS; page++) {
        const window = await readTimelinePage(sessionId, { before }, controller.signal);
        for (const row of window.rows)
          if (row.type === "message" && row.turn_id === turnId) rows.push(row.message);
        const started = window.timeline_coverage?.[turnId!]?.start_complete;
        complete = Boolean(started) || !window.has_more;
        before = complete ? undefined : window.before;
      }
      setResult({ key, rows, complete });
    }
    void read().catch(() => {
      if (!controller.signal.aborted) setResult({ key, rows: [], complete: false });
    });
    return () => controller.abort();
  }, [cursor, key, sessionId, turnId]);

  const current = result?.key === key ? result : undefined;
  return {
    earlier: current?.rows,
    confirmed: current?.complete ?? false,
    reading: Boolean(cursor) && !current,
  };
}

function useReferenceMessages(
  sessionId: string,
  turnId: string | undefined,
  hasSandboxReference: boolean,
) {
  const loaded = useOptionalAppStore((state) => {
    if (!hasSandboxReference || !sessionId) return EMPTY_MESSAGES;
    return (
      state.messages?.timelineBySession?.[sessionId]?.readerMessages ??
      state.messages?.bySession?.[sessionId] ??
      EMPTY_MESSAGES
    );
  }, EMPTY_MESSAGES);
  const timeline = useOptionalAppStore(
    (s) => s.messages?.timelineBySession?.[sessionId],
    undefined,
  );
  const { earlier, confirmed, reading } = useEarlierTurnRows(
    sessionId,
    turnId,
    timeline,
    hasSandboxReference,
  );
  const messages = useMemo(
    () =>
      earlier?.length
        ? Array.from(new Map([...earlier, ...loaded].map((m) => [m.id, m])).values())
        : loaded,
    [earlier, loaded],
  );
  const raw = useOptionalAppStore((s) => s.messages?.metaBySession?.[sessionId], undefined);
  const turnComplete =
    confirmed || Boolean(turnId && timeline?.timeline_coverage?.[turnId]?.start_complete);
  const meta = useMemo(
    () =>
      timeline
        ? {
            historyInitialized: true,
            hasMore: !turnComplete && timeline.has_more,
            oldestCursor: timeline.before,
          }
        : raw,
    [timeline, raw, turnComplete],
  );
  return { messages, timeline, meta, lookingUp: reading };
}

export function useAssistantSandboxReferences(
  comment: Message,
  content: string,
): { contextValue: AssistantMarkdownContextValue } {
  const store = useOptionalAppStoreApi();
  const sessionId = comment.session_id;
  const hasSandboxReference = useMemo(() => hasSandboxMarkdownReference(content), [content]);
  const { messages, timeline, meta, lookingUp } = useReferenceMessages(
    sessionId,
    comment.turn_id,
    hasSandboxReference,
  );
  const analysis = useMemo(
    () =>
      hasSandboxReference ? analyzeAssistantTurnWindow({ comment, messages, meta }) : NO_ANALYSIS,
    [comment, hasSandboxReference, messages, meta],
  );
  const [hydration, setHydration] = useState<HydrationState | null>(null);
  const commentRef = useRef(comment);
  commentRef.current = comment;
  const anchorMessageId = analysis.anchorMessageId;
  const needsHydration =
    hasSandboxReference &&
    !analysis.complete &&
    analysis.hydratable &&
    Boolean(store) &&
    Boolean(sessionId) &&
    Boolean(comment.turn_id) &&
    Boolean(anchorMessageId);
  const hydrationKey = `${sessionId}\u0000${comment.turn_id ?? ""}\u0000${
    comment.id
  }\u0000${anchorMessageId ?? ""}`;

  useEffect(() => {
    if (!needsHydration || !store || !sessionId || !anchorMessageId || timeline) return;
    let active = true;
    setHydration({ key: hydrationKey, status: "loading" });
    void hydrateAssistantTurnSandboxWindow({
      sessionId,
      comment: commentRef.current,
      anchorMessageId,
      store,
      isCurrent: () => active,
    }).then((outcome) => {
      if (!active || outcome === "stale") return;
      setHydration({
        key: hydrationKey,
        status: outcome === "resolved" ? "settled" : "failed",
      });
    });
    return () => {
      active = false;
    };
  }, [
    anchorMessageId,
    comment.created_at,
    comment.id,
    comment.session_id,
    comment.turn_id,
    hydrationKey,
    needsHydration,
    sessionId,
    store,
    timeline,
  ]);

  const resolveSandboxTarget = useCallback(
    (sandboxUri: string) =>
      hasSandboxReference && analysis.complete ? (analysis.map.get(sandboxUri) ?? null) : null,
    [analysis.complete, analysis.map, hasSandboxReference],
  );
  const hydrationStatus = hydration?.key === hydrationKey ? hydration.status : null;
  const pending = timeline
    ? lookingUp
    : needsHydration && hydrationStatus !== "failed" && hydrationStatus !== "settled";
  const contextValue = useMemo<AssistantMarkdownContextValue>(
    () => (hasSandboxReference ? { resolveSandboxTarget, pending } : EMPTY_CONTEXT),
    [hasSandboxReference, pending, resolveSandboxTarget],
  );
  return { contextValue };
}
