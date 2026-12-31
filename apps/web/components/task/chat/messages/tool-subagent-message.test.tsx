import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import { setWebSocketClient } from "@/lib/ws/connection";
import type { WebSocketClient } from "@/lib/ws/client";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { SubagentRun } from "@/lib/types/subagent-run";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import type { ToolCallMetadata } from "@/components/task/chat/types";
import { findPendingClarification } from "@/lib/utils/pending-clarification";
import { separateActivityPermissions } from "./activity-permissions";
import {
  isSubagentEffectivelyActive,
  stripSubagentTypePrefix,
  ToolSubagentMessage,
} from "./tool-subagent-message";

afterEach(() => {
  cleanup();
  setWebSocketClient(null);
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const SESSION_ID = "session-1";
const PARENT_CALL = "codex-subagent-tool-1";
const BASE_TIME = "2026-12-30T10:00:00Z";
const CODE_REVIEWER = "code-reviewer";
const COMPLETED = "Completed";
const FAILED = "Failed";
const UNKNOWN = "Unknown";
const ROW_TITLE = "subagent-row-title";
const ROW_STEP = "subagent-row-step";
const ROW_DURATION = "subagent-row-duration";
const ROW_CHEVRON = "subagent-row-chevron";

function subagentMessage({
  metadataStatus = "in_progress",
  payloadStatus = "started",
  description = "Review auth changes",
  subagentType = "general-purpose",
  prompt,
  resultText,
  durationMs,
  isAsync,
  toolCallId = PARENT_CALL,
  childSessionId = "child-session-1",
  createdAt = BASE_TIME,
}: {
  metadataStatus?: ToolCallMetadata["status"];
  payloadStatus?: string;
  description?: string;
  subagentType?: string;
  prompt?: string;
  resultText?: string;
  durationMs?: number;
  isAsync?: boolean;
  toolCallId?: string;
  childSessionId?: string;
  createdAt?: string;
} = {}): Message {
  const metadata: ToolCallMetadata = {
    status: metadataStatus,
    tool_call_id: toolCallId,
    normalized: {
      kind: "subagent_task",
      subagent_task: {
        description,
        subagent_type: subagentType,
        status: payloadStatus,
        child_session_id: childSessionId,
        ...(isAsync !== undefined ? { is_async: isAsync } : {}),
        ...(prompt !== undefined ? { prompt } : {}),
        ...(resultText !== undefined ? { result_text: resultText } : {}),
        ...(durationMs !== undefined ? { duration_ms: durationMs } : {}),
      },
    },
  };
  return {
    id: `${toolCallId}-message`,
    session_id: toSessionId(SESSION_ID),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    type: "tool_call",
    content: description,
    created_at: createdAt,
    metadata,
  };
}

function childTool(id: string, path: string): Message {
  return {
    id,
    session_id: toSessionId(SESSION_ID),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    type: "tool_read",
    content: `Read ${path}`,
    created_at: BASE_TIME,
    metadata: {
      status: "complete",
      tool_call_id: id,
      parent_tool_call_id: PARENT_CALL,
      normalized: { read_file: { file_path: path } },
    } as ToolCallMetadata,
  };
}

function storedRun(overrides: Partial<SubagentRun> = {}): SubagentRun {
  return {
    tool_call_id: PARENT_CALL,
    title: "Stored agent title",
    observed_at: BASE_TIME,
    updated_at: BASE_TIME,
    is_async: false,
    has_details: false,
    ...overrides,
  };
}

function workload(overrides: Partial<WorkloadRunObservation> = {}): WorkloadRunObservation {
  return {
    work_id: "work-1",
    kind: "subagent",
    title: "Workload agent",
    state: "running",
    source_call_id: PARENT_CALL,
    capabilities: {
      discovery: "events_only",
      output: "none",
      transcript: true,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    },
    revision: 1,
    ...overrides,
  };
}

function renderRow(
  comment: Message,
  {
    childMessages = [],
    isContainingTurnActive = false,
    runs,
    workloads,
  }: {
    childMessages?: Message[];
    isContainingTurnActive?: boolean;
    runs?: SubagentRun[];
    workloads?: WorkloadRunObservation[];
  } = {},
) {
  const initialState = {
    messages: { ...defaultState.messages, bySession: { [SESSION_ID]: childMessages } },
    ...(runs ? { subagents: { runsBySessionId: { [SESSION_ID]: runs } } } : {}),
    ...(workloads
      ? {
          backgroundWork: {
            ...defaultState.backgroundWork,
            workloadsBySessionId: { [SESSION_ID]: workloads },
          },
        }
      : {}),
  };
  return render(
    <StateProvider initialState={initialState}>
      <ToolSubagentMessage
        comment={comment}
        childMessages={childMessages}
        isContainingTurnActive={isContainingTurnActive}
      />
    </StateProvider>,
  );
}

// The helper remains used by turn liveness and live-status ownership.
const EFFECTIVELY_ACTIVE_CASES: Array<{
  name: string;
  metadataStatus: ToolCallMetadata["status"];
  payloadStatus: string;
  isContainingTurnActive: boolean;
  expected: boolean;
}> = [
  {
    name: "in-progress metadata is active during its turn without a started payload",
    metadataStatus: "in_progress",
    payloadStatus: "queued",
    isContainingTurnActive: true,
    expected: true,
  },
  {
    name: "in-progress metadata settles with its turn without a started payload",
    metadataStatus: "in_progress",
    payloadStatus: "queued",
    isContainingTurnActive: false,
    expected: false,
  },
  {
    name: "started payload with pending metadata is active during its turn",
    metadataStatus: "pending",
    payloadStatus: "started",
    isContainingTurnActive: true,
    expected: true,
  },
  {
    name: "started payload settles with its turn",
    metadataStatus: "pending",
    payloadStatus: "started",
    isContainingTurnActive: false,
    expected: false,
  },
  {
    name: "running metadata stays active without a containing-turn signal",
    metadataStatus: "running",
    payloadStatus: "queued",
    isContainingTurnActive: false,
    expected: true,
  },
  {
    name: "terminal nested payload overrides running metadata",
    metadataStatus: "running",
    payloadStatus: "errored",
    isContainingTurnActive: true,
    expected: false,
  },
  {
    name: "started payload stays active after spawn completes during its turn",
    metadataStatus: "complete",
    payloadStatus: "started",
    isContainingTurnActive: true,
    expected: true,
  },
  {
    name: "pendingInit payload settles with its turn after spawn completes",
    metadataStatus: "complete",
    payloadStatus: "pendingInit",
    isContainingTurnActive: false,
    expected: false,
  },
  {
    name: "terminal nested payload stays settled after spawn completes",
    metadataStatus: "complete",
    payloadStatus: "complete",
    isContainingTurnActive: true,
    expected: false,
  },
  {
    name: "async_launched payload stays active after spawn completes during its turn",
    metadataStatus: "complete",
    payloadStatus: "async_launched",
    isContainingTurnActive: true,
    expected: true,
  },
  {
    name: "failed metadata stays settled during an active turn",
    metadataStatus: "failed",
    payloadStatus: "started",
    isContainingTurnActive: true,
    expected: false,
  },
  {
    name: "cancelled metadata stays settled during an active turn",
    metadataStatus: "cancelled",
    payloadStatus: "started",
    isContainingTurnActive: true,
    expected: false,
  },
  {
    name: "errored nested payload settles even while the turn is active",
    metadataStatus: "complete",
    payloadStatus: "errored",
    isContainingTurnActive: true,
    expected: false,
  },
  {
    name: "interrupted nested payload settles even while the turn is active",
    metadataStatus: "complete",
    payloadStatus: "interrupted",
    isContainingTurnActive: true,
    expected: false,
  },
  {
    name: "unknown ownership state settles even while the turn is active",
    metadataStatus: "unknown",
    payloadStatus: "unknown",
    isContainingTurnActive: true,
    expected: false,
  },
];

describe("isSubagentEffectivelyActive", () => {
  it.each(EFFECTIVELY_ACTIVE_CASES)(
    "$name",
    ({ metadataStatus, payloadStatus, isContainingTurnActive, expected }) => {
      const message = subagentMessage({ metadataStatus, payloadStatus });
      const metadata = message.metadata as ToolCallMetadata;
      expect(isSubagentEffectivelyActive(metadata, isContainingTurnActive)).toBe(expected);
    },
  );
});

describe("subagent row layout and state", () => {
  it("renders one stable button row with state, title, latest step, duration and chevron", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-30T10:01:12Z"));
    renderRow(
      subagentMessage({
        description: "general-purpose: Review auth changes",
        subagentType: "general-purpose",
      }),
      {
        isContainingTurnActive: true,
        childMessages: [childTool("child-1", "auth.go")],
      },
    );

    const row = screen.getByRole("button", {
      name: "Open agent, Review auth changes, Running",
    });
    expect(row.className).toContain("h-7");
    expect(row.className).toContain("[@media(pointer:coarse)]:min-h-11");
    expect(row.className).toContain("max-md:min-h-11");
    expect(screen.getByTestId(ROW_TITLE).textContent).toBe("Review auth changes");
    expect(screen.getByTestId(ROW_TITLE).className).toContain("max-w-[50%]");
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("Reading file auth.go");
    expect(screen.getByTestId(ROW_DURATION).textContent).toBe("1m 12s");
    expect(screen.getByTestId(ROW_CHEVRON)).toBeTruthy();
    expect(screen.getByRole("status", { name: "Running" })).toBeTruthy();
    expect(row.getAttribute("title")).toBe("Review auth changes: Reading file auth.go");
    expect(screen.queryByText("Working...")).toBeNull();
    expect(screen.queryByTestId("subagent-type")).toBeNull();
    expect(screen.queryByTestId("subagent-meta")).toBeNull();
    expect(screen.queryByTestId("subagent-child-count")).toBeNull();
  });

  it("shows Waiting for you when a matching workload is waiting", () => {
    renderRow(subagentMessage({ metadataStatus: "running", payloadStatus: "running" }), {
      workloads: [workload({ state: "waiting" })],
    });
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("Waiting for you");
    expect(screen.getByRole("img", { name: "Waiting for you" })).toBeTruthy();
  });

  it("shows the first result line when completed and the reported duration", () => {
    renderRow(
      subagentMessage({
        metadataStatus: "complete",
        payloadStatus: "completed",
        resultText: "\n  APPROVE  \nrest of result",
        durationMs: 2500,
      }),
    );
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("APPROVE");
    expect(screen.getByTestId(ROW_DURATION).textContent).toBe("2s");
    expect(screen.getByRole("img", { name: COMPLETED })).toBeTruthy();
  });

  it("shows Failed and the first result line when failed", () => {
    renderRow(
      subagentMessage({
        metadataStatus: "failed",
        payloadStatus: "failed",
        resultText: "Permission denied",
      }),
    );
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("Failed: Permission denied");
    expect(screen.getByRole("img", { name: FAILED })).toBeTruthy();
  });

  it("shows only Failed when a failed agent has no result", () => {
    renderRow(subagentMessage({ metadataStatus: "failed", payloadStatus: "failed" }));
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("Failed");
  });

  it.each([
    [
      "stopped",
      subagentMessage({ metadataStatus: "cancelled", payloadStatus: "cancelled" }),
      "Stopped",
    ],
    ["started", subagentMessage({ isAsync: true, payloadStatus: "async_launched" }), "Started"],
    ["unknown", subagentMessage({ metadataStatus: "unknown", payloadStatus: "unknown" }), UNKNOWN],
  ])("shows the state label for %s", (_label, message, expected) => {
    renderRow(message);
    expect(screen.getByTestId(ROW_STEP).textContent).toBe(expected);
  });
});

describe("subagent row openability and stability", () => {
  it("uses a stored run and matching workload before message metadata", () => {
    renderRow(subagentMessage({ metadataStatus: "in_progress", payloadStatus: "started" }), {
      isContainingTurnActive: false,
      runs: [storedRun({ title: "Stored agent", tool_status: "complete" })],
      workloads: [workload({ state: "completed" })],
    });
    expect(screen.getByTestId(ROW_TITLE).textContent).toBe("Stored agent");
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("");
    expect(screen.getByRole("img", { name: COMPLETED })).toBeTruthy();
  });

  it("omits an unreported duration", () => {
    renderRow(subagentMessage({ metadataStatus: "complete", payloadStatus: "completed" }));
    expect(screen.queryByTestId(ROW_DURATION)).toBeNull();
  });

  it("renders a plain one-line div without chevron or hover when nothing can open", () => {
    renderRow(subagentMessage({ metadataStatus: "complete", payloadStatus: "completed" }));
    const row = screen.getByTestId("subagent-row");
    expect(row.tagName).toBe("DIV");
    expect(row.className).toContain("h-7");
    expect(row.className).not.toContain("cursor-pointer");
    expect(row.className).not.toContain("hover:");
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByTestId(ROW_CHEVRON)).toBeNull();
    expect(screen.getByRole("img", { name: COMPLETED })).toBeTruthy();
  });

  it.each([
    [
      "prompt",
      subagentMessage({ metadataStatus: "complete", payloadStatus: "completed", prompt: "Check" }),
    ],
    [
      "result",
      subagentMessage({
        metadataStatus: "complete",
        payloadStatus: "completed",
        resultText: "Done",
      }),
    ],
  ])("is openable when it has a %s", (_name, message) => {
    renderRow(message);
    expect(screen.getByRole("button", { name: /Open agent/ })).toBeTruthy();
    expect(screen.getByTestId(ROW_CHEVRON)).toBeTruthy();
  });

  it("is openable for child messages even without prompt or result", () => {
    renderRow(subagentMessage({ metadataStatus: "complete", payloadStatus: "completed" }), {
      childMessages: [childTool("child-1", "auth.go")],
    });
    expect(screen.getByRole("button", { name: /Open agent/ })).toBeTruthy();
  });

  it("keeps one line and the same fixed height when text updates", () => {
    const { rerender } = renderRow(
      subagentMessage({ metadataStatus: "running", payloadStatus: "started" }),
      { isContainingTurnActive: true, childMessages: [childTool("child-1", "a.go")] },
    );
    const first = screen.getByTestId("subagent-row");
    const firstClass = first.className;
    expect(first.className).toContain("whitespace-nowrap");
    expect(first.className).toContain("overflow-hidden");

    rerender(
      <StateProvider>
        <ToolSubagentMessage
          comment={subagentMessage({
            metadataStatus: "complete",
            payloadStatus: "completed",
            resultText: "A much longer result line ".repeat(20),
          })}
          childMessages={[]}
          isContainingTurnActive={false}
        />
      </StateProvider>,
    );
    expect(screen.getByTestId("subagent-row").className).toBe(firstClass);
  });
});

