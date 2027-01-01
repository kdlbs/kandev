import { describe, expect, it, vi } from "vitest";
import {
  buildTaskLayoutProps,
  buildTaskTopBarProps,
  resolveRemoteExecutor,
} from "./task-page-inner-helpers";

type ResolvedTaskProps = ReturnType<typeof import("./task-page-content-helpers").resolveTaskProps>;

function taskProps(primaryExecutorType: string | null): ResolvedTaskProps {
  return {
    taskId: "task-1",
    workspaceId: "workspace-1",
    workflowId: "workflow-1",
    taskTitle: "Task",
    repositoryLabel: null,
    topbarRepository: null,
    workflowStepId: "step-1",
    baseBranch: "main",
    primaryExecutorType,
    projectId: null,
    issueUrl: undefined,
    issueNumber: undefined,
    isArchived: false,
  } as unknown as ResolvedTaskProps;
}

type RemoteExecutorStatus = NonNullable<Parameters<typeof resolveRemoteExecutor>[0]>;

function topBarProps(remote: RemoteExecutorStatus | null, primaryExecutorType: string | null) {
  return buildTaskTopBarProps({
    task: null,
    taskProps: taskProps(primaryExecutorType),
    actionsMenuBoardRow: null,
    workflowSteps: [],
    showDebugOverlay: false,
    onToggleDebugOverlay: vi.fn(),
    effectiveSessionId: "session-1",
    remote: resolveRemoteExecutor(remote),
    sessionWorkflowStepId: null,
    embeddedVscodeSupported: false,
    onTaskUnarchived: vi.fn(),
  });
}

function layoutProps(remote: RemoteExecutorStatus | null, primaryExecutorType: string | null) {
  return buildTaskLayoutProps({
    task: null,
    taskProps: taskProps(primaryExecutorType),
    workflowSteps: [],
    repository: null,
    effectiveSessionId: "session-1",
    initialScripts: [],
    defaultLayouts: {},
    merged: { worktreeBranch: null } as never,
    remote: resolveRemoteExecutor(remote),
    onTaskUnarchived: vi.fn(),
  });
}

describe("task page remote executor fallback", () => {
  it("keeps the cloud disclosure during session switches on a remote task", () => {
    expect(topBarProps(null, "sprites").remoteExecutorType).toBe("sprites");
    const layout = layoutProps(null, "sprites");
    expect(layout.remoteExecutorType).toBe("sprites");
    expect(layout.isRemoteExecutor).toBe(true);
  });

  it("prefers an explicit non-null session executor type over the task fallback", () => {
    const remote = { is_remote_executor: true, executor_type: "local" };
    expect(topBarProps(remote, "sprites").remoteExecutorType).toBe("local");
    expect(layoutProps(remote, "sprites").remoteExecutorType).toBe("local");
  });

  it("keeps the cloud disclosure hidden when a session reports local executor", () => {
    const remote = { is_remote_executor: false, executor_type: "local" };
    expect(topBarProps(remote, "sprites").remoteExecutorType).toBe("local");
    const layout = layoutProps(remote, "sprites");
    expect(layout.remoteExecutorType).toBe("local");
    expect(layout.isRemoteExecutor).toBe(false);
  });

  it("keeps the cloud disclosure hidden for local and worktree tasks", () => {
    expect(topBarProps(null, "worktree").remoteExecutorType).toBeNull();
    const layout = layoutProps(null, "worktree");
    expect(layout.remoteExecutorType).toBeNull();
    expect(layout.isRemoteExecutor).toBe(false);
  });
});
