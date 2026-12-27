import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useCallback, useState, type ComponentProps } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  AGENT_A_ID,
  AGENT_B_ID,
  DESCRIPTION_TEST_ID,
  LOCAL_DOCKER_EXECUTOR_ID,
  LOCAL_EXECUTOR_ID,
  LOCAL_PROFILE_ID,
  PROMPT_MESSAGE,
  SEND_TEST_ID,
  SSH_EXECUTOR_ID,
  SSH_PROFILE_ID,
  WORKSPACE_ID,
  WORKTREE_EXECUTOR_ID,
  WORKTREE_PROFILE_ID,
  initialDraft,
  props,
  QuickChatSetupHarness,
  quickChatSetupMockState,
  resetQuickChatSetupState,
} from "./quick-chat-setup-test-support";
import type { TaskWorkspaceSelection } from "@/components/task-create-dialog-types";
import type { FileAttachment } from "@/components/task/chat/file-attachment";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
import { QuickChatSetup } from "./quick-chat-setup";

const ENVIRONMENT_TEST_ID = "quick-chat-environment";
const PROFILE_REQUIRED_TEST_ID = "quick-chat-environment-profile-required";
const UNAVAILABLE_GUIDANCE =
  "The required executor is unavailable. In Settings > Executors, check its profiles and confirm the executor is active.";
const AMBIGUOUS_GUIDANCE =
  "Quick Chat needs one eligible host profile. In Settings > Executors, keep one matching profile; or in Workspace settings, choose a default executor with exactly one eligible profile.";

beforeEach(() => {
  resetQuickChatSetupState();
  vi.clearAllMocks();
});

afterEach(cleanup);

it("publishes the initial attachment list once while retaining draft updates", async () => {
  render(<QuickChatSetupHarness />);

  await waitFor(() => expect(props.onDraftChange).toHaveBeenCalledWith({ attachments: [] }));
  expect(props.onDraftChange).toHaveBeenCalledTimes(1);
});

it("shows the opening prompt and configuration choice", () => {
  render(<QuickChatSetupHarness />);

  expect(screen.getByText(/idea, question, or codebase/i)).toBeTruthy();
  fireEvent.click(screen.getByRole("switch", { name: "Configuration chat" }));
  expect(props.onKindChange).toHaveBeenCalledWith("config");
});

it("hides configuration mode when a configuration session already exists", () => {
  render(<QuickChatSetupHarness overrides={{ canCreateConfigurationChat: false }} />);
  expect(screen.queryByRole("switch", { name: "Configuration chat" })).toBeNull();
});

it("shows Send in the composer and waits for a prompt before starting", () => {
  render(<QuickChatSetupHarness />);

  const send = screen.getByTestId(SEND_TEST_ID) as HTMLButtonElement;
  expect(send.disabled).toBe(true);
  fireEvent.change(screen.getByTestId(DESCRIPTION_TEST_ID), {
    target: { value: PROMPT_MESSAGE },
  });
  expect(send.disabled).toBe(false);
  fireEvent.click(send);

  expect(props.onStartQuickChat).toHaveBeenCalledWith(
    AGENT_A_ID,
    [],
    expect.objectContaining({ message: PROMPT_MESSAGE, clientMessageId: expect.any(String) }),
    {
      message: PROMPT_MESSAGE,
      attachments: [],
      destination: { executorId: LOCAL_EXECUTOR_ID, profileId: LOCAL_PROFILE_ID },
      workspaceSources: [],
    },
  );
});

it("uses the configured chat submit key and keeps modified or composing Enter in the draft", async () => {
  quickChatSetupMockState.chatSubmitKey = "cmd_enter";
  render(<QuickChatSetupHarness />);
  const input = screen.getByTestId(DESCRIPTION_TEST_ID);
  fireEvent.change(input, { target: { value: PROMPT_MESSAGE } });

  fireEvent.keyDown(input, { key: "Enter" });
  fireEvent.keyDown(input, { key: "Enter", ctrlKey: true, shiftKey: true });
  fireEvent.keyDown(input, { key: "Enter", ctrlKey: true, altKey: true });
  fireEvent.keyDown(input, { key: "Enter", ctrlKey: true, repeat: true });
  fireEvent.keyDown(input, { key: "Enter", ctrlKey: true, isComposing: true, keyCode: 229 });

  expect(props.onStartQuickChat).not.toHaveBeenCalled();

  fireEvent.keyDown(input, { key: "Enter", ctrlKey: true });
  await waitFor(() => expect(props.onStartQuickChat).toHaveBeenCalledOnce());
  expect(props.onStartQuickChat).toHaveBeenCalledWith(
    AGENT_A_ID,
    [],
    expect.objectContaining({ message: PROMPT_MESSAGE }),
    {
      message: PROMPT_MESSAGE,
      attachments: [],
      destination: { executorId: LOCAL_EXECUTOR_ID, profileId: LOCAL_PROFILE_ID },
      workspaceSources: [],
    },
  );
});