describe("subagent row timer", () => {
  it("uses one timer for a list of running rows and stops it when nothing runs", () => {
    vi.useFakeTimers();
    const setIntervalSpy = vi.spyOn(globalThis, "setInterval");
    const clearIntervalSpy = vi.spyOn(globalThis, "clearInterval");
    const { rerender } = render(
      <StateProvider>
        <ToolSubagentMessage
          comment={subagentMessage({ metadataStatus: "running", toolCallId: "a" })}
          childMessages={[]}
          isContainingTurnActive
        />
        <ToolSubagentMessage
          comment={subagentMessage({ metadataStatus: "running", toolCallId: "b" })}
          childMessages={[]}
          isContainingTurnActive
        />
      </StateProvider>,
    );
    expect(setIntervalSpy).toHaveBeenCalledTimes(1);
    expect(setIntervalSpy).toHaveBeenCalledWith(expect.any(Function), 1000);

    act(() => {
      rerender(
        <StateProvider>
          <ToolSubagentMessage
            comment={subagentMessage({
              metadataStatus: "complete",
              payloadStatus: "completed",
              toolCallId: "a",
            })}
            childMessages={[]}
          />
          <ToolSubagentMessage
            comment={subagentMessage({
              metadataStatus: "complete",
              payloadStatus: "completed",
              toolCallId: "b",
            })}
            childMessages={[]}
          />
        </StateProvider>,
      );
    });
    expect(clearIntervalSpy).toHaveBeenCalled();
  });
});

