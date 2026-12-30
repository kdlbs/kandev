import { useState } from "react";
import type { WorkspaceState } from "@/lib/state/slices";
import type { SavedState } from "./workspace-edit-save";

type Workspace = WorkspaceState["items"][number];

export function useWorkspaceGeneralDraft(workspace: Workspace, saved: SavedState) {
  const [workspaceNameDraft, setWorkspaceNameDraft] = useState(workspace.name ?? "");
  const [defaultExecutorId, setDefaultExecutorId] = useState(workspace.default_executor_id ?? "");
  const [defaultAgentProfileId, setDefaultAgentProfileId] = useState(
    workspace.default_agent_profile_id ?? "",
  );
  const isDirty =
    workspaceNameDraft.trim() !== saved.name ||
    defaultExecutorId !== saved.executorId ||
    defaultAgentProfileId !== saved.agentProfileId;
  return {
    workspaceNameDraft,
    setWorkspaceNameDraft,
    defaultExecutorId,
    setDefaultExecutorId,
    defaultAgentProfileId,
    setDefaultAgentProfileId,
    isDirty,
    rebase(latest: SavedState) {
      setWorkspaceNameDraft((draft) => (draft.trim() === saved.name ? latest.name : draft));
      setDefaultExecutorId((draft) => (draft === saved.executorId ? latest.executorId : draft));
      setDefaultAgentProfileId((draft) =>
        draft === saved.agentProfileId ? latest.agentProfileId : draft,
      );
    },
  };
}