it("blocks button and keyboard submission while a creation is unresolved", async () => {
  quickChatSetupMockState.chatSubmitKey = "cmd_enter";
  render(
    <QuickChatSetupHarness
      overrides={{
        pendingCreation: {
          creationId: "pending-creation",
          clientMessageId: "pending-message",
          message: PROMPT_MESSAGE,
          attachments: [],
          agentProfileId: AGENT_A_ID,
          repositories: [],
          runtimeId: "runtime-1",
          state: "unknown",
          messageAttempted: false,
        },
        draft: { ...initialDraft, message: PROMPT_MESSAGE },
      }}
    />,
  );

  const send = screen.getByTestId(SEND_TEST_ID) as HTMLButtonElement;
  expect(send.disabled).toBe(true);

  fireEvent.keyDown(screen.getByTestId(DESCRIPTION_TEST_ID), { key: "Enter", ctrlKey: true });

  expect(props.onStartQuickChat).not.toHaveBeenCalled();
  expect(props.onRetryCreation).not.toHaveBeenCalled();
});

it("keeps an uncertain submission identity when Enter is pressed again", async () => {
  quickChatSetupMockState.chatSubmitKey = "cmd_enter";
  const creationId = "uncertain-creation-id";
  let acceptedMessageId = "";
  const start: ComponentProps<typeof QuickChatSetup>["onStartQuickChat"] = async (
    _agentId,
    _repositories,
    payload,
  ) => {
    props.onStartQuickChat("agent-a", [], payload, { message: PROMPT_MESSAGE, attachments: [] });
    acceptedMessageId = payload.clientMessageId ?? "";
    return false;
  };
  function Harness() {
    const [pendingCreation, setPendingCreation] = useState<NonNullable<
      ComponentProps<typeof QuickChatSetup>["pendingCreation"]
    > | null>(null);
    const [draft, setDraft] = useState({ ...initialDraft, message: PROMPT_MESSAGE });
    const handleDraftChange = useCallback((patch: Partial<QuickChatSetupDraft>) => {
      setDraft((current) => ({ ...current, ...patch }));
    }, []);
    const onStart = useCallback<ComponentProps<typeof QuickChatSetup>["onStartQuickChat"]>(
      async (agentId, repositories, payload, capturedDraft) => {
        const accepted = await start(agentId, repositories, payload, capturedDraft);
        setPendingCreation({
          creationId,
          clientMessageId: payload.clientMessageId ?? "",
          message: payload.message,
          attachments: [],
          agentProfileId: agentId,
          repositories,
          runtimeId: "runtime-1",
          state: "unknown",
          messageAttempted: false,
        });
        return accepted;
      },
      [],
    );
    return (
      <QuickChatSetup
        {...props}
        draft={draft}
        pendingCreation={pendingCreation}
        onDraftChange={handleDraftChange}
        onStartQuickChat={onStart}
      />
    );
  }
  render(<Harness />);
  const input = screen.getByTestId(DESCRIPTION_TEST_ID);

  fireEvent.keyDown(input, { key: "Enter", ctrlKey: true });
  await waitFor(() => expect(props.onStartQuickChat).toHaveBeenCalledOnce());
  expect((screen.getByTestId(SEND_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
  fireEvent.keyDown(input, { key: "Enter", ctrlKey: true });

  expect(props.onStartQuickChat).toHaveBeenCalledTimes(1);
  expect(acceptedMessageId).toEqual(expect.any(String));
  expect(screen.getByText(/Retry creation/i)).toBeTruthy();
});

it("delivers staged attachments with the opening message", () => {
  const attachment: FileAttachment = {
    id: "attachment-row",
    attachmentId: "staged-attachment",
    mimeType: "image/png",
    fileName: "diagram.png",
    size: 8,
    isImage: true,
    deliveryMode: "prompt",
    uploadStatus: "ready",
  };
  render(
    <QuickChatSetupHarness overrides={{ draft: { ...initialDraft, attachments: [attachment] } }} />,
  );
  fireEvent.change(screen.getByTestId(DESCRIPTION_TEST_ID), {
    target: { value: "Explain this image" },
  });
  fireEvent.click(screen.getByTestId(SEND_TEST_ID));

  expect(props.onStartQuickChat).toHaveBeenCalledWith(
    AGENT_A_ID,
    [],
    expect.objectContaining({
      message: "Explain this image",
      attachments: [
        expect.objectContaining({ attachment_id: "staged-attachment", name: "diagram.png" }),
      ],
    }),
    {
      message: "Explain this image",
      attachments: [attachment],
      destination: { executorId: LOCAL_EXECUTOR_ID, profileId: LOCAL_PROFILE_ID },
      workspaceSources: [],
    },
  );
});

it("keeps the opening draft available when creation fails so the user can retry", async () => {
  props.onStartQuickChat.mockResolvedValueOnce(false).mockResolvedValueOnce(true);
  render(<QuickChatSetupHarness />);
  const editor = screen.getByTestId(DESCRIPTION_TEST_ID);
  const send = screen.getByTestId(SEND_TEST_ID);
  fireEvent.change(editor, { target: { value: "Retry this opening prompt" } });

  fireEvent.click(send);
  await waitFor(() => expect(props.onStartQuickChat).toHaveBeenCalledTimes(1));
  expect((editor as HTMLTextAreaElement).value).toBe("Retry this opening prompt");
  expect((send as HTMLButtonElement).disabled).toBe(false);

  fireEvent.click(send);
  await waitFor(() => expect(props.onStartQuickChat).toHaveBeenCalledTimes(2));
  expect(props.onStartQuickChat.mock.calls[1]?.[2]).toMatchObject({
    message: "Retry this opening prompt",
  });
});

describe("QuickChatSetup responsive hook order", () => {
  it("stays stable when the Send button changes touch mode", () => {
    const view = render(<QuickChatSetupHarness />);
    const send = () => screen.getByTestId(SEND_TEST_ID);

    quickChatSetupMockState.touchDrawer = true;
    view.rerender(<QuickChatSetupHarness />);
    expect(send().className).toContain("h-11 w-11");

    quickChatSetupMockState.touchDrawer = false;
    view.rerender(<QuickChatSetupHarness />);
    expect(send().className).toContain("h-7 w-7");
  });
});

const repositorySource: TaskWorkspaceSelection = {
  kind: "local",
  key: "repo-1",
  repositoryId: "repo-1",
  branch: "main",
};

function configureRemoteProfile() {
  quickChatSetupMockState.executors.push({
    id: SSH_EXECUTOR_ID,
    type: "ssh",
    name: "SSH",
    status: "active",
    profiles: [
      {
        id: SSH_PROFILE_ID,
        name: "build-box",
        executor_id: SSH_EXECUTOR_ID,
        executor_type: "ssh",
        executor_name: "SSH",
      },
    ],
  });
}

function setRepositorySources() {
  quickChatSetupMockState.sourceSelections = [repositorySource];
  quickChatSetupMockState.sourceRepositories = [
    { id: "repo-1", local_path: "/tmp/repo-1", default_branch: "main" },
  ];
}

function environmentDescription() {
  const trigger = screen.getByTestId(ENVIRONMENT_TEST_ID);
  const id = trigger.getAttribute("aria-describedby");
  return id ? (document.getElementById(id)?.textContent ?? "") : "";
}

function fillPromptAndSend() {
  fireEvent.change(screen.getByTestId(DESCRIPTION_TEST_ID), {
    target: { value: PROMPT_MESSAGE },
  });
  fireEvent.click(screen.getByTestId(SEND_TEST_ID));
}

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.9 waits for the catalog and counts only visible configured remote profiles", () => {
  configureRemoteProfile();
  quickChatSetupMockState.executorsLoaded = false;
  const view = render(<QuickChatSetupHarness />);
  expect(screen.queryByTestId(ENVIRONMENT_TEST_ID)).toBeNull();

  quickChatSetupMockState.executorsLoaded = true;
  view.rerender(<QuickChatSetupHarness />);
  expect(screen.getByTestId(ENVIRONMENT_TEST_ID)).toBeTruthy();
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.9 counts a configured Local Docker profile", () => {
  quickChatSetupMockState.executors = quickChatSetupMockState.executors.map((executor) =>
    executor.id === LOCAL_DOCKER_EXECUTOR_ID
      ? {
          ...executor,
          profiles: [
            {
              id: "docker-profile",
              name: "Default",
              executor_id: LOCAL_DOCKER_EXECUTOR_ID,
              executor_type: "local_docker",
              executor_name: "Local Docker",
            },
          ],
        }
      : executor,
  );
  render(<QuickChatSetupHarness />);
  expect(screen.getByTestId(ENVIRONMENT_TEST_ID)).toBeTruthy();
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.9 ignores seed entries and providers without profiles", () => {
  quickChatSetupMockState.executors = quickChatSetupMockState.executors.map((executor) =>
    executor.id === LOCAL_DOCKER_EXECUTOR_ID
      ? {
          ...executor,
          provider: { plugin_id: "fixture", key: "docker" },
        }
      : executor,
  );
  render(<QuickChatSetupHarness />);
  expect(screen.queryByTestId(ENVIRONMENT_TEST_ID)).toBeNull();
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 hides Environment for a configuration chat even with a remote profile", () => {
  configureRemoteProfile();
  render(
    <QuickChatSetupHarness
      overrides={{
        kind: "config",
        draft: { ...initialDraft, agentProfileId: AGENT_B_ID },
      }}
    />,
  );
  expect(screen.queryByTestId(ENVIRONMENT_TEST_ID)).toBeNull();
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 uses Local for an empty draft with the chooser hidden", async () => {
  render(<QuickChatSetupHarness />);
  expect(screen.queryByTestId(ENVIRONMENT_TEST_ID)).toBeNull();
  fillPromptAndSend();

  await waitFor(() => expect(props.onStartQuickChat).toHaveBeenCalledOnce());
  expect(props.onStartQuickChat).toHaveBeenCalledWith(
    AGENT_A_ID,
    [],
    expect.objectContaining({ message: PROMPT_MESSAGE }),
    expect.objectContaining({
      destination: { executorId: LOCAL_EXECUTOR_ID, profileId: LOCAL_PROFILE_ID },
      workspaceSources: [],
    }),
  );
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 AC-TASKS-QUICK-CHAT-SETUP-004.8 defaults repository drafts to Worktree even with a remembered remote environment", async () => {
  configureRemoteProfile();
  setRepositorySources();
  quickChatSetupMockState.quickChatLastUsedByWorkspace = {
    [WORKSPACE_ID]: {
      agentProfileId: AGENT_A_ID,
      executorId: SSH_EXECUTOR_ID,
      executorProfileId: SSH_PROFILE_ID,
      workspaceSources: [],
    },
  };
  render(
    <QuickChatSetupHarness
      overrides={{
        draft: {
          ...initialDraft,
          repositoriesExplicit: true,
          workspaceSources: [repositorySource],
        },
      }}
    />,
  );

  expect(screen.getByTestId(ENVIRONMENT_TEST_ID)).toBeTruthy();
  expect(environmentDescription()).toBe("Worktree");
  fillPromptAndSend();

  await waitFor(() => expect(props.onStartQuickChat).toHaveBeenCalledOnce());
  expect(props.onStartQuickChat).toHaveBeenCalledWith(
    AGENT_A_ID,
    [],
    expect.objectContaining({ message: PROMPT_MESSAGE }),
    expect.objectContaining({
      destination: { executorId: WORKTREE_EXECUTOR_ID, profileId: WORKTREE_PROFILE_ID },
      workspaceSources: [expect.objectContaining({ kind: "repository", repository_id: "repo-1" })],
    }),
  );
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-004.8 keeps a compatible explicit Local choice for repository drafts", async () => {
  configureRemoteProfile();
  setRepositorySources();
  render(
    <QuickChatSetupHarness
      overrides={{
        draft: {
          ...initialDraft,
          repositoriesExplicit: true,
          workspaceSources: [repositorySource],
          destination: { executorId: LOCAL_EXECUTOR_ID, profileId: LOCAL_PROFILE_ID },
          destinationExplicit: true,
        },
      }}
    />,
  );

  expect(screen.getByTestId(ENVIRONMENT_TEST_ID)).toBeTruthy();
  expect(environmentDescription()).toBe("Local");
  fillPromptAndSend();

  await waitFor(() => expect(props.onStartQuickChat).toHaveBeenCalledOnce());
  expect(props.onStartQuickChat).toHaveBeenCalledWith(
    AGENT_A_ID,
    [],
    expect.objectContaining({ message: PROMPT_MESSAGE }),
    expect.objectContaining({
      destination: { executorId: LOCAL_EXECUTOR_ID, profileId: LOCAL_PROFILE_ID },
    }),
  );
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 AC-TASKS-QUICK-CHAT-SETUP-004.8 blocks Send with recovery guidance when Worktree is unavailable", () => {
  setRepositorySources();
  quickChatSetupMockState.executors = quickChatSetupMockState.executors.map((executor) =>
    executor.id === WORKTREE_EXECUTOR_ID ? { ...executor, profiles: [] } : executor,
  );
  render(
    <QuickChatSetupHarness
      overrides={{
        draft: {
          ...initialDraft,
          message: PROMPT_MESSAGE,
          repositoriesExplicit: true,
          workspaceSources: [repositorySource],
        },
      }}
    />,
  );

  expect(screen.queryByTestId(ENVIRONMENT_TEST_ID)).toBeNull();
  expect((screen.getByTestId(SEND_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
  expect(screen.getByTestId(PROFILE_REQUIRED_TEST_ID).textContent).toBe(
    "Add a profile for this executor in Settings > Executors.",
  );
  expect((screen.getByTestId(DESCRIPTION_TEST_ID) as HTMLTextAreaElement).value).toBe(
    PROMPT_MESSAGE,
  );
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 blocks Send with unavailable guidance for a disabled Worktree profile", () => {
  setRepositorySources();
  quickChatSetupMockState.disabledProfileIds = [WORKTREE_PROFILE_ID];
  render(
    <QuickChatSetupHarness
      overrides={{
        draft: {
          ...initialDraft,
          message: PROMPT_MESSAGE,
          repositoriesExplicit: true,
          workspaceSources: [repositorySource],
        },
      }}
    />,
  );

  expect((screen.getByTestId(SEND_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
  expect(screen.getByTestId(PROFILE_REQUIRED_TEST_ID).textContent).toBe(UNAVAILABLE_GUIDANCE);
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 blocks Send with ambiguity guidance when Worktree profiles are ambiguous", () => {
  setRepositorySources();
  quickChatSetupMockState.workspaceDefaultExecutorId = WORKTREE_EXECUTOR_ID;
  quickChatSetupMockState.executors = quickChatSetupMockState.executors.map((executor) =>
    executor.id === WORKTREE_EXECUTOR_ID
      ? {
          ...executor,
          profiles: [
            { ...executor.profiles[0], id: "worktree-a", name: "Review A" },
            { ...executor.profiles[0], id: "worktree-b", name: "Review B" },
          ],
        }
      : executor,
  );
  render(
    <QuickChatSetupHarness
      overrides={{
        draft: {
          ...initialDraft,
          message: PROMPT_MESSAGE,
          repositoriesExplicit: true,
          workspaceSources: [repositorySource],
        },
      }}
    />,
  );

  expect((screen.getByTestId(SEND_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
  expect(screen.getByTestId(PROFILE_REQUIRED_TEST_ID).textContent).toBe(AMBIGUOUS_GUIDANCE);
});

describe("QuickChatSetup launch errors", () => {
  it("shows configuration launch failures beside the shared prompt", () => {
    render(
      <QuickChatSetupHarness
        overrides={{
          kind: "config",
          configurationError: "Launch failed",
          draft: { ...initialDraft, agentProfileId: AGENT_B_ID },
        }}
      />,
    );
    expect(screen.getByRole("alert").textContent).toContain("Launch failed");
  });

  it("shows ordinary chat creation failures beside the retained prompt", () => {
    render(
      <QuickChatSetupHarness
        overrides={{
          quickChatError: "Quick Chat could not start",
          draft: { ...initialDraft, message: "Keep this request for retry" },
        }}
      />,
    );

    expect(screen.getByRole("alert").textContent).toContain("Quick Chat could not start");
    expect(screen.getByTestId(DESCRIPTION_TEST_ID)).toHaveProperty(
      "value",
      "Keep this request for retry",
    );
  });

  it("keeps the opening prompt and Send available after a creation failure", () => {
    const error = "Could not connect to workspace repository.";
    render(
      <QuickChatSetupHarness
        overrides={{
          quickChatError: error,
          draft: { ...initialDraft, message: "Retained request" },
        }}
      />,
    );

    expect(screen.getByTestId("quick-chat-setup-error")).toBeTruthy();
    expect(screen.getByText(error)).toBeTruthy();
    expect(screen.getByTestId(DESCRIPTION_TEST_ID)).toHaveProperty("value", "Retained request");
    expect((screen.getByTestId(SEND_TEST_ID) as HTMLButtonElement).disabled).toBe(false);
  });
});
