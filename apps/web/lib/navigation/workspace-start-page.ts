import type { AppState } from "@/lib/state/store";

type StartPageState = {
  features?: Partial<AppState["features"]>;
  userSettings: Pick<AppState["userSettings"], "sidebarLayoutsByWorkspace">;
};

/**
 * The card page a workspace opens on, if one is saved. The saved choice is
 * ignored, not removed, while the workbench feature is off.
 */
export function selectWorkspaceStartPageId(
  state: StartPageState,
  workspaceId: string | null | undefined,
): string | undefined {
  if (!workspaceId || !state.features?.workbench) return undefined;
  return state.userSettings.sidebarLayoutsByWorkspace?.[workspaceId]?.start_page_id;
}
