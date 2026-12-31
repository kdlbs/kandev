import { isOlderWorkspaceVersion } from "@/lib/workspaces/workspace-version";
import { getWorkspaceAction } from "@/app/actions/workspaces";
import type { TFunction } from "i18next";
import { SettingsSaveDeferredError } from "@/components/settings/settings-save-provider";
import type { useToast } from "@/components/toast-provider";
import { resolveWorkspaceApps, type WorkspaceAppId } from "@/lib/navigation/workspace-apps";
import type { AppState, WorkspaceState } from "@/lib/state/store";
import { canConfigureWorkspace } from "@/lib/types/team-access";

type Workspace = WorkspaceState["items"][number];

export type SavedState = {
  appId: WorkspaceAppId;
  appEnabled?: boolean;
  name: string;
  executorId: string;
  agentProfileId: string;
  idleSuspensionEnabled: boolean;
  idleTimeoutMinutes: number;
};

export type WorkspaceUpdates = {
  app_preferences?: { enabled: Record<string, boolean> };
  expected_updated_at?: string;
  name?: string;
  default_executor_id?: string;
  default_agent_profile_id?: string;
  acp_idle_suspension_enabled?: boolean;
  acp_idle_timeout_minutes?: number;
};

export type WorkspaceDraftState = {
  appId?: WorkspaceAppId;
  appEnabled?: boolean;
  workspaceNameDraft: string;
  defaultExecutorId: string;
  defaultAgentProfileId: string;
  idleSuspensionEnabled: boolean;
  idleTimeoutMinutes: string;
};

type SaveRequestLike = {
  run: (id: string, updates: WorkspaceUpdates) => Promise<Workspace>;
};

type WorkspaceSaveHandlerOptions = {
  currentWorkspace: Workspace;
  draft: WorkspaceDraftState;
  savedState: SavedState;
  officeEnabled: boolean;
  isDirty: boolean;
  setSavedState: (state: SavedState) => void;
  rebaseDraft: (latest: SavedState) => void;
  setCurrentWorkspace: (update: (previous: Workspace) => Workspace) => void;
  storeApi: { getState: () => Pick<AppState, "workspaces" | "setWorkspaces"> };
  saveWorkspaceRequest: SaveRequestLike;
  toast: ReturnType<typeof useToast>["toast"];
  t: TFunction;
};

function buildWorkspaceUpdates(draft: WorkspaceDraftState, saved: SavedState): WorkspaceUpdates {
  const updates: WorkspaceUpdates = {};
  const name = draft.workspaceNameDraft.trim();
  if (name !== saved.name) updates.name = name;
  if (draft.defaultExecutorId !== saved.executorId) {
    updates.default_executor_id = draft.defaultExecutorId;
  }
  if (draft.defaultAgentProfileId !== saved.agentProfileId) {
    updates.default_agent_profile_id = draft.defaultAgentProfileId;
  }
  if (draft.idleSuspensionEnabled !== saved.idleSuspensionEnabled) {
    updates.acp_idle_suspension_enabled = draft.idleSuspensionEnabled;
  }
  const timeoutMinutes = Number(draft.idleTimeoutMinutes);
  if (timeoutMinutes !== saved.idleTimeoutMinutes) {
    updates.acp_idle_timeout_minutes = timeoutMinutes;
  }
  return updates;
}

