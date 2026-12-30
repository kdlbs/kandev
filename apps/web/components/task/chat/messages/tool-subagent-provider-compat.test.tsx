import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { SubagentRun } from "@/lib/types/subagent-run";
import type { ToolCallMetadata } from "@/components/task/chat/types";
import { ToolSubagentMessage } from "./tool-subagent-message";

afterEach(cleanup);

const SESSION_ID = "session-1";
const CHILD_TOOL_LABEL = "Read SyncRunner.ts";
const ROW_STEP = "subagent-row-step";
const ROW_TITLE = "subagent-row-title";
const ROW_DURATION = "subagent-row-duration";
const GENERIC_PROMPT = "Inspect the lifecycle events";

function subagentMessage({
  status = "complete",
  payloadStatus = "completed",
  provider,
  name,
  description,
  subagentType = "subagent",
  prompt,
  resultText,
  isAsync,
  childSessionId = "child-session-1",
}: {
  status?: string;
  payloadStatus?: string;
  provider?: "copilot";
  name?: string;
  description?: string;
  subagentType?: string;
  prompt?: string;
  resultText?: string;
  isAsync?: boolean;
  childSessionId?: string;
} = {}): Message {
  return {
    id: "subagent",
    session_id: toSessionId(SESSION_ID),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    type: "tool_call",
    content: "Subagent",
    created_at: "2026-07-23T12:00:00Z",
    metadata: {
      status,
      tool_call_id: "subagent-call",
      normalized: {
        kind: "subagent_task",
        subagent_task: {
          provider,
          name,
          description,
          subagent_type: subagentType,
          status: payloadStatus,
          prompt,
          result_text: resultText,
          ...(isAsync !== undefined ? { is_async: isAsync } : {}),
          child_session_id: childSessionId,
        },
      },
    } as ToolCallMetadata,
  };
}

function childTool(): Message {
  return {
    id: "child-tool",
    session_id: toSessionId(SESSION_ID),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    type: "tool_read",
    content: CHILD_TOOL_LABEL,
    created_at: "2026-07-23T12:00:01Z",
    metadata: {
      status: "complete",
      tool_call_id: "child-tool",
      normalized: { read_file: { file_path: "SyncRunner.ts" } },
    } as ToolCallMetadata,
  };
}

function renderSubagent(
  message: Message,
  {
    isContainingTurnActive = false,
    children = [],
    runs,
    workloads,
  }: {
    isContainingTurnActive?: boolean;
    children?: Message[];
    runs?: SubagentRun[];
    workloads?: WorkloadRunObservation[];
  } = {},
) {
  const initialState = {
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
        comment={message}
        childMessages={children}
        isContainingTurnActive={isContainingTurnActive}
      />
    </StateProvider>,
  );
}

function workload(overrides: Partial<WorkloadRunObservation> = {}): WorkloadRunObservation {
  return {
    work_id: "work-1",
    kind: "subagent",
    title: "Workload agent",
    state: "running",
    source_call_id: "subagent-call",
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

describe("subagent provider compatibility", () => {
  it("uses the containing turn to decide a running nested payload's state", () => {
    const message = subagentMessage({ status: "in_progress", payloadStatus: "running" });

    const { rerender } = renderSubagent(message);
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("Unknown");
    expect(screen.queryByText("Working...")).toBeNull();

    rerender(
      <StateProvider>
        <ToolSubagentMessage comment={message} childMessages={[]} isContainingTurnActive />
      </StateProvider>,
    );
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("");
    expect(screen.getByRole("status", { name: "Running" })).toBeTruthy();
  });

  it("shows a detached launch as Started even after the containing turn", () => {
    renderSubagent(
      subagentMessage({
        status: "complete",
        payloadStatus: "async_launched",
        isAsync: true,
      }),
    );
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("Started");
    expect(screen.getByRole("img", { name: "Started" })).toBeTruthy();
  });

  it("lets a matching workload settle state before launch metadata", () => {
    renderSubagent(subagentMessage({ status: "in_progress", payloadStatus: "started" }), {
      isContainingTurnActive: false,
      workloads: [workload({ state: "completed" })],
    });
    expect(screen.getByRole("img", { name: "Completed" })).toBeTruthy();
  });

  it("keeps a result row for another provider without rendering prompt or child content inline", () => {
    renderSubagent(
      subagentMessage({
        prompt: GENERIC_PROMPT,
        resultText: "The subagent completed the inspection.",
      }),
      { children: [childTool()] },
    );
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("The subagent completed the inspection.");
    expect(screen.queryByText(GENERIC_PROMPT)).toBeNull();
    expect(screen.queryByText(CHILD_TOOL_LABEL)).toBeNull();
    expect(screen.getByRole("button", { name: /Open agent/ })).toBeTruthy();
  });

  it("uses the Copilot description as the row title and omits removed metadata chips", () => {
    renderSubagent(
      subagentMessage({
        provider: "copilot",
        name: "reader",
        description: "Read a.txt contents",
        subagentType: "explore",
        prompt: "Read a.txt and report its contents.",
        resultText: "The file contains apple.",
      }),
      { children: [childTool()] },
    );
    expect(screen.getByTestId(ROW_TITLE).textContent).toBe("Read a.txt contents");
    expect(screen.queryByTestId("subagent-name")).toBeNull();
    expect(screen.queryByText("reader")).toBeNull();
    expect(screen.queryByText("Read a.txt and report its contents.")).toBeNull();
    expect(screen.getByTestId(ROW_STEP).textContent).toBe("The file contains apple.");
  });

  it("does not render placeholders for missing provider metadata", () => {
    renderSubagent(
      subagentMessage({
        status: "complete",
        payloadStatus: "completed",
        description: "",
        childSessionId: "",
      }),
    );
    expect(screen.getByTestId(ROW_TITLE).textContent).toBe("Subagent");
    expect(screen.queryByTestId(ROW_DURATION)).toBeNull();
    expect(screen.queryByTestId("subagent-meta")).toBeNull();
  });
});
