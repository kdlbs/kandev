import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/config", () => ({
  getBackendConfig: () => ({ apiBaseUrl: "http://localhost:8443" }),
}));

import type { WorkspaceState } from "@/lib/state/slices/workspace/types";
import { resolveOfficeOffDestination, resolveOfficeTargetWorkspaceId } from "./office-off-gate";

type WorkspaceItem = WorkspaceState["items"][number];

const OFF_UUID = "12345678-1234-1234-1234-123456789012";

function workspace(
  id: string,
  officeWorkflowId: string | null,
  officeOff?: boolean,
): WorkspaceItem {
  return {
    id,
    name: id,
    owner_id: "owner-1",
    office_workflow_id: officeWorkflowId,
    app_preferences: officeOff === undefined ? undefined : { enabled: { office: !officeOff } },
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  };
}

const OFF = workspace("ws/off", "wf-off", true);
const ON = workspace("ws-on", "wf-on", false);
const KANBAN = workspace("ws-kanban", null);

describe("resolveOfficeOffDestination", () => {
  it("sends an off workspace to its Home for listings and nested routes", () => {
    for (const pathname of [
      "/office",
      "/office/tasks",
      "/office/inbox",
      "/office/workspace/settings",
      "/office/agents/a1/dashboard",
    ]) {
      expect(
        resolveOfficeOffDestination({
          pathname,
          workspace: OFF,
          officeEnabled: true,
          sessionId: null,
        }),
      ).toEqual({
        kind: "home",
        href: "/?workspaceId=ws%2Foff",
        workspaceId: OFF.id,
      });
    }
  });

  it("sends UUID task links to core task detail and keeps sessionId", () => {
    expect(
      resolveOfficeOffDestination({
        pathname: `/office/tasks/${OFF_UUID}`,
        workspace: OFF,
        officeEnabled: true,
        sessionId: "session-1",
      }),
    ).toEqual({
      kind: "task",
      href: `/t/${OFF_UUID}?sessionId=session-1`,
      workspaceId: OFF.id,
    });
  });

  it("resolves identifier task links through the identifier redirect", () => {
    expect(
      resolveOfficeOffDestination({
        pathname: "/office/tasks/ABC-12",
        workspace: OFF,
        officeEnabled: true,
        sessionId: "session-1",
      }),
    ).toEqual({ kind: "identifier", identifier: "ABC-12", workspaceId: OFF.id });
  });

  it("keeps Office on, setup and the runtime-absent install flag", () => {
    expect(
      resolveOfficeOffDestination({
        pathname: "/office",
        workspace: ON,
        officeEnabled: true,
        sessionId: null,
      }),
    ).toBeNull();
    expect(
      resolveOfficeOffDestination({
        pathname: "/office/setup",
        workspace: OFF,
        officeEnabled: true,
        sessionId: null,
      }),
    ).toBeNull();
    expect(
      resolveOfficeOffDestination({
        pathname: "/office",
        workspace: OFF,
        officeEnabled: false,
        sessionId: null,
      }),
    ).toBeNull();
  });
});

describe("resolveOfficeTargetWorkspaceId", () => {
  beforeEach(() => {
    document.cookie = "kandev-active-workspace=; path=/; max-age=0";
    document.cookie = "office-active-workspace=; path=/; max-age=0";
    document.cookie = "kandev-active-workspace_8443=; path=/; max-age=0";
    document.cookie = "office-active-workspace_8443=; path=/; max-age=0";
  });

  it("keeps an off explicit target ahead of cookies and settings", () => {
    document.cookie = "kandev-active-workspace_8443=ws-on; path=/";
    document.cookie = "office-active-workspace_8443=ws-on; path=/";
    expect(resolveOfficeTargetWorkspaceId([OFF, ON, KANBAN], OFF.id, "ws-on")).toBe(OFF.id);
  });

  it("uses the general cookie, then the office cookie, then settings", () => {
    document.cookie = "kandev-active-workspace_8443=ws%2Foff; path=/";
    document.cookie = "office-active-workspace_8443=ws-on; path=/";
    expect(resolveOfficeTargetWorkspaceId([OFF, ON], null, "ws-on")).toBe(OFF.id);

    document.cookie = "kandev-active-workspace_8443=; path=/; max-age=0";
    expect(resolveOfficeTargetWorkspaceId([OFF, ON], null, "ws-on")).toBe(ON.id);

    document.cookie = "office-active-workspace_8443=; path=/; max-age=0";
    expect(resolveOfficeTargetWorkspaceId([OFF, ON], null, OFF.id)).toBe(OFF.id);
  });

  it("ignores a non-office explicit target and resolves an office workspace", () => {
    document.cookie = "office-active-workspace_8443=ws-on; path=/";
    expect(resolveOfficeTargetWorkspaceId([OFF, ON, KANBAN], KANBAN.id, null)).toBe(ON.id);
  });
});