export function buildWorkspaceSaveHandler({
  currentWorkspace,
  draft,
  savedState,
  officeEnabled,
  isDirty,
  setSavedState,
  rebaseDraft,
  setCurrentWorkspace,
  storeApi,
  saveWorkspaceRequest,
  toast,
  t,
}: WorkspaceSaveHandlerOptions) {
  return async () => {
    if (!isDirty) return;
    const workspace = storeApi
      .getState()
      .workspaces.items.find((w) => w.id === currentWorkspace.id);
    if (!canConfigureWorkspace(workspace?.scopes)) throw new SettingsSaveDeferredError();
    try {
      const updates = buildWorkspaceUpdates(draft, savedState);
      if (draft.appEnabled !== undefined && draft.appEnabled !== savedState.appEnabled) {
        const appId = draft.appId ?? savedState.appId;
        updates.app_preferences = { enabled: { [appId]: draft.appEnabled } };
        updates.expected_updated_at = currentWorkspace.updated_at;
      }
      const updated = await saveWorkspaceRequest.run(currentWorkspace.id, updates);
      setCurrentWorkspace((previous) => ({ ...previous, ...updated }));
      setSavedState(savedWorkspaceState(updated, draft, officeEnabled));
      publishSavedWorkspace(storeApi, updated);
    } catch (error) {
      if (error instanceof Error && "status" in error && error.status === 409) {
        await refreshWorkspaceConflict({
          currentWorkspace,
          officeEnabled,
          rebaseDraft,
          setCurrentWorkspace,
          storeApi,
        });
      }
      toast({
        title: t("workspaces:failedToSaveWorkspace"),
        description: error instanceof Error ? error.message : t("common:requestFailed"),
        variant: "error",
      });
      throw error;
    }
  };
}

function workspaceAppState(updated: Workspace, officeEnabled: boolean) {
  const appId =
    resolveWorkspaceApps(updated, officeEnabled).find((candidate) => candidate.eligible)?.id ??
    "kanban";
  return { appId, appEnabled: updated.app_preferences?.enabled?.[appId] ?? true };
}

export function savedWorkspaceState(
  updated: Workspace,
  draft?: WorkspaceDraftState,
  officeEnabled = true,
): SavedState {
  return {
    ...workspaceAppState(updated, officeEnabled),
    name: updated.name ?? draft?.workspaceNameDraft.trim() ?? "",
    executorId: updated.default_executor_id ?? "",
    agentProfileId: updated.default_agent_profile_id ?? "",
    idleSuspensionEnabled:
      updated.acp_idle_suspension_enabled ?? draft?.idleSuspensionEnabled ?? false,
    idleTimeoutMinutes:
      updated.acp_idle_timeout_minutes ?? Number(draft?.idleTimeoutMinutes ?? 120),
  };
}

function publishSavedWorkspace(
  storeApi: WorkspaceSaveHandlerOptions["storeApi"],
  updated: Workspace,
) {
  const { workspaces, setWorkspaces } = storeApi.getState();
  setWorkspaces(
    workspaces.items.map((workspace) => {
      if (workspace.id !== updated.id) return workspace;
      const older = isOlderWorkspaceVersion(updated.updated_at, workspace.updated_at);
      return {
        ...workspace,
        name: updated.name,
        app_preferences: older
          ? workspace.app_preferences
          : (updated.app_preferences ?? workspace.app_preferences),
        updated_at: older ? workspace.updated_at : (updated.updated_at ?? workspace.updated_at),
        default_executor_id: updated.default_executor_id ?? null,
        default_environment_id: updated.default_environment_id ?? null,
        default_agent_profile_id: updated.default_agent_profile_id ?? null,
        acp_idle_suspension_enabled: updated.acp_idle_suspension_enabled,
        acp_idle_timeout_minutes: updated.acp_idle_timeout_minutes,
      };
    }),
  );
}

async function refreshWorkspaceConflict({
  currentWorkspace,
  officeEnabled,
  rebaseDraft,
  setCurrentWorkspace,
  storeApi,
}: Pick<
  WorkspaceSaveHandlerOptions,
  "currentWorkspace" | "officeEnabled" | "rebaseDraft" | "setCurrentWorkspace" | "storeApi"
>) {
  const fresh = await getWorkspaceAction(currentWorkspace.id).catch(() => null);
  const { workspaces, setWorkspaces } = storeApi.getState();
  const known = workspaces.items.find((item) => item.id === currentWorkspace.id);
  if (!fresh || !known) return;
  const latest = isOlderWorkspaceVersion(fresh.updated_at, known.updated_at)
    ? known
    : { ...known, ...fresh };
  setCurrentWorkspace((previous) => ({ ...previous, ...latest }));
  rebaseDraft(savedWorkspaceState(latest, undefined, officeEnabled));
  if (latest !== known) {
    setWorkspaces(workspaces.items.map((item) => (item.id === latest.id ? latest : item)));
  }
}
