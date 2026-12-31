import { describe, expect, it, vi } from "vitest";
import type { TFunction } from "i18next";
import type { WorkspaceState } from "@/lib/state/store";
import { buildWorkspaceSaveHandler, savedWorkspaceState } from "./workspace-edit-save";

type Workspace = WorkspaceState["items"][number];

const WORKSPACE_ID = "office-1";
const CREATED_AT = "2026-01-01T00:00:00Z";
const OFFICE_WORKSPACE = {
  id: WORKSPACE_ID,
  name: "Office",
  owner_id: "owner",
  office_workflow_id: "wf-office",
  app_preferences: { enabled: { office: true } },
  scopes: ["workspace.manage"],
  default_executor_id: null,
  default_environment_id: null,
  default_agent_profile_id: null,
  acp_idle_suspension_enabled: false,
  acp_idle_timeout_minutes: 120,
  created_at: CREATED_AT,
  updated_at: CREATED_AT,
} as Workspace;

function handlerFor(workspace: Workspace, officeEnabled: boolean) {
  const run = vi.fn().mockResolvedValue({
    ...workspace,
    app_preferences: { enabled: { office: false } },
    updated_at: "2026-01-02T00:00:00Z",
  });
  const saved = savedWorkspaceState(workspace, undefined, officeEnabled);
  const handler = buildWorkspaceSaveHandler({
    currentWorkspace: workspace,
    draft: {
      appId: saved.appId,
      appEnabled: false,
      workspaceNameDraft: workspace.name,
      defaultExecutorId: "",
      defaultAgentProfileId: "",
      idleSuspensionEnabled: false,
      idleTimeoutMinutes: "120",
    },
    savedState: saved,
    officeEnabled,
    isDirty: true,
    setSavedState: vi.fn(),
    rebaseDraft: vi.fn(),
    setCurrentWorkspace: vi.fn(),
    storeApi: {
      getState: () => ({
        workspaces: { items: [workspace], activeId: workspace.id },
        setWorkspaces: vi.fn(),
      }),
    },
    saveWorkspaceRequest: { run },
    toast: vi.fn() as never,
    t: ((key: string) => key) as TFunction,
  });
  return { handler, run, saved };
}

describe("workspace Office app save", () => {
  it("patches enabled.office for an office-bound workspace", async () => {
    const { handler, run, saved } = handlerFor(OFFICE_WORKSPACE, true);
    expect(saved).toMatchObject({ appId: "office", appEnabled: true });
    await handler();
    expect(run).toHaveBeenCalledWith(WORKSPACE_ID, {
      app_preferences: { enabled: { office: false } },
      expected_updated_at: CREATED_AT,
    });
  });

  it("keeps the Kanban switch and ignores the Office preference without the runtime", async () => {
    const { handler, run, saved } = handlerFor(
      { ...OFFICE_WORKSPACE, app_preferences: { enabled: { office: false } } },
      false,
    );
    expect(saved).toMatchObject({ appId: "kanban", appEnabled: true });
    await handler();
    expect(run).toHaveBeenCalledWith(WORKSPACE_ID, {
      app_preferences: { enabled: { kanban: false } },
      expected_updated_at: CREATED_AT,
    });
  });
});
