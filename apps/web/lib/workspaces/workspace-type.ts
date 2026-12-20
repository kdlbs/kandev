export type WorkspaceType = "kanban" | "office";

type WorkspaceTypeItem = {
  office_workflow_id?: string | null;
};

/** The canonical workspace type: an Office workflow binding selects Office. */
export function workspaceType(workspace: WorkspaceTypeItem | null | undefined): WorkspaceType {
  return workspace?.office_workflow_id ? "office" : "kanban";
}

export function isKanbanWorkspace(workspace: WorkspaceTypeItem | null | undefined): boolean {
  return workspaceType(workspace) === "kanban";
}

export function countKanbanWorkspaces(workspaces: readonly WorkspaceTypeItem[]): number {
  return workspaces.reduce((count, workspace) => count + (isKanbanWorkspace(workspace) ? 1 : 0), 0);
}
