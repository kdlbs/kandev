import type { ComponentType } from "react";

export type ChatCardVersion = {
  id: string;
  draft: number;
  title: string;
  digest: string;
  originTaskId?: string;
  originSessionId?: string;
  data?: string;
};
export type ChatCardPending = {
  operation: string;
  kind: "apply" | "rollback";
  target: ChatCardVersion;
  claimed: boolean;
  needsApproval?: boolean;
  note?: string;
};
export type ChatCardLast = {
  operation: string;
  kind: "apply" | "rollback" | "remove";
  status: "pending" | "applied" | "restored" | "removed" | "failed" | "expired" | "declined";
  reason?: string;
};
export type ChatCardRefresh = {
  everyMinutes?: number;
  dailyAt?: string;
  timezone?: string;
  nextAt: string;
  updatedAt?: string;
  running: boolean;
  paused: boolean;
  pauseReason?: "user" | "failures" | "chat_gone";
  error?: "send" | "no_update";
};
export type ChatCardRefreshAction = "pause" | "resume" | "stop";
export type ChatCardEntry = {
  id: string;
  title?: string;
  revision: number;
  changed?: number;
  card?: ChatCardVersion;
  canUndo: boolean;
  pending?: ChatCardPending;
  last?: ChatCardLast;
  saved?: Readonly<Record<string, unknown>>;
  savedRevisions?: Readonly<Record<string, number>>;
  refresh?: ChatCardRefresh;
  removed?: boolean;
  page?: boolean;
  homeHidden?: boolean;
};
export type ChatCardState = {
  revision: number;
  card?: ChatCardVersion;
  canUndo: boolean;
  pending?: ChatCardPending;
  last?: ChatCardLast;
  cards?: ChatCardEntry[];
};
export type ChatCardPhase =
  | "empty"
  | "loading"
  | "live"
  | "applying"
  | "approval"
  | "failed"
  | "offline"
  | "removed";
export type ChatCardFailure = "load" | "start" | "render" | "module";
export type ChatCardSnapshot = {
  id?: string;
  phase: ChatCardPhase;
  workspaceId: string | null;
  accountId?: string | null;
  state: ChatCardState | null;
  card: ChatCardVersion | null;
  refresh?: ChatCardRefresh;
  pending?: ChatCardPending;
  title: string | null;
  component: ComponentType | null;
  canUndo: boolean;
  failure: ChatCardFailure | null;
  undoing: boolean;
  removing: boolean;
  answering: boolean;
  removed?: boolean;
  page?: boolean;
  homeHidden?: boolean;
  pageRemoved?: boolean;
  loadFailed: boolean;
  accessRefused: boolean;
  cards?: ChatCardSnapshot[];
};

export const EMPTY_CHAT_CARD_SNAPSHOT: ChatCardSnapshot = {
  id: undefined,
  phase: "empty",
  workspaceId: null,
  state: null,
  card: null,
  title: null,
  component: null,
  canUndo: false,
  failure: null,
  undoing: false,
  removing: false,
  answering: false,
  removed: false,
  loadFailed: false,
  accessRefused: false,
  cards: [],
};

export function normalizeCardEntries(state: ChatCardState | null): ChatCardEntry[] {
  if (!state) return [];
  if (Array.isArray(state.cards)) {
    return state.cards.map((entry) => ({ ...entry, id: entry.id ?? "" }));
  }
  const legacyId = state.card?.id ?? state.pending?.target.id ?? "";
  if (!state.card && !state.pending) return [];
  return [
    {
      id: legacyId,
      title: state.card?.title ?? state.pending?.target.title,
      revision: state.revision,
      card: state.card,
      canUndo: state.canUndo,
      pending: state.pending,
      last: state.last,
      removed: !state.card && state.last?.status === "removed",
    },
  ];
}
