import { useAppStore } from "@/components/state-provider";
import {
  canCreateTeamResource,
  canManageProtectedResource,
  canManageWorkspaceResource,
} from "@/lib/auth/workspace-resource-management";

/** Workspace management controls mirror safe server-projected resource capabilities. */
export function useWorkspaceResourceManagement(workspaceId?: string) {
  const authDisabled = useAppStore((s) => s.auth.mode === "disabled");
  const scopes = useAppStore((s) => s.workspaces.items.find((w) => w.id === workspaceId)?.scopes);
  return {
    canCreate: canCreateTeamResource(authDisabled, scopes),
    canManage: (resource?: { can_manage?: boolean } | null) =>
      canManageWorkspaceResource(authDisabled, scopes, resource),
    /** Owner-protected authority, for configuration that is never team-managed. */
    canManageProtected: () => canManageProtectedResource(authDisabled, scopes),
  };
}
