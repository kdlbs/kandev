import type { ComponentType } from "react";
import {
  EMPTY_CHAT_CARD_SNAPSHOT,
  type ChatCardFailure,
  type ChatCardLast,
  type ChatCardSnapshot,
  type ChatCardState,
} from "./chat-card-types";

export type ChatCardViewInput = {
  workspaceId: string;
  connected: boolean;
  fetchFailed: boolean;
  state: ChatCardState | null;
  loaded: { id: string; digest: string; component: ComponentType } | null;
  component: ComponentType | null;
  moduleFailure: ChatCardFailure | null;
  attemptedTitle: string | null;
  removedOperation: string | null;
  undoing: boolean;
  removing: boolean;
  answering: boolean;
};

type SnapshotBase = Omit<ChatCardSnapshot, "phase" | "component" | "canUndo" | "failure"> & {
  component: ComponentType | null;
  canUndo: boolean;
  failure: ChatCardFailure | null;
};

function snapshotTitle(input: ChatCardViewInput): string | null {
  const state = input.state;
  if (state?.pending?.needsApproval) return state.pending.target.title;
  if (state?.card) return state.card.title;
  if (state?.last?.status === "failed") return input.attemptedTitle;
  return null;
}

function snapshotBase(input: ChatCardViewInput): SnapshotBase {
  const state = input.state;
  return {
    workspaceId: input.workspaceId,
    state,
    card: state?.card ?? null,
    title: snapshotTitle(input),
    component: null,
    canUndo: false,
    failure: null,
    undoing: input.undoing,
    removing: input.removing,
    answering: input.answering,
  };
}

function moduleSnapshot(input: ChatCardViewInput, base: SnapshotBase): ChatCardSnapshot {
  const state = input.state!;
  const card = state.card!;
  if (input.moduleFailure) {
    return { ...base, phase: "failed", failure: input.moduleFailure, canUndo: state.canUndo };
  }
  const loaded = input.loaded;
  const ready =
    loaded && loaded.id === card.id && loaded.digest === card.digest && input.component !== null;
  if (ready) {
    return { ...base, phase: "live", component: input.component, canUndo: state.canUndo };
  }
  return { ...base, phase: "loading" };
}

function lastFailure(last: ChatCardLast): ChatCardFailure {
  if (last.reason === "load" || last.reason === "start" || last.reason === "render") {
    return last.reason;
  }
  return "module";
}

function lastSnapshot(input: ChatCardViewInput, base: SnapshotBase): ChatCardSnapshot {
  const last = input.state?.last;
  if (last?.status === "removed" && input.removedOperation === last.operation) {
    return { ...base, phase: "removed", canUndo: Boolean(input.state?.canUndo) };
  }
  if (last?.status === "failed" || last?.status === "expired") {
    return { ...base, phase: "failed", failure: lastFailure(last) };
  }
  return { ...base, phase: "empty" };
}

export function buildChatCardSnapshot(input: ChatCardViewInput): ChatCardSnapshot {
  const state = input.state;
  if (!state) {
    return {
      ...EMPTY_CHAT_CARD_SNAPSHOT,
      workspaceId: input.workspaceId,
      undoing: input.undoing,
      removing: input.removing,
      answering: input.answering,
    };
  }
  const base = snapshotBase(input);
  const card = state.card ?? null;
  const offline = !input.connected || input.fetchFailed;
  if (offline && (card || state.pending)) return { ...base, phase: "offline" };
  if (state.pending?.needsApproval) return { ...base, phase: "approval" };
  if (state.pending) return { ...base, phase: "applying" };
  if (card) return moduleSnapshot(input, base);
  return lastSnapshot(input, base);
}
