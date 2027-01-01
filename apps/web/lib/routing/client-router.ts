"use client";

import { useMemo, useSyncExternalStore } from "react";

import { LOCATION_CHANGE_EVENT } from "./navigation-event";
import { pushNavigationState, replaceNavigationState } from "./navigation-guard";
import { generateUUID } from "@/lib/uuid";
import type { CommittedTaskViewActivation, TaskViewActivation } from "./task-view-activation";

type NavigateOptions = {
  scroll?: boolean;
  taskViewActivation?: TaskViewActivation;
  taskSessionActivation?: { taskId: string; sessionId: string };
  /** The URL names the task's remembered session, which no one asked to focus. */
  restoredTaskSession?: { taskId: string; sessionId: string };
  /**
   * Runs only once the navigation has actually committed. The unsaved-changes
   * guard can cancel a `push`, and `push` itself returns void, so a caller that
   * pairs navigation with local state (the sidebar's settings takeover) has no
   * other way to tell "we moved" from "the user chose to stay".
   */
  onNavigated?: () => void;
};

export type AppRouter = {
  push: (href: string, options?: NavigateOptions) => void;
  replace: (href: string, options?: NavigateOptions) => void;
  refresh: () => void;
  back: () => void;
  forward: () => void;
  prefetch: (_href: string) => void;
};

export function useRouter(): AppRouter {
  return useMemo(
    () => ({
      push: (href, options) => navigate("push", href, options),
      replace: (href, options) => navigate("replace", href, options),
      refresh: () => window.location.reload(),
      back: () => window.history.back(),
      forward: () => window.history.forward(),
      prefetch: () => undefined,
    }),
    [],
  );
}

export function usePathname(): string {
  return parseLocationKey(useLocationKey()).pathname;
}

export function useSearchParams(): URLSearchParams {
  const { search } = parseLocationKey(useLocationKey());
  return useMemo(() => new URLSearchParams(search), [search]);
}

/** Deliberate conversation hits can repeat without changing their URL. */
export function useTaskSessionActivation(taskId: string, sessionId?: string): string {
  return useSyncExternalStore(
    subscribeLocation,
    () => {
      const activation = window.history.state?.taskSessionActivation;
      return activation?.taskId === taskId &&
        activation.sessionId === sessionId &&
        typeof activation.id === "string"
        ? activation.id
        : "";
    },
    () => "",
  );
}

/** Whether the current history entry reopened this session instead of requesting it. */
export function isRestoredTaskSession(taskId: string, sessionId: string): boolean {
  const restored = window.history.state?.restoredTaskSession;
  return restored?.taskId === taskId && restored.sessionId === sessionId;
}

/** The explicit view is scoped to the task and history entry that received it. */
export function useTaskViewActivation(
  taskId: string | null,
  workspaceId: string | null,
): CommittedTaskViewActivation | null {
  return useSyncExternalStore(
    subscribeLocation,
    () => {
      const activation = window.history.state?.taskViewActivation;
      return activation?.taskId === taskId && activation?.workspaceId === workspaceId
        ? (activation as CommittedTaskViewActivation)
        : null;
    },
    () => null,
  );
}

export function consumeTaskPortForwardingActivation(id: string): boolean {
  const state = window.history.state;
  const activation = state?.taskViewActivation;
  if (activation?.id !== id || activation.destination !== "port-forwarding") return false;
  // Keep the explicit task entry so it still suppresses automatic Canvas presentation.
  window.history.replaceState(
    { ...state, taskViewActivation: { ...activation, destination: null } },
    "",
  );
  dispatchLocationChange();
  return true;
}

export function useParams(): Record<string, string> {
  const { pathname } = parseLocationKey(useLocationKey());
  return useMemo(() => paramsForPath(pathname), [pathname]);
}

function nextActivation(mode: "push" | "replace", options?: NavigateOptions) {
  if (options?.taskSessionActivation)
    return { ...options.taskSessionActivation, id: generateUUID() };
  // A replace rewrites the current entry, so its committed activation stays with it.
  return mode === "replace" ? window.history.state?.taskSessionActivation : undefined;
}

