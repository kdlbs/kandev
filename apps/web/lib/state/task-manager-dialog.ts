"use client";

import { useSyncExternalStore } from "react";
import type { TaskManagerTab } from "@/lib/types/session-resources";

export type TaskManagerDialogState = {
  open: boolean;
  tab: TaskManagerTab;
  sessionId: string | null;
  token: number;
};

let state: TaskManagerDialogState = { open: false, tab: "tasks", sessionId: null, token: 0 };
const listeners = new Set<() => void>();

function publish(next: TaskManagerDialogState) {
  state = next;
  listeners.forEach((listener) => listener());
}

export function openTaskManager(options?: { tab?: TaskManagerTab; sessionId?: string | null }) {
  publish({
    open: true,
    tab: options?.tab ?? "tasks",
    sessionId: options?.sessionId ?? null,
    token: state.token + 1,
  });
}

export function closeTaskManager() {
  if (!state.open) return;
  publish({ ...state, open: false, token: state.token + 1 });
}

export function setTaskManagerTab(tab: TaskManagerTab) {
  if (state.tab === tab) return;
  publish({ ...state, tab });
}

export function setTaskManagerSession(sessionId: string | null) {
  publish({ ...state, sessionId });
}

export function getTaskManagerDialogState() {
  return state;
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useTaskManagerDialog() {
  return useSyncExternalStore(subscribe, getTaskManagerDialogState, getTaskManagerDialogState);
}
