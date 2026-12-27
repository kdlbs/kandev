import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { Message } from "@/lib/types/http";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { WorkloadActivity } from "./workload-activity";

const SESSION_ID = "session-1";
const SOURCE_CALL_ID = "child-a";
const OTHER_CALL_ID = "child-other";
const ACTIVITY_TEST_ID = "background-work-activity";
const ACTIVITY_ERROR_TEST_ID = "background-work-activity-error";

const retryHistoryMock = vi.fn();
const loadOlderMock = vi.fn();
const useWorkloadActivityHistoryMock = vi.fn();

let mockMessages: Message[] = [];
let mockLoading = false;
let mockFailed = false;
let mockHasOlder = false;
const worktree = "/mock/worktree";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (state: unknown) => unknown) =>
    select({ taskSessions: { items: { [SESSION_ID]: { workspace_path: worktree } } } }),
}));

vi.mock("@/hooks/domains/session/use-workload-activity-history", () => ({
  useWorkloadActivityHistory: (sessionId: string, callId: string) => {
    useWorkloadActivityHistoryMock(sessionId, callId);
    return {
      messages: mockMessages,
      sourceCardLoaded: mockMessages.some((message) => message.metadata?.tool_call_id === callId),
      loading: mockLoading,
      failed: mockFailed,
      hasOlder: mockHasOlder,
      retry: retryHistoryMock,
      loadOlder: loadOlderMock,
    };
  },
}));

vi.mock("@/components/task/chat/message-renderer", () => ({
  MessageRenderer: ({
    comment,
    childrenByParentToolCallId,
    worktreePath,
  }: {
    comment: Message;
    childrenByParentToolCallId?: Map<string, Message[]>;
    worktreePath?: string;
  }) => {
    const callId = (comment.metadata as { tool_call_id?: string } | undefined)?.tool_call_id;
    const nested = callId ? (childrenByParentToolCallId?.get(callId) ?? []) : [];
    return (
      <div data-testid={`rendered-activity-${comment.id}`} data-worktree={worktreePath}>
        <span>{comment.content}</span>
        {nested.map((child) => (
          <div key={child.id} data-testid={`rendered-nested-${child.id}`}>
            {child.content}
          </div>
        ))}
      </div>
    );
  },
}));

function makeMessage(id: string, content: string, metadata: Record<string, unknown> = {}): Message {
  return {
    id,
    session_id: SESSION_ID,
    task_id: "task-1",
    author_type: "agent",
    type: "tool_call",
    content,
    metadata,
    created_at: "2026-12-27T10:00:00Z",
  } as Message;
}

function makeWorkload(overrides: Partial<WorkloadRunObservation> = {}): WorkloadRunObservation {
  return {
    work_id: "work-1",
    run_id: "work-1",
    kind: "subagent",
    title: "Check",
    state: "running",
    source_call_id: SOURCE_CALL_ID,
    capabilities: {
      discovery: "events_only",
      output: "stream",
      transcript: true,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    },
    revision: 1,
    ...overrides,
  };
}

function resetActivityTestState() {
  vi.clearAllMocks();
  mockMessages = [];
  mockLoading = false;
  mockFailed = false;
  mockHasOlder = false;
}

