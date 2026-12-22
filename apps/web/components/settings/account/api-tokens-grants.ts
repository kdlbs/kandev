import type {
  ExternalAgentAccess,
  ExternalAgentManagementGrant,
  ExternalAgentWorkspaceScope,
} from "@/lib/api/domains/auth-api";
import type { WorkspaceState } from "@/lib/state/slices/workspace/types";
import { hasScope, SCOPE, type Scope } from "@/lib/types/team-access";

export type TokenWorkspace = Pick<
  WorkspaceState["items"][number],
  "id" | "name" | "scopes" | "office_workflow_id"
>;

export function availableManagementGrants(
  workspaces: TokenWorkspace[],
  scope: ExternalAgentWorkspaceScope,
  isAdmin: boolean,
): ExternalAgentManagementGrant[] {
  const scoped =
    scope.mode === "selected"
      ? workspaces.filter((workspace) => scope.workspace_ids.includes(workspace.id))
      : workspaces;
  const hasAnyScope = (...scopes: Scope[]) =>
    scoped.some((workspace) => scopes.some((value) => hasScope(workspace.scopes, value)));
  const available: ExternalAgentManagementGrant[] = [];
  if (hasAnyScope(SCOPE.taskWrite)) available.push("tasks");
  if (hasAnyScope(SCOPE.sessionPrompt, SCOPE.sessionControl)) available.push("sessions");
  if (
    scope.mode === "all_accessible" ||
    hasAnyScope(SCOPE.workspaceManage, SCOPE.repositoryManage)
  ) {
    available.push("workspaces");
  }
  if (
    isAdmin ||
    scoped.some(
      (workspace) =>
        workspace.office_workflow_id && hasScope(workspace.scopes, SCOPE.workspaceManage),
    )
  ) {
    available.push("agent_profiles");
  }
  return available;
}

export function canSelectManagementGrant(
  grant: ExternalAgentManagementGrant,
  available: ExternalAgentManagementGrant[],
  selected: ExternalAgentManagementGrant[],
) {
  switch (grant) {
    case "configure_execution":
      return selected.includes("workspaces") || selected.includes("agent_profiles");
    case "delete":
      return (
        selected.includes("tasks") ||
        selected.includes("workspaces") ||
        selected.includes("agent_profiles")
      );
    default:
      return available.includes(grant);
  }
}

export function validManagementSelection(
  selection: ExternalAgentManagementGrant[],
  available: ExternalAgentManagementGrant[],
): ExternalAgentManagementGrant[] {
  const base = selection.filter((grant) => available.includes(grant));
  return selection.filter((grant) => canSelectManagementGrant(grant, available, base));
}

export function deriveExternalAgentFormState({
  workspaces,
  isAdmin,
  workspaceScopeMode,
  workspaceIDs,
  access,
  grantSelection,
}: {
  workspaces: TokenWorkspace[];
  isAdmin: boolean;
  workspaceScopeMode: ExternalAgentWorkspaceScope["mode"];
  workspaceIDs: string[];
  access: ExternalAgentAccess;
  grantSelection: ExternalAgentManagementGrant[] | null;
}) {
  const externalWorkspaceScope: ExternalAgentWorkspaceScope =
    workspaceScopeMode === "selected"
      ? { mode: "selected", workspace_ids: workspaceIDs }
      : { mode: "all_accessible" };
  const availableGrants = availableManagementGrants(workspaces, externalWorkspaceScope, isAdmin);
  const managementGrants = validManagementSelection(
    grantSelection ?? availableGrants,
    availableGrants,
  );
  const hasWorkspaceReach =
    workspaceScopeMode === "selected" ? workspaceIDs.length > 0 : workspaces.length > 0;
  const canManageWithoutExistingWorkspace =
    workspaceScopeMode === "all_accessible" &&
    access === "manage" &&
    (managementGrants.includes("workspaces") ||
      (isAdmin && managementGrants.includes("agent_profiles")));
  const hasValidManagementGrants = access !== "manage" || managementGrants.length > 0;
  return {
    externalWorkspaceScope,
    availableGrants,
    managementGrants,
    hasWorkspaceReach,
    canManageWithoutExistingWorkspace,
    hasValidManagementGrants,
  };
}
