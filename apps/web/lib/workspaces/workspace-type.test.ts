import { describe, expect, it } from "vitest";
import { countKanbanWorkspaces, isKanbanWorkspace, workspaceType } from "./workspace-type";

describe("workspaceType", () => {
  it("treats an Office workflow binding as Office and the legacy empty/default value as Kanban", () => {
    expect(workspaceType({ office_workflow_id: "wf-office" })).toBe("office");
    expect(workspaceType({ office_workflow_id: "" })).toBe("kanban");
    expect(workspaceType({ office_workflow_id: null })).toBe("kanban");
    expect(workspaceType({})).toBe("kanban");
  });

  it("counts only Kanban workspaces for the overview threshold", () => {
    const workspaces = [
      { office_workflow_id: "" },
      { office_workflow_id: null },
      { office_workflow_id: "wf-office" },
      { office_workflow_id: "wf-office-2" },
    ];
    expect(countKanbanWorkspaces(workspaces)).toBe(2);
    expect(isKanbanWorkspace(workspaces[0])).toBe(true);
    expect(isKanbanWorkspace(workspaces[2])).toBe(false);
  });
});
