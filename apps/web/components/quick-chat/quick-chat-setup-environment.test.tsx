import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  AGENT_A_ID,
  DESCRIPTION_TEST_ID,
  LOCAL_EXECUTOR_ID,
  LOCAL_EXECUTOR_TYPE,
  LOCAL_PROFILE_ID,
  PROMPT_MESSAGE,
  SEND_TEST_ID,
  WORKTREE_EXECUTOR_ID,
  initialDraft,
  props,
  QuickChatSetupHarness,
  quickChatSetupMockState,
  resetQuickChatSetupState,
} from "./quick-chat-setup-test-support";

const ENVIRONMENT_TEST_ID = "quick-chat-environment";
const repositorySource = {
  kind: "local" as const,
  key: "repo-1",
  repositoryId: "repo-1",
  branch: "main",
};

function setRepositorySources() {
  quickChatSetupMockState.sourceSelections = [repositorySource];
  quickChatSetupMockState.sourceRepositories = [
    { id: "repo-1", local_path: "/tmp/repo-1", default_branch: "main" },
  ];
}

function renderRepositoryDraft(message?: string) {
  render(
    <QuickChatSetupHarness
      overrides={{
        draft: {
          ...initialDraft,
          ...(message ? { message } : {}),
          repositoriesExplicit: true,
          workspaceSources: [repositorySource],
        },
      }}
    />,
  );
}

function fillPromptAndSend() {
  fireEvent.change(screen.getByTestId(DESCRIPTION_TEST_ID), {
    target: { value: PROMPT_MESSAGE },
  });
  fireEvent.click(screen.getByTestId(SEND_TEST_ID));
}

beforeEach(() => {
  resetQuickChatSetupState();
  vi.clearAllMocks();
});

afterEach(cleanup);

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 selects an active Worktree alternative when an inactive executor has the named profile", async () => {
  setRepositorySources();
  quickChatSetupMockState.executors = [
    {
      id: LOCAL_EXECUTOR_ID,
      type: LOCAL_EXECUTOR_TYPE,
      name: "Local",
      status: "active",
      profiles: [
        {
          id: LOCAL_PROFILE_ID,
          name: "Local",
          executor_id: LOCAL_EXECUTOR_ID,
          executor_type: LOCAL_EXECUTOR_TYPE,
          executor_name: "Local",
        },
      ],
    },
    {
      id: "inactive-worktree",
      type: "worktree",
      name: "Old Worktree",
      status: "inactive",
      profiles: [
        {
          id: "inactive-worktree-profile",
          name: "Worktree",
          executor_id: "inactive-worktree",
          executor_type: "worktree",
          executor_name: "Old Worktree",
        },
      ],
    },
    {
      id: "active-worktree",
      type: "worktree",
      name: "Worktree",
      status: "active",
      profiles: [
        {
          id: "active-worktree-profile",
          name: "Review",
          executor_id: "active-worktree",
          executor_type: "worktree",
          executor_name: "Worktree",
        },
      ],
    },
  ];
  renderRepositoryDraft();
  fillPromptAndSend();

  await waitFor(() => expect(props.onStartQuickChat).toHaveBeenCalledOnce());
  expect(props.onStartQuickChat).toHaveBeenCalledWith(
    AGENT_A_ID,
    [],
    expect.objectContaining({ message: PROMPT_MESSAGE }),
    expect.objectContaining({
      destination: { executorId: "active-worktree", profileId: "active-worktree-profile" },
    }),
  );
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 blocks Send with recovery guidance when all required host executors are inactive", () => {
  setRepositorySources();
  quickChatSetupMockState.executors = quickChatSetupMockState.executors.map((executor) =>
    executor.id === WORKTREE_EXECUTOR_ID ? { ...executor, status: "inactive" } : executor,
  );
  renderRepositoryDraft(PROMPT_MESSAGE);

  expect(screen.queryByTestId(ENVIRONMENT_TEST_ID)).toBeNull();
  expect((screen.getByTestId(SEND_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
  expect(screen.getByTestId("quick-chat-environment-profile-required").textContent).toBe(
    "The required executor is unavailable. In Settings > Executors, check its profiles and confirm the executor is active.",
  );
  expect((screen.getByTestId(DESCRIPTION_TEST_ID) as HTMLTextAreaElement).value).toBe(
    PROMPT_MESSAGE,
  );
});
