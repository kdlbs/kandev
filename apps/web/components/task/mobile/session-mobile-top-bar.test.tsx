import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Children, type ReactElement, type ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PhoneChatSession } from "./phone-chat-session";
import { MobileRemoteExecutorIndicator, SessionMobileTopBar } from "./session-mobile-top-bar";

const mocks = vi.hoisted(() => ({
  compact: false,
  sessionState: "IDLE",
  pendingInput: { clarification: false, permission: false },
  sessionPendingInput: { clarification: false, permission: false },
  pluginActions: undefined as unknown,
  taskActions: undefined as unknown,
  workbenchEnabled: false,
}));

const MOBILE_TASK_REQUEST_QUESTION_TEST_ID = "mobile-task-request-question";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (state: unknown) => unknown) =>
    select({
      taskSessions: { items: { "session-1": { state: mocks.sessionState } } },
      features: { workbench: mocks.workbenchEnabled },
    }),
  useOptionalAppStore: (select: (state: unknown) => unknown) =>
    select({
      taskSessions: { items: { "session-1": { state: mocks.sessionState } } },
      features: { workbench: mocks.workbenchEnabled },
    }),
}));
vi.mock("@/hooks/use-task-pending-input", () => ({
  useTaskPendingInput: () => mocks.pendingInput,
  useSessionPendingInput: () => mocks.sessionPendingInput,
}));
vi.mock("./mobile-sessions-picker", () => ({
  MobileSessionHeaderSummary: () => <span data-testid="mobile-task-session-summary" />,
}));
vi.mock("@/hooks/domains/session/use-conversation-usage", () => ({
  useConversationUsage: () => ({ totals: { event_count: 1 } }),
}));
vi.mock("@/hooks/domains/session/use-workflow-usage", () => ({
  useWorkflowUsage: () => ({ data: null }),
}));
vi.mock("@/hooks/domains/session/use-session-subscription-usage", () => ({
  useSessionSubscriptionUsage: () => false,
}));
vi.mock("../share/share-dialog", () => ({ ShareDialog: () => null }));
vi.mock("@/hooks/domains/session/use-session-git-status", () => ({
  useSessionGitStatus: () => null,
}));
vi.mock("@/hooks/domains/session/use-session-commits", () => ({
  useSessionCommits: () => ({ commits: [] }),
}));
vi.mock("@/components/gitlab/mr-topbar-button", () => ({
  MRTopbarButton: () => <button data-testid="mr-topbar-button" />,
  MRTaskLinkDialog: () => null,
}));
vi.mock("@/components/task/port-forward-dialog", () => ({
  PortForwardButton: () => <button data-testid="port-forward-button" />,
}));
vi.mock("@/components/task/task-unarchive-button", () => ({
  TaskUnarchiveButton: () => <button data-testid="task-unarchive-button" />,
}));
vi.mock("@/components/task/executor-settings-button", () => ({
  ExecutorSettingsButton: () => <button data-testid="executor-settings-button" />,
}));
vi.mock("@/components/task/remote-cloud-tooltip", () => ({
  RemoteCloudTooltip: () => <div data-testid="remote-cloud-tooltip" />,
}));
vi.mock("./use-mobile-top-bar-overflow", () => ({
  useMobileTopBarOverflow: () => ({ identityRef: { current: null }, compact: mocks.compact }),
}));
vi.mock("@/components/task/task-top-bar-plugin-actions", () => ({
  TaskTopBarPluginActions: ({ presentation }: { presentation?: string }) => (
    <div data-presentation={presentation} data-testid="task-top-bar-plugin-actions" />
  ),
  useHasTaskTopBarPluginActions: () => true,
}));
vi.mock("@/components/navigation/app-nav-sheet", () => ({
  AppNavSheet: ({
    pluginActions,
    taskActions,
  }: {
    pluginActions?: ReactNode;
    taskActions?: ReactNode | ((close: () => void) => ReactNode);
  }) => {
    mocks.pluginActions = pluginActions;
    mocks.taskActions = taskActions;
    return <button aria-label="Open navigation menu" />;
  },
}));
afterEach(() => {
  cleanup();
  mocks.sessionState = "IDLE";
  mocks.pendingInput = { clarification: false, permission: false };
  mocks.sessionPendingInput = { clarification: false, permission: false };
  mocks.compact = false;
  mocks.pluginActions = undefined;
  mocks.taskActions = undefined;
  mocks.workbenchEnabled = false;
  window.history.replaceState(null, "", "/");
});

function overflowTaskActions(): ReactElement | undefined {
  const renderTaskActions = mocks.taskActions as (close: () => void) => ReactNode;
  const fragment = renderTaskActions(() => {}) as ReactElement<{ children: ReactNode }>;
  return Children.toArray(fragment.props.children).find(
    (child) =>
      (child as ReactElement<Record<string, unknown>>).props?.["data-testid"] ===
      "mobile-topbar-overflow-actions",
  ) as ReactElement | undefined;
}

