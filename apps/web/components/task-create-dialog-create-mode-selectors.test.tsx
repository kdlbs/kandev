import { render } from "@testing-library/react";
import type { ComponentProps } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CreateModeSelectors } from "./task-create-dialog-create-mode-selectors";

const captured = vi.hoisted(() => ({
  selectedRepositories: [] as unknown[],
}));

vi.mock("@/components/task-create-dialog-form-body", () => ({
  CreateEditSelectors: (props: { selectedRepositories?: unknown[] }) => {
    captured.selectedRepositories = props.selectedRepositories ?? [];
    return null;
  },
}));
vi.mock("@/components/task-create-dialog-selectors", () => ({
  AgentSelector: () => null,
  ExecutorProfileSelector: () => null,
}));
vi.mock("@/components/task-create-dialog-options", () => ({
  useAgentProfileOptions: () => ({}),
}));

afterEach(() => {
  captured.selectedRepositories = [];
});

function renderSelectors(noRepository: boolean) {
  const repositories = [{ key: "repo-row", repositoryId: "repo-1" }];
  const props = {
    isTaskStarted: false,
    agentProfileOptions: {},
    executorProfileOptions: [],
    agentProfiles: [],
    agentProfilesLoading: false,
    executorsLoading: false,
    isCreatingSession: false,
    fs: {
      agentProfileId: "profile-1",
      executorProfileId: "executor-profile-1",
      noRepository,
      repositories,
    },
    repositories: [],
    effectiveAgentProfileId: "profile-1",
    onAgentProfileChange: vi.fn(),
    onExecutorProfileChange: vi.fn(),
    workflowAgentLocked: false,
    agentCompatState: "none-compatible",
    selectedAgentProfileName: null,
    effectiveWorkflowName: null,
    executorProfileName: null,
    runnerEditable: true,
    runnerIneligibleReason: "",
  } as unknown as ComponentProps<typeof CreateModeSelectors>;
  render(<CreateModeSelectors {...props} />);
  return repositories;
}

describe("CreateModeSelectors host setup repository scope", () => {
  it("passes an empty selection in no-repository mode", () => {
    renderSelectors(true);
    expect(captured.selectedRepositories).toEqual([]);
  });

  it("keeps repository rows outside no-repository mode", () => {
    const repositories = renderSelectors(false);
    expect(captured.selectedRepositories).toEqual(repositories);
  });
});
