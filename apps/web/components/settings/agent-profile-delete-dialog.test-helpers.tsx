import { render } from "@testing-library/react";
import { StateProvider } from "@/components/state-provider";
import type { AgentProfileDeleteConflict } from "@/lib/types/agent-profile-errors";
import { AgentProfileDeleteConflictDialog } from "./agent-profile-delete-dialog";

// i18n-exempt: English-locale test fixture, never rendered as product copy.
export const PROFILE_NAME = "Code reviewer";
export const TASK_ONE_ID = "task-1";
export const TASK_TWO_ID = "task-2";
// i18n-exempt: English-locale test fixture, never rendered as product copy.
export const ARCHIVE_LABEL = "Also archive these tasks";

// i18n-exempt: English-locale test fixture, never rendered as product copy.
const WORKSPACE_NAME = "Office Workspace";
const FIXTURE_TIMESTAMP = "2026-01-01T00:00:00.000Z";

export function renderConflictDialog(
  conflict: AgentProfileDeleteConflict | null,
  extraWorkspaces: Array<{ id: string; name: string }> = [],
  onConfirm: (archiveTasks: boolean) => void | Promise<void> = () => {},
  profileName = PROFILE_NAME,
  options: {
    isBusy?: boolean;
    archiveProgress?: { current: number; total: number } | null;
    failedTaskIds?: string[];
    onOpenChange?: (open: boolean) => void;
  } = {},
) {
  return render(
    <StateProvider
      initialState={{
        workspaces: {
          activeId: "ws-1",
          items: [
            {
              id: "ws-1",
              name: WORKSPACE_NAME,
              owner_id: "user-1",
              created_at: FIXTURE_TIMESTAMP,
              updated_at: FIXTURE_TIMESTAMP,
            },
            ...extraWorkspaces.map((workspace) => ({
              id: workspace.id,
              name: workspace.name,
              owner_id: "user-1",
              created_at: FIXTURE_TIMESTAMP,
              updated_at: FIXTURE_TIMESTAMP,
            })),
          ],
        },
        settingsAgents: {
          items: [
            {
              id: "codex-acp",
              name: "Codex",
              supports_mcp: false,
              profiles: [],
              created_at: FIXTURE_TIMESTAMP,
              updated_at: FIXTURE_TIMESTAMP,
            },
          ],
        },
      }}
    >
      <AgentProfileDeleteConflictDialog
        conflict={conflict}
        profileName={profileName}
        onOpenChange={options.onOpenChange ?? (() => {})}
        onConfirm={onConfirm}
        isBusy={options.isBusy}
        archiveProgress={options.archiveProgress}
        failedTaskIds={options.failedTaskIds}
      />
    </StateProvider>,
  );
}