it("keeps the mobile cloud drawer trigger mounted with a fallback remote type", () => {
  render(
    <SessionMobileTopBar
      taskId="task-1"
      sessionId="session-1"
      taskTitle="Remote task"
      isRemoteExecutor
      remoteExecutorType="sprites"
      onTaskPickerClick={vi.fn()}
      taskPickerOpen={false}
    />,
  );
  expect(screen.getByTestId("executor-settings-button")).toBeTruthy();
  expect(screen.queryByTestId("remote-cloud-tooltip")).toBeNull();
});

describe("phone task navigation controls", () => {
  it.each(["local_docker", "remote_docker", "sprites", "ssh", "k8s", "plugin_remote"])(
    "uses the environment drawer for %s",
    (remoteExecutorType) => {
      render(
        <MobileRemoteExecutorIndicator
          taskId="task-1"
          sessionId="session-1"
          remoteExecutorType={remoteExecutorType}
        />,
      );

      expect(screen.getByTestId("executor-settings-button")).toBeTruthy();
      expect(screen.queryByTestId("remote-cloud-tooltip")).toBeNull();
    },
  );

  // @covers AC-UI-MOBILE-MENU-002.1, AC-UI-MOBILE-MENU-002.3
  it("opens task switching from the title and exposes its expanded state", () => {
    const onTaskPickerClick = vi.fn();
    const host = render(
      <SessionMobileTopBar
        taskTitle="Fix checkout"
        onTaskPickerClick={onTaskPickerClick}
        taskPickerOpen={false}
      />,
    );
    const title = screen.getByRole("button", { name: /Fix checkout/ });
    fireEvent.click(title);
    expect(onTaskPickerClick).toHaveBeenCalledOnce();
    expect(title.getAttribute("aria-expanded")).toBe("false");
    host.rerender(
      <SessionMobileTopBar
        taskTitle="Fix checkout"
        onTaskPickerClick={onTaskPickerClick}
        taskPickerOpen
      />,
    );
    expect(title.getAttribute("aria-expanded")).toBe("true");
  });

  // @covers AC-UI-WORKSPACE-APPS-001.1
  it("keeps the task bar's return on the scoped overview", () => {
    render(
      <SessionMobileTopBar
        taskTitle="Fix checkout"
        workspaceId="ws/1&x"
        onTaskPickerClick={vi.fn()}
        taskPickerOpen={false}
      />,
    );

    expect(screen.getByRole("link", { name: "Task overview" }).getAttribute("href")).toBe(
      "/?home=overview&workspaceId=ws%2F1%26x",
    );
  });

  it("keeps app navigation separate from task selection", () => {
    const onTaskPickerClick = vi.fn();
    render(
      <SessionMobileTopBar
        taskTitle="Fix checkout"
        onTaskPickerClick={onTaskPickerClick}
        taskPickerOpen={false}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Open navigation menu" }));
    expect(onTaskPickerClick).not.toHaveBeenCalled();
  });

  it("moves optional header actions into navigation when the title controls are squeezed", () => {
    const props = {
      taskId: "task-1",
      workspaceId: "workspace-1",
      sessionId: "session-1",
      taskTitle: "Fix checkout",
      onTaskPickerClick: vi.fn(),
      taskPickerOpen: false,
    };
    const view = render(<SessionMobileTopBar {...props} />);
    expect(screen.getByTestId("mr-topbar-button")).toBeTruthy();
    expect(screen.getByTestId("port-forward-button")).toBeTruthy();

    mocks.compact = true;
    view.rerender(<SessionMobileTopBar {...props} taskTitle="Fix checkout again" />);

    expect(screen.getByTestId("mobile-task-identity").closest("header")?.dataset.compact).toBe(
      "true",
    );
    expect(screen.queryByTestId("mr-topbar-button")).toBeNull();
    expect(screen.queryByTestId("port-forward-button")).toBeNull();

    expect(overflowTaskActions()).toBeTruthy();
  });

  it("keeps the MR control in navigation for archived compact headers", () => {
    mocks.compact = true;
    render(
      <SessionMobileTopBar
        taskId="task-1"
        workspaceId="workspace-1"
        sessionId="session-1"
        taskTitle="Archived task"
        isArchived
        onTaskPickerClick={vi.fn()}
        taskPickerOpen={false}
      />,
    );
    expect(overflowTaskActions()).toBeTruthy();
  });
});

describe("phone task context pending requests", () => {
  it("keeps the current workflow step and actionable question in the task context trigger", () => {
    mocks.pendingInput = { clarification: true, permission: false };
    render(
      <SessionMobileTopBar
        taskTitle="Fix checkout"
        workflowStepTitle="Review changes"
        onTaskPickerClick={vi.fn()}
        taskPickerOpen={false}
      />,
    );

    expect(screen.getByText("Review changes")).toBeTruthy();
    expect(screen.getByTestId(MOBILE_TASK_REQUEST_QUESTION_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId("mobile-task-picker-trigger").getAttribute("aria-label")).toMatch(
      /Question/,
    );
  });

  it("shows task requests from other sessions without repeating the selected session request", () => {
    mocks.pendingInput = { clarification: true, permission: true };
    mocks.sessionPendingInput = { clarification: true, permission: false };
    render(
      <SessionMobileTopBar
        taskTitle="Fix checkout"
        sessionId="session-1"
        onTaskPickerClick={vi.fn()}
        taskPickerOpen={false}
      />,
    );

    expect(screen.queryByTestId(MOBILE_TASK_REQUEST_QUESTION_TEST_ID)).toBeNull();
    expect(screen.getByTestId("mobile-task-request-approval")).toBeTruthy();
  });

  it("includes a selected session request in the accessible context name", () => {
    mocks.pendingInput = { clarification: true, permission: false };
    mocks.sessionPendingInput = { clarification: true, permission: false };
    render(
      <SessionMobileTopBar
        taskTitle="Fix checkout"
        sessionId="session-1"
        onTaskPickerClick={vi.fn()}
        taskPickerOpen={false}
      />,
    );

    const trigger = screen.getByTestId("mobile-task-picker-trigger");
    expect(trigger.getAttribute("aria-label")).toContain("Question");
    expect(screen.queryByTestId(MOBILE_TASK_REQUEST_QUESTION_TEST_ID)).toBeNull();
  });

  it("keeps an additional request type when the selected session has both request types", () => {
    mocks.pendingInput = { clarification: true, permission: true };
    mocks.sessionPendingInput = { clarification: true, permission: true };
    render(
      <SessionMobileTopBar
        taskTitle="Fix checkout"
        sessionId="session-1"
        onTaskPickerClick={vi.fn()}
        taskPickerOpen={false}
      />,
    );

    expect(screen.queryByTestId("mobile-task-request-approval")).toBeNull();
    expect(screen.getByTestId(MOBILE_TASK_REQUEST_QUESTION_TEST_ID)).toBeTruthy();
  });
});

describe("phone session plugin navigation", () => {
  // @covers AC-UI-MOBILE-TASK-CHROME-001.7
  it("moves session plugin actions out of the fixed header and into mobile navigation", () => {
    render(
      <SessionMobileTopBar
        taskId="task-1"
        workspaceId="workspace-1"
        sessionId="session-1"
        taskTitle="Fix checkout"
        onTaskPickerClick={vi.fn()}
        taskPickerOpen={false}
      />,
    );

    expect(screen.queryByTestId("task-top-bar-plugin-actions")).toBeNull();
    const pluginActions = mocks.pluginActions as ReactElement<{ presentation?: string }>;
    expect(pluginActions.props.presentation).toBe("mobile");
  });
});

describe("managed phone session actions", () => {
  it.each([
    { compact: false, state: "CREATED", share: false },
    { compact: true, state: "STARTING", share: false },
    { compact: true, state: "RUNNING", share: true },
    { compact: false, state: "IDLE", share: true },
  ])("shows eligible actions for $state with compact=$compact", ({ compact, state, share }) => {
    mocks.compact = compact;
    mocks.sessionState = state;
    render(
      <PhoneChatSession value="session-1">
        <SessionMobileTopBar
          taskId="task-1"
          sessionId="session-1"
          taskTitle="Fix checkout"
          onTaskPickerClick={vi.fn()}
          taskPickerOpen={false}
        />
      </PhoneChatSession>,
    );
    const actions = mocks.taskActions as (close: () => void) => ReactNode;
    render(<>{actions(vi.fn())}</>);
    expect(screen.getAllByTestId("conversation-usage-trigger")).toHaveLength(1);
    expect(screen.queryAllByTestId("share-task-button")).toHaveLength(share ? 1 : 0);
  });
});

describe("mobile back to Home from card", () => {
  it("labels the 44px back link Back to Home when workbench is on and from=card", () => {
    mocks.workbenchEnabled = true;
    window.history.replaceState(null, "", "/tasks/task-1?sessionId=session-1&from=card");
    render(
      <SessionMobileTopBar
        taskId="task-1"
        workspaceId="ws-1"
        sessionId="session-1"
        taskTitle="Card chat"
        onTaskPickerClick={vi.fn()}
        taskPickerOpen={false}
      />,
    );
    const link = screen.getByRole("link", { name: "Back to Home" });
    expect(link.className).toContain("phone-hit-area");
  });

  it("keeps the existing overview label when workbench is off", () => {
    mocks.workbenchEnabled = false;
    window.history.replaceState(null, "", "/tasks/task-1?sessionId=session-1&from=card");
    render(
      <SessionMobileTopBar
        taskId="task-1"
        workspaceId="ws-1"
        sessionId="session-1"
        taskTitle="Card chat"
        onTaskPickerClick={vi.fn()}
        taskPickerOpen={false}
      />,
    );
    expect(screen.queryByRole("link", { name: "Back to Home" })).toBeNull();
    expect(screen.getByRole("link", { name: "Task overview" })).toBeTruthy();
  });
});