describe("WorkloadActivity selection", () => {
  beforeEach(resetActivityTestState);
  afterEach(cleanup);

  it("renders only matching child messages and keeps nested children available", () => {
    mockMessages = [
      makeMessage("card-a", "Check", { tool_call_id: SOURCE_CALL_ID }),
      makeMessage("tool-a", "Read a.txt", {
        tool_call_id: "tool-a",
        parent_tool_call_id: SOURCE_CALL_ID,
      }),
      makeMessage("nested-card", "Nested review", {
        tool_call_id: "nested-1",
        parent_tool_call_id: SOURCE_CALL_ID,
      }),
      makeMessage("nested-tool", "Grep callers", {
        tool_call_id: "nested-tool-1",
        parent_tool_call_id: "nested-1",
      }),
      makeMessage("other-tool", "Unrelated tool", {
        tool_call_id: "other-1",
        parent_tool_call_id: OTHER_CALL_ID,
      }),
    ];

    render(<WorkloadActivity sessionId={SESSION_ID} workload={makeWorkload()} />);

    expect(screen.getByTestId(ACTIVITY_TEST_ID)).toBeTruthy();
    expect(screen.getByText("Activity")).toBeTruthy();
    expect(screen.getByTestId("rendered-activity-tool-a").textContent).toContain("Read a.txt");
    expect(screen.getByTestId("rendered-activity-tool-a").dataset.worktree).toBe(worktree);
    expect(screen.getByTestId("rendered-nested-nested-tool").textContent).toContain("Grep callers");
    expect(screen.queryByTestId("rendered-activity-other-tool")).toBeNull();
    expect(screen.queryByTestId("background-work-activity-load-older")).toBeNull();
  });

  it("skips subscription and renders nothing without transcript capability or source call", () => {
    const { rerender } = render(
      <WorkloadActivity
        sessionId={SESSION_ID}
        workload={makeWorkload({
          capabilities: {
            discovery: "events_only",
            output: "stream",
            transcript: false,
            parentage: false,
            reasoning_summary: false,
            attributable_usage: false,
          },
        })}
      />,
    );
    expect(screen.queryByTestId(ACTIVITY_TEST_ID)).toBeNull();
    expect(useWorkloadActivityHistoryMock).not.toHaveBeenCalled();

    rerender(
      <WorkloadActivity sessionId={SESSION_ID} workload={makeWorkload({ kind: "shell" })} />,
    );
    expect(screen.queryByTestId(ACTIVITY_TEST_ID)).toBeNull();

    rerender(
      <WorkloadActivity
        sessionId={SESSION_ID}
        workload={makeWorkload({ source_call_id: undefined })}
      />,
    );
    expect(screen.queryByTestId(ACTIVITY_TEST_ID)).toBeNull();
    expect(useWorkloadActivityHistoryMock).not.toHaveBeenCalled();
  });

  it("omits the section when the source card is loaded with no children", () => {
    mockMessages = [makeMessage("card-a", "Check", { tool_call_id: SOURCE_CALL_ID })];
    render(<WorkloadActivity sessionId={SESSION_ID} workload={makeWorkload()} />);
    expect(screen.queryByTestId(ACTIVITY_TEST_ID)).toBeNull();
  });
});

describe("WorkloadActivity history states", () => {
  beforeEach(resetActivityTestState);
  afterEach(cleanup);

  it("offers older history when the source card is missing", () => {
    mockMessages = [makeMessage("recent", "Recent tool", { tool_call_id: "recent-1" })];
    mockHasOlder = true;

    render(<WorkloadActivity sessionId={SESSION_ID} workload={makeWorkload()} touchTargets />);

    const loadOlder = screen.getByTestId("background-work-activity-load-older");
    expect(loadOlder.textContent).toBe("Load older messages");
    expect(loadOlder.className).toContain("min-h-11");
    fireEvent.click(loadOlder);
    expect(loadOlderMock).toHaveBeenCalledOnce();
  });

  it("shows loading and failure states separately from empty activity", () => {
    mockLoading = true;

    const { rerender } = render(
      <WorkloadActivity sessionId={SESSION_ID} workload={makeWorkload()} />,
    );
    expect(screen.getByTestId("background-work-activity-loading")).toBeTruthy();
    expect(screen.queryByTestId(ACTIVITY_ERROR_TEST_ID)).toBeNull();

    mockFailed = true;
    mockLoading = false;
    rerender(<WorkloadActivity sessionId={SESSION_ID} workload={makeWorkload()} />);
    expect(screen.queryByTestId("background-work-activity-loading")).toBeNull();
    expect(screen.getByTestId(ACTIVITY_ERROR_TEST_ID)).toBeTruthy();

    fireEvent.click(screen.getByTestId("background-work-activity-retry"));
    expect(retryHistoryMock).toHaveBeenCalledOnce();
  });
});