describe("subagent description prefix", () => {
  it.each([
    ["test", "test.ts regression suite", "test.ts regression suite"],
    ["review", "review.md findings", "review.md findings"],
    [CODE_REVIEWER, "code-reviewer: the closure diff", "the closure diff"],
    [CODE_REVIEWER, "code-reviewer on diff", "on diff"],
  ])("type %s + %s renders %s", (subagentType, description, expected) => {
    expect(stripSubagentTypePrefix(description, subagentType)).toBe(expected);
  });
});

describe("subagent row child permissions and questions", () => {
  it("keeps a child's pending permission visible and clickable below the row", async () => {
    const request = vi.fn().mockResolvedValue({});
    setWebSocketClient({ request } as unknown as WebSocketClient);
    const agent = subagentMessage({ metadataStatus: "running" });
    const child: Message = {
      ...childTool("nested", "auth.go"),
      metadata: { status: "running", tool_call_id: "nested" },
    };
    const permission: Message = {
      ...child,
      id: "permission",
      type: "permission_request",
      content: "Run tests",
      metadata: {
        request_id: "request-1",
        pending_id: "pending-1",
        tool_call_id: "nested",
        status: "pending",
        action_type: "command",
        action_details: { command: "pnpm test" },
        options: [{ option_id: "allow-once", name: "Allow once", kind: "allow_once" }],
      },
    };
    const actions = separateActivityPermissions(
      { type: "message", message: agent },
      new Map([["nested", permission]]),
      new Map([[PARENT_CALL, [child, permission]]]),
    );
    render(
      <StateProvider>
        <ToolSubagentMessage
          comment={agent}
          childMessages={actions?.children?.get(PARENT_CALL) ?? []}
          isContainingTurnActive
        />
        {actions?.controls}
      </StateProvider>,
    );

    const approve = await screen.findByTestId("permission-approve");
    expect(approve).toBeTruthy();
    expect(document.body.contains(approve)).toBe(true);
    fireEvent.click(approve);
    expect(request).toHaveBeenCalledWith(
      "permission.respond",
      expect.objectContaining({
        session_id: SESSION_ID,
        request_id: "request-1",
      }),
    );
  });

  it("keeps a child's pending clarification reachable through the pending projection", () => {
    const clarification: Message = {
      ...subagentMessage({ metadataStatus: "running" }),
      id: "clarification-1",
      type: "clarification_request",
      content: "Which approach?",
      metadata: {
        pending_id: "pending-1",
        status: "pending",
        parent_tool_call_id: PARENT_CALL,
        question: {
          id: "q1",
          prompt: "Which approach?",
          options: [{ option_id: "a", label: "Option A" }],
        },
      },
    };
    expect(findPendingClarification([clarification])?.id).toBe("clarification-1");
  });
});
