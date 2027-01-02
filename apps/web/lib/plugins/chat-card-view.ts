import type { ComponentType } from "react";
import {
  EMPTY_CHAT_CARD_SNAPSHOT,
  normalizeCardEntries,
  type ChatCardEntry,
  type ChatCardFailure,
  type ChatCardLast,
  type ChatCardSnapshot,
  type ChatCardState,
} from "./chat-card-types";

export type RuntimeView = {
  component: ComponentType | null;
  loaded: { id: string; digest: string; component: ComponentType } | null;
  moduleFailure: ChatCardFailure | null;
  attemptedTitle: string | null;
};

export type ChatCardViewInput = {
  workspaceId: string;
  accountId: string | null;
  connected: boolean;
  fetchFailed: boolean;
  state: ChatCardState | null;
  runtimes: Record<string, RuntimeView>;
  removedOperations: Record<string, string | undefined>;
  removedPages: Record<string, number>;
  undoing: boolean;
  removing: boolean;
  answering: boolean;
};

const EMPTY_RUNTIME: RuntimeView = {
  component: null,
  loaded: null,
  moduleFailure: null,
  attemptedTitle: null,
};

function lastFailure(last: ChatCardLast): ChatCardFailure {
  if (last.reason === "load" || last.reason === "start" || last.reason === "render") {
    return last.reason;
  }
  return "module";
}

function snapshotTitle(entry: ChatCardEntry, runtime: RuntimeView): string | null {
  if (entry.pending) return entry.pending.target.title;
  if (entry.card) return entry.card.title;
  if (entry.last?.status === "failed") return runtime.attemptedTitle ?? entry.title ?? null;
  if (entry.last?.status === "expired") return runtime.attemptedTitle ?? entry.title ?? null;
  return null;
}

function entryBase(
  input: ChatCardViewInput,
  entry: ChatCardEntry,
  runtime: RuntimeView,
): ChatCardSnapshot {
  return {
    id: entry.id,
    phase: "empty",
    workspaceId: input.workspaceId,
    accountId: input.accountId,
    state: input.state,
    card: entry.card ?? null,
    refresh: entry.refresh,
    pending: entry.pending,
    title: snapshotTitle(entry, runtime),
    component: null,
    canUndo: false,
    failure: null,
    undoing: input.undoing,
    removing: input.removing,
    answering: input.answering,
    removed: entry.removed,
    page: entry.page,
    homeHidden: entry.homeHidden,
    pageRemoved: input.removedPages[entry.id] !== undefined,
    loadFailed: input.fetchFailed && input.state === null,
    accessRefused: false,
  };
}

function moduleSnapshot(
  input: ChatCardViewInput,
  entry: ChatCardEntry,
  runtime: RuntimeView,
  base: ChatCardSnapshot,
): ChatCardSnapshot {
  const card = entry.card!;
  if (runtime.moduleFailure) {
    return { ...base, phase: "failed", failure: runtime.moduleFailure, canUndo: entry.canUndo };
  }
  const loaded = runtime.loaded;
  const ready =
    loaded && loaded.id === card.id && loaded.digest === card.digest && runtime.component !== null;
  if (ready) {
    return { ...base, phase: "live", component: runtime.component, canUndo: entry.canUndo };
  }
  return { ...base, phase: "loading" };
}

function lastSnapshot(
  input: ChatCardViewInput,
  entry: ChatCardEntry,
  base: ChatCardSnapshot,
): ChatCardSnapshot {
  const last = entry.last;
  if (last?.status === "removed" && input.removedOperations[entry.id] === last.operation) {
    return { ...base, phase: "removed", canUndo: Boolean(entry.canUndo) };
  }
  if (last?.status === "failed" || last?.status === "expired") {
    return { ...base, phase: "failed", failure: lastFailure(last) };
  }
  return { ...base, phase: "empty" };
}

function cardSnapshot(
  input: ChatCardViewInput,
  entry: ChatCardEntry,
  runtime: RuntimeView,
): ChatCardSnapshot {
  const base = entryBase(input, entry, runtime);
  const offline = !input.connected || input.fetchFailed;
  if (offline && (entry.card || entry.pending)) return { ...base, phase: "offline" };
  if (entry.pending?.needsApproval) return { ...base, phase: "approval" };
  if (entry.pending) return { ...base, phase: "applying" };
  if (entry.card) return moduleSnapshot(input, entry, runtime, base);
  return lastSnapshot(input, entry, base);
}

export function buildChatCardSnapshot(input: ChatCardViewInput): ChatCardSnapshot {
  const state = input.state;
  const entries = normalizeCardEntries(state);
  const cards = entries.map((entry) =>
    cardSnapshot(input, entry, input.runtimes[entry.id] ?? EMPTY_RUNTIME),
  );
  if (cards.length === 0) {
    return {
      ...EMPTY_CHAT_CARD_SNAPSHOT,
      workspaceId: input.workspaceId,
      accountId: input.accountId,
      state,
      loadFailed: input.fetchFailed && state === null,
      accessRefused: false,
      undoing: input.undoing,
      removing: input.removing,
      answering: input.answering,
      cards: [],
    };
  }
  return { ...cards[0], cards };
}
