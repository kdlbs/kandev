import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { Message } from "@/lib/types/http";
import type { AppState } from "@/lib/state/store";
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
const SANDBOX_MARKDOWN_DESTINATION = /\]\(\s*<?sandbox:|^\s*\[[^\]]+\]:\s*<?sandbox:|<sandbox:/im;

function hasSandboxMarkdownReference(content: string): boolean {
  return SANDBOX_MARKDOWN_DESTINATION.test(content);
}

type HydrationState = {
  key: string;
  status: "loading" | "settled" | "failed";
};

export function useAssistantSandboxReferences(
  comment: Message,
  content: string,
): { contextValue: AssistantMarkdownContextValue } {
  const store = useOptionalAppStoreApi();
  const sessionId = comment.session_id;
  const hasSandboxReference = useMemo(() => hasSandboxMarkdownReference(content), [content]);
  const selectMessages = useCallback(
    (state: AppState) => {
      if (!hasSandboxReference || !sessionId) return EMPTY_MESSAGES;
      return state.messages?.bySession?.[sessionId] ?? EMPTY_MESSAGES;
    },
    [hasSandboxReference, sessionId],
  );
  const selectMeta = useCallback(
    (state: AppState) => {
      if (!hasSandboxReference || !sessionId) return undefined;
      return state.messages?.metaBySession?.[sessionId];
    },
    [hasSandboxReference, sessionId],
  );
  const messages = useOptionalAppStore(selectMessages, EMPTY_MESSAGES);
  const meta = useOptionalAppStore(selectMeta, undefined);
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
    if (!needsHydration || !store || !sessionId || !anchorMessageId) return;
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
  ]);

  const resolveSandboxTarget = useCallback(
    (sandboxUri: string) =>
      hasSandboxReference && analysis.complete ? (analysis.map.get(sandboxUri) ?? null) : null,
    [analysis.complete, analysis.map, hasSandboxReference],
  );
  const hydrationStatus = hydration?.key === hydrationKey ? hydration.status : null;
  const pending = needsHydration && hydrationStatus !== "failed" && hydrationStatus !== "settled";
  const contextValue = useMemo<AssistantMarkdownContextValue>(
    () => (hasSandboxReference ? { resolveSandboxTarget, pending } : EMPTY_CONTEXT),
    [hasSandboxReference, pending, resolveSandboxTarget],
  );
  return { contextValue };
}
