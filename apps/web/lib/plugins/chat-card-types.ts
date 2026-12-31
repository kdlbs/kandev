import type { ComponentType } from "react";

export type ChatCardVersion = { id: string; draft: number; title: string; digest: string };
export type ChatCardPending = {
  operation: string;
  kind: "apply" | "rollback";
  target: ChatCardVersion;
  claimed: boolean;
};
export type ChatCardLast = {
  operation: string;
  kind: "apply" | "rollback";
  status: "pending" | "applied" | "restored" | "removed" | "failed" | "expired";
  reason?: string;
};
export type ChatCardState = {
  revision: number;
  card?: ChatCardVersion;
  canUndo: boolean;
  pending?: ChatCardPending;
  last?: ChatCardLast;
};
export type ChatCardPhase =
  | "empty"
  | "loading"
  | "live"
  | "applying"
  | "failed"
  | "offline"
  | "removed";
export type ChatCardFailure = "load" | "start" | "render" | "module";
export type ChatCardSnapshot = {
  phase: ChatCardPhase;
  workspaceId: string | null;
  state: ChatCardState | null;
  card: ChatCardVersion | null;
  title: string | null;
  component: ComponentType | null;
  canUndo: boolean;
  failure: ChatCardFailure | null;
  undoing: boolean;
};

export const EMPTY_CHAT_CARD_SNAPSHOT: ChatCardSnapshot = {
  phase: "empty",
  workspaceId: null,
  state: null,
  card: null,
  title: null,
  component: null,
  canUndo: false,
  failure: null,
  undoing: false,
};