function nextTaskViewActivation(mode: "push" | "replace", href: string, options?: NavigateOptions) {
  if (options?.taskViewActivation) return { ...options.taskViewActivation, id: generateUUID() };
  if (
    mode === "replace" &&
    new URL(href, window.location.href).pathname === window.location.pathname
  ) {
    return window.history.state?.taskViewActivation;
  }
  return undefined;
}

function navigate(mode: "push" | "replace", href: string, options?: NavigateOptions): void {
  const activation = nextActivation(mode, options);
  const viewActivation = nextTaskViewActivation(mode, href, options);
  const state = {
    ...(activation && { taskSessionActivation: activation }),
    ...(viewActivation && { taskViewActivation: viewActivation }),
    ...(options?.restoredTaskSession && { restoredTaskSession: options.restoredTaskSession }),
  };
  if (mode === "push") {
    pushNavigationState(state, "", href, () => finishNavigation(options));
  } else {
    replaceNavigationState(state, "", href, () => finishNavigation(options));
  }
}

function finishNavigation(options?: NavigateOptions): void {
  if (options?.scroll !== false) window.scrollTo(0, 0);
  dispatchLocationChange();
  options?.onNavigated?.();
}

/**
 * Imperative soft navigation usable outside React (e.g. WebSocket handlers).
 * Mirrors what `useRouter().push/replace` does so a redirect triggered from a
 * store mutation re-renders the SPA without a full reload.
 */
export function softNavigate(href: string, mode: "push" | "replace" = "push"): void {
  if (typeof window === "undefined") return;
  navigate(mode, href);
}

function useLocationKey(): string {
  return useSyncExternalStore(subscribeLocation, getLocationKey, getServerLocationKey);
}

type LocationSnapshot = {
  pathname: string;
  search: string;
};

function subscribeLocation(callback: () => void): () => void {
  window.addEventListener("popstate", callback);
  window.addEventListener(LOCATION_CHANGE_EVENT, callback);
  return () => {
    window.removeEventListener("popstate", callback);
    window.removeEventListener(LOCATION_CHANGE_EVENT, callback);
  };
}

function getLocationKey(): string {
  return `${window.location.pathname}\n${window.location.search}`;
}

function getServerLocationKey(): string {
  return "/\n";
}

function parseLocationKey(key: string): LocationSnapshot {
  const [pathname, search = ""] = key.split("\n", 2);
  return { pathname, search };
}

function dispatchLocationChange(): void {
  window.dispatchEvent(new Event(LOCATION_CHANGE_EVENT));
}

function paramsForPath(pathname: string): Record<string, string> {
  const segments = pathname.split("/").filter(Boolean).map(decodeURIComponent);
  const params: Record<string, string> = {};

  assignSingle(params, "taskId", segments, ["t"]);
  assignSingle(params, "id", segments, ["office", "tasks"]);
  assignSingle(params, "id", segments, ["office", "projects"]);
  assignSingle(params, "id", segments, ["office", "routines"]);
  assignSingle(params, "id", segments, ["office", "agents"]);
  assignSingle(params, "runId", segments, ["office", "agents", "*", "runs"]);
  assignSingle(params, "agentId", segments, ["settings", "agents"]);
  assignSingle(params, "profileId", segments, ["settings", "agents", "*", "profiles"]);
  assignSingle(params, "profileId", segments, ["settings", "executors"]);
  assignSingle(params, "executorId", segments, ["settings", "executors", "ssh"]);
  assignSingle(params, "executorId", segments, ["settings", "executors", "k8s"]);
  assignSingle(params, "type", segments, ["settings", "executors", "new"]);
  assignSingle(params, "id", segments, ["settings", "workspace"]);
  assignSingle(params, "automationId", segments, ["settings", "workspace", "*", "automations"]);

  return params;
}

function assignSingle(
  params: Record<string, string>,
  key: string,
  segments: string[],
  pattern: string[],
): void {
  const value = matchSingleParam(segments, pattern);
  if (value) params[key] = value;
}

function matchSingleParam(segments: string[], pattern: string[]): string | null {
  if (segments.length <= pattern.length) return null;
  for (let i = 0; i < pattern.length; i++) {
    const expected = pattern[i];
    if (expected !== "*" && segments[i] !== expected) return null;
  }
  return segments[pattern.length] ?? null;
}
