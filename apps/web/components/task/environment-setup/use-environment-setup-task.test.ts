import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { EnvironmentSetupSnapshot } from "@/lib/api/domains/environment-setup-api";
import {
  environmentSetupProposalForTask,
  useEnvironmentSetupPanelAutoOpen,
  useTaskEnvironmentSetup,
} from "./use-environment-setup-task";

const dock = vi.hoisted(() => ({
  removePanel: vi.fn(),
  addEnvironmentSetupPanel: vi.fn(),
  panel: { id: "environment-setup" },
  snapshot: null as EnvironmentSetupSnapshot | null,
  profileId: "profile-1",
  revisionId: "revision-1",
  createdAt: "2026-12-30T00:00:00Z",
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      taskOverview: {
        byId: {
          "task-1": {
            primaryExecutorProfileId: dock.profileId,
            primaryExecutorType: "ssh",
          },
        },
      },
    }),
}));

vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: (selector: (state: unknown) => unknown) =>
    selector({
      api: {
        getPanel: () => dock.panel,
        removePanel: dock.removePanel,
      },
      isRestoringLayout: false,
      addEnvironmentSetupPanel: dock.addEnvironmentSetupPanel,
    }),
}));

vi.mock("@/components/settings/environment-setup/use-environment-setup", () => ({
  useEnvironmentSetup: () => ({ loaded: true, snapshot: dock.snapshot }),
}));

const snapshot = {
  eligible: true,
  executor_profile_id: dock.profileId,
  open_revision: {
    id: dock.revisionId,
    executor_profile_id: dock.profileId,
    source_task_id: "task-1",
    source: "agent",
    status: "proposed",
    shared_script: "echo setup",
    repositories: [],
    required_secrets: [],
    secret_bindings: [],
    summary: "Proposal",
    digest: "digest-1",
    created_at: dock.createdAt,
    updated_at: dock.createdAt,
  },
  agent_results: [],
  history_count: 1,
} satisfies EnvironmentSetupSnapshot;

const activeSnapshotFixture = {
  ...snapshot,
  open_revision: undefined,
  active_revision: { ...snapshot.open_revision, status: "active" },
} satisfies EnvironmentSetupSnapshot;

describe("environmentSetupProposalForTask", () => {
  beforeEach(() => {
    dock.snapshot = activeSnapshotFixture;
    dock.removePanel.mockClear();
    dock.addEnvironmentSetupPanel.mockClear();
  });

  it("returns only the proposal sourced from the current task", () => {
    expect(environmentSetupProposalForTask(snapshot, "task-1")?.id).toBe(dock.revisionId);
    expect(environmentSetupProposalForTask(snapshot, "task-2")).toBeUndefined();
  });

  it("keeps the task setup panel associated after its revision is saved", () => {
    expect(environmentSetupProposalForTask(activeSnapshotFixture, "task-1")?.id).toBe(
      dock.revisionId,
    );
  });

  it("keeps the task panel mounted after its proposal becomes the active revision", () => {
    renderHook(() => useEnvironmentSetupPanelAutoOpen("task-1"));
    expect(dock.removePanel).not.toHaveBeenCalled();
    expect(dock.addEnvironmentSetupPanel).not.toHaveBeenCalled();
  });

  it.each([
    ["checking", "running"],
    ["failed", "failed"],
  ] as const)(
    "keeps a task proposal available during a %s check",
    (revisionStatus, checkStatus) => {
      dock.snapshot = {
        ...snapshot,
        open_revision: { ...snapshot.open_revision, status: revisionStatus },
        latest_check: {
          id: "check-1",
          executor_profile_id: dock.profileId,
          revision_id: dock.revisionId,
          kind: "candidate",
          status: checkStatus,
          steps: [],
          created_at: dock.createdAt,
          updated_at: dock.createdAt,
        },
      };

      const { result } = renderHook(() => useTaskEnvironmentSetup("task-1"));
      renderHook(() => useEnvironmentSetupPanelAutoOpen("task-1"));

      expect(result.current.available).toBe(true);
      expect(result.current.taskProposal?.status).toBe(revisionStatus);
      expect(dock.removePanel).not.toHaveBeenCalled();
    },
  );
});
