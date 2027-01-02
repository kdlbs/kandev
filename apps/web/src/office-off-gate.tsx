"use client";

import { useEffect } from "react";
import { isTaskIdentifierParam } from "@/app/office/tasks/[id]/task-identifier-redirect";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { linkToTask } from "@/lib/links";
import { resolveHomeHref } from "@/lib/navigation/workspace-home";
import { isOfficeOff } from "@/lib/navigation/workspace-apps";
import {
  LEGACY_OFFICE_ACTIVE_WORKSPACE_COOKIE,
  readActiveWorkspaceCookie,
  readScopedCookie,
  resolveOfficeWorkspaceId,
} from "@/lib/routing/route-bootstrap";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import type { WorkspaceState } from "@/lib/state/slices/workspace/types";

type WorkspaceItem = WorkspaceState["items"][number];

export type OfficeOffDestination =
  | { kind: "home"; href: string; workspaceId: string }
  | { kind: "task"; href: string; workspaceId: string }
  | { kind: "identifier"; identifier: string; workspaceId: string };

export type OfficeOffGateResult =
  | { status: "pass" }
  | { status: "hold" }
  | { status: "redirect" }
  | { status: "identifier"; identifier: string; workspaceId: string };

function officeTaskParam(pathname: string): string | null {
  const match = pathname.match(/^\/office\/tasks\/([^/]+)$/);
  if (!match?.[1]) return null;
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return match[1];
  }
}

// Resolves the Office target workspace from the raw Office binding, before the
// switch check, so an explicit or cookie-selected off workspace is never
// skipped for another Office workspace.
export function resolveOfficeTargetWorkspaceId(
  workspaces: readonly WorkspaceItem[],
  routeWorkspaceId: string | null,
  settingsWorkspaceId: string | null,
): string | null {
  const officeItems = workspaces.filter((workspace) => Boolean(workspace.office_workflow_id));
  return resolveOfficeWorkspaceId(officeItems, {
    routeWorkspaceId,
    generalWorkspaceId: readActiveWorkspaceCookie(),
    officeWorkspaceId: readScopedCookie(LEGACY_OFFICE_ACTIVE_WORKSPACE_COOKIE),
    settingsWorkspaceId,
  });
}

export function resolveOfficeOffDestination({
  pathname,
  workspace,
  officeEnabled,
  sessionId,
}: {
  pathname: string;
  workspace: WorkspaceItem | undefined;
  officeEnabled: boolean;
  sessionId: string | null;
}): OfficeOffDestination | null {
  if (pathname === "/office/setup" || !workspace || !isOfficeOff(workspace, officeEnabled)) {
    return null;
  }
  const taskParam = officeTaskParam(pathname);
  if (taskParam !== null) {
    if (isTaskIdentifierParam(taskParam)) {
      return { kind: "identifier", identifier: taskParam, workspaceId: workspace.id };
    }
    return {
      kind: "task",
      href: linkToTask(taskParam, { sessionId: sessionId ?? undefined }),
      workspaceId: workspace.id,
    };
  }
  return {
    kind: "home",
    href: resolveHomeHref({ workspaceId: workspace.id, kanbanOff: true }),
    workspaceId: workspace.id,
  };
}

function needsBootstrapWait(
  workspaces: readonly WorkspaceItem[],
  routeWorkspaceId: string | null,
): boolean {
  if (workspaces.length === 0) return true;
  if (!routeWorkspaceId) return false;
  return !workspaces.some((workspace) => workspace.id === routeWorkspaceId);
}

function resolveGateDestination({
  pathname,
  officeEnabled,
  workspaces,
  routeWorkspaceId,
  settingsWorkspaceId,
  sessionId,
}: {
  pathname: string;
  officeEnabled: boolean;
  workspaces: readonly WorkspaceItem[];
  routeWorkspaceId: string | null;
  settingsWorkspaceId: string | null;
  sessionId: string | null;
}): OfficeOffDestination | null {
  if (!officeEnabled || pathname === "/office/setup") return null;
  const targetId = resolveOfficeTargetWorkspaceId(
    workspaces,
    routeWorkspaceId,
    settingsWorkspaceId,
  );
  const workspace = workspaces.find((item) => item.id === targetId);
  return resolveOfficeOffDestination({ pathname, workspace, officeEnabled, sessionId });
}

export function useOfficeOffGate({
  pathname,
  officeEnabled,
  bootstrapComplete,
  routeWorkspaceId,
}: {
  pathname: string;
  officeEnabled: boolean;
  bootstrapComplete: boolean;
  routeWorkspaceId: string | null;
}): OfficeOffGateResult {
  const router = useRouter();
  const store = useAppStoreApi();
  const searchParams = useSearchParams();
  const gateEnabled = useAppStore((state) => Boolean(state.features?.workbench) && officeEnabled);
  const workspaces = useAppStore((state) => state.workspaces);
  const settingsWorkspaceId = useAppStore((state) => state.userSettings.workspaceId);
  const sessionId = searchParams.get("sessionId");
  const skip = !gateEnabled || pathname === "/office/setup";
  const destination = resolveGateDestination({
    pathname,
    officeEnabled: gateEnabled,
    workspaces: workspaces.items,
    routeWorkspaceId,
    settingsWorkspaceId,
    sessionId,
  });
  const redirectHref = destination && destination.kind !== "identifier" ? destination.href : null;
  const destinationWorkspaceId = destination?.workspaceId ?? null;
  const identifier = destination?.kind === "identifier" ? destination.identifier : null;
  const activeId = workspaces.activeId;

  useEffect(() => {
    if (!destinationWorkspaceId) return;
    const state = store.getState();
    if (state.workspaces.activeId !== destinationWorkspaceId) {
      state.setActiveWorkspace(destinationWorkspaceId);
    }
    if (redirectHref) router.replace(redirectHref);
  }, [destinationWorkspaceId, redirectHref, router, store]);

  if (skip) return { status: "pass" };
  if (identifier && destinationWorkspaceId) {
    return activeId === destinationWorkspaceId
      ? { status: "identifier", identifier, workspaceId: destinationWorkspaceId }
      : { status: "hold" };
  }
  if (destination) return { status: "redirect" };
  if (!bootstrapComplete && needsBootstrapWait(workspaces.items, routeWorkspaceId)) {
    return { status: "hold" };
  }
  return { status: "pass" };
}
