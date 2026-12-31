import { describe, expect, it } from "vitest";
import type { RunState, WorkloadRunObservation } from "@/lib/types/background-work";
import type { SubagentRun } from "@/lib/types/subagent-run";
import {
  buildAgentViews,
  countAgents,
  deriveAgentState,
  matchSubagentWorkload,
  type AgentState,
  type AgentView,
} from "./subagent-views";

const FINISHED_AT = "2026-12-30T10:00:12Z";
const SETTLED_AT = "2026-12-30T10:02:30Z";

function time(minute: number): string {
  return `2026-12-30T10:${String(minute).padStart(2, "0")}:00Z`;
}

const BASE_TIME = time(0);
const MISSING_CALL = "call-missing";

function run(overrides: Partial<SubagentRun> = {}): SubagentRun {
  return {
    tool_call_id: "tc-1",
    is_async: false,
    observed_at: BASE_TIME,
    updated_at: BASE_TIME,
    has_details: false,
    ...overrides,
  };
}

function workload(overrides: Partial<WorkloadRunObservation> = {}): WorkloadRunObservation {
  return {
    work_id: "work-1",
    kind: "subagent",
    title: "Agent work",
    state: "running",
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

describe("matchSubagentWorkload", () => {
  it("matches the Go rules on source call ID, work ID, agent ID and child session ID", () => {
    expect(
      matchSubagentWorkload(
        run({ tool_call_id: "call-1" }),
        workload({ work_id: "work-1", source_call_id: "call-1" }),
      ),
    ).toBe(true);
    expect(
      matchSubagentWorkload(run({ tool_call_id: "work-1" }), workload({ work_id: "work-1" })),
    ).toBe(true);
    expect(
      matchSubagentWorkload(run({ agent_id: "agent-1" }), workload({ work_id: "agent-1" })),
    ).toBe(true);
    expect(
      matchSubagentWorkload(
        run({ agent_id: "agent-1" }),
        workload({ work_id: "work-1", source_call_id: "agent-1" }),
      ),
    ).toBe(true);
    expect(
      matchSubagentWorkload(run({ child_session_id: "child-1" }), workload({ work_id: "child-1" })),
    ).toBe(true);
  });

  it("rejects non-subagent workloads, child source matches and empty identities", () => {
    expect(
      matchSubagentWorkload(
        run({ tool_call_id: "call-1" }),
        workload({ kind: "shell", source_call_id: "call-1" }),
      ),
    ).toBe(false);
    expect(
      matchSubagentWorkload(
        run({ child_session_id: "child-1" }),
        workload({ work_id: "work-1", source_call_id: "child-1" }),
      ),
    ).toBe(false);
    expect(
      matchSubagentWorkload(
        run({ tool_call_id: "call-1", agent_id: "agent-1" }),
        workload({ work_id: "other", source_call_id: undefined }),
      ),
    ).toBe(false);
    expect(matchSubagentWorkload(undefined, workload())).toBe(false);
    expect(matchSubagentWorkload(run(), undefined)).toBe(false);
  });
});

describe("deriveAgentState workload rules", () => {
  it.each<[RunState, AgentState]>([
    ["running", "running"],
    ["waiting", "waiting"],
    ["completed", "completed"],
    ["failed", "failed"],
    ["interrupted", "stopped"],
  ])("maps workload state %s to %s before every run field", (runState, expected) => {
    const state = deriveAgentState({
      run: run({
        tool_call_id: "tc-1",
        tool_status: "failed",
        agent_status: "completed",
        is_async: true,
      }),
      workload: workload({ source_call_id: "tc-1", state: runState }),
      turnActive: false,
    });
    expect(state).toBe(expected);
  });

  it("ignores a non-matching or non-subagent workload", () => {
    expect(
      deriveAgentState({
        run: run({ tool_call_id: "call-1", tool_status: "completed" }),
        workload: workload({ work_id: "work-other", state: "failed" }),
        turnActive: false,
      }),
    ).toBe("completed");
    expect(
      deriveAgentState({
        run: run({ tool_call_id: "call-1", tool_status: "completed" }),
        workload: workload({ kind: "shell", source_call_id: "call-1", state: "failed" }),
        turnActive: false,
      }),
    ).toBe("completed");
  });
});

describe("deriveAgentState workload without an outcome", () => {
  it.each<[RunState]>([["ended"], ["unknown"]])(
    "keeps the outcome the launch call reported when the workload is %s",
    (runState) => {
      const derive = (overrides: Partial<SubagentRun>) =>
        deriveAgentState({
          run: run({ tool_call_id: "tc-1", ...overrides }),
          workload: workload({ source_call_id: "tc-1", state: runState }),
          turnActive: true,
        });
      expect(derive({ tool_status: "completed" })).toBe("completed");
      expect(derive({ tool_status: "failed" })).toBe("failed");
      expect(derive({ is_async: true, tool_status: "completed" })).toBe("unknown");
      expect(derive({ tool_status: "in_progress" })).toBe("unknown");
    },
  );
});

describe("buildAgentViews agents without a launch", () => {
  it("opens one whose workload has output to show", () => {
    const capabilities = { ...workload().capabilities, output: "none" as const };
    const [silent] = buildAgentViews({ workloads: [workload({ capabilities })] });
    expect(silent).toMatchObject({ hasDetails: false, workloadOnly: true });
    const [printed] = buildAgentViews({
      workloads: [workload({ capabilities, output: "scout" })],
    });
    expect(printed?.hasDetails).toBe(true);
  });
});

describe("buildAgentViews finish time", () => {
  it("keeps the launch's finish time when the workload closed without an outcome", () => {
    const [view] = buildAgentViews({
      runs: [run({ tool_status: "completed", settled_at: time(1) })],
      workloads: [workload({ source_call_id: "tc-1", state: "ended", finished_at: time(9) })],
    });
    expect(view?.finishedAt).toBe(time(1));
  });
});

describe("deriveAgentState pending request", () => {
  it("shows an unsettled agent with a pending request as waiting outside an active turn", () => {
    expect(
      deriveAgentState({
        run: run({ tool_status: "in_progress", waiting: true }),
        turnActive: false,
      }),
    ).toBe("waiting");
  });
});

describe("deriveAgentState launch and terminal rules", () => {
  it.each(["async_launched", "started", "running", "pending", undefined])(
    "maps a detached launch with %s as no reported outcome to started",
    (agentStatus) => {
      expect(
        deriveAgentState({
          run: run({ is_async: true, tool_status: "completed", agent_status: agentStatus }),
          workload: undefined,
          turnActive: true,
        }),
      ).toBe("started");
    },
  );

  it.each<[string | undefined, AgentState]>([
    ["completed", "completed"],
    ["failed", "failed"],
    ["cancelled", "stopped"],
    ["interrupted", "stopped"],
    ["unknown", "unknown"],
  ])("maps a detached launch with reported outcome %s to %s", (agentStatus, expected) => {
    expect(
      deriveAgentState({
        run: run({ is_async: true, tool_status: "completed", agent_status: agentStatus }),
        workload: undefined,
        turnActive: false,
      }),
    ).toBe(expected);
  });

  it.each<[string, AgentState]>([
    ["completed", "completed"],
    ["complete", "completed"],
    ["success", "completed"],
    ["failed", "failed"],
    ["error", "failed"],
    ["errored", "failed"],
    ["notFound", "failed"],
    ["cancelled", "stopped"],
    ["interrupted", "stopped"],
    ["stopped", "stopped"],
    ["shutdown", "stopped"],
  ])("maps terminal tool_status %s to %s", (toolStatus, expected) => {
    expect(
      deriveAgentState({
        run: run({ tool_status: toolStatus }),
        workload: undefined,
        turnActive: false,
      }),
    ).toBe(expected);
  });

  it("uses turn activity only when neither a workload nor an outcome settles the agent", () => {
    for (const toolStatus of ["pending", "in_progress", "running", "started", undefined]) {
      expect(
        deriveAgentState({
          run: run({ tool_status: toolStatus }),
          workload: undefined,
          turnActive: true,
        }),
      ).toBe("running");
      expect(
        deriveAgentState({
          run: run({ tool_status: toolStatus }),
          workload: undefined,
          turnActive: false,
        }),
      ).toBe("unknown");
    }
    expect(
      deriveAgentState({
        run: run({ is_async: false, tool_status: "completed" }),
        workload: undefined,
        turnActive: false,
      }),
    ).toBe("completed");
  });
});

describe("buildAgentViews metadata", () => {
  it("maps reported run metadata and leaves missing metadata undefined", () => {
    const full = run({
      tool_call_id: "call-full",
      title: "Review auth",
      parent_tool_call_id: "parent-call",
      source_message_id: "msg-card",
      subagent_type: "reviewer",
      model: "gpt-5",
      total_tokens: 420,
      tool_use_count: 3,
      duration_ms: 1500,
      observed_at: time(1),
      settled_at: SETTLED_AT,
      result_preview: "Looks good",
      has_details: true,
      tool_status: "completed",
    });
    const missing = run({
      tool_call_id: MISSING_CALL,
      tool_status: "in_progress",
      observed_at: time(0),
    });
    const views = buildAgentViews({
      runs: [full, missing],
      workloads: [],
      turnActive: false,
    });
    const fullView = views.find((view) => view.id === "call-full")!;
    expect(fullView).toMatchObject({
      id: "call-full",
      title: "Review auth",
      state: "completed",
      startedAt: time(1),
      finishedAt: SETTLED_AT,
      durationMs: 1500,
      model: "gpt-5",
      tokens: 420,
      toolUses: 3,
      subagentType: "reviewer",
      resultPreview: "Looks good",
      hasDetails: true,
      sourceMessageId: "msg-card",
      parentId: undefined,
      depth: 0,
    });
    const missingView = views.find((view) => view.id === MISSING_CALL)!;
    expect(missingView).toMatchObject({
      id: MISSING_CALL,
      state: "unknown",
      startedAt: time(0),
      hasDetails: false,
      depth: 0,
    });
    for (const key of [
      "title",
      "finishedAt",
      "durationMs",
      "model",
      "tokens",
      "toolUses",
      "subagentType",
      "resultPreview",
      "sourceMessageId",
      "parentId",
      "workload",
    ] as const) {
      expect(missingView[key]).toBeUndefined();
    }
  });
});

describe("buildAgentViews detached launches", () => {
  it("reports no finish time while the agent runs or its end is unreported", () => {
    const launched = run({ is_async: true, tool_status: "completed", settled_at: SETTLED_AT });
    const [started] = buildAgentViews({ runs: [launched], workloads: [] });
    expect(started).toMatchObject({ state: "started", finishedAt: undefined });
    const running = workload({ source_call_id: "tc-1", state: "running" });
    const [live] = buildAgentViews({ runs: [launched], workloads: [running] });
    expect(live).toMatchObject({ state: "running", finishedAt: undefined });
  });
});

describe("buildAgentViews workload-only entries", () => {
  it("creates one entry for a subagent workload with no stored run", () => {
    const active = workload({
      work_id: "work-only",
      title: "Workload-only agent",
      state: "completed",
      source_call_id: MISSING_CALL,
      started_at: time(0),
      finished_at: FINISHED_AT,
    });
    const views = buildAgentViews({ runs: [], workloads: [active], turnActive: false });
    expect(views).toHaveLength(1);
    expect(views[0]).toMatchObject({
      id: "work-only",
      title: "Workload-only agent",
      state: "completed",
      startedAt: time(0),
      finishedAt: FINISHED_AT,
      hasDetails: false,
      workload: active,
      depth: 0,
    });
    expect(views[0]!.durationMs).toBeUndefined();
    expect(views[0]!.model).toBeUndefined();
    expect(views[0]!.tokens).toBeUndefined();
    expect(views[0]!.toolUses).toBeUndefined();
    expect(views[0]!.subagentType).toBeUndefined();
    expect(views[0]!.resultPreview).toBeUndefined();
    expect(views[0]!.sourceMessageId).toBeUndefined();
    expect(views[0]!.parentId).toBeUndefined();
  });
});

describe("buildAgentViews workload matching", () => {
  it("attaches a matching workload to its run and does not duplicate it", () => {
    const runRow = run({ tool_call_id: "call-1", title: "Run title", model: "grok-4.7" });
    const matched = workload({ work_id: "child-1", source_call_id: "call-1", state: "running" });
    const other = workload({ work_id: "other-work", source_call_id: "call-2", title: "Other" });
    const views = buildAgentViews({
      runs: [runRow],
      workloads: [matched, other],
      turnActive: false,
    });
    expect(views.map((view) => view.id).sort()).toEqual(["call-1", "other-work"]);
    const runView = views.find((view) => view.id === "call-1")!;
    expect(runView.state).toBe("running");
    expect(runView.workload).toBe(matched);
    expect(runView.title).toBe("Run title");
    expect(views.find((view) => view.id === "other-work")!.workload).toBe(other);
  });
});

describe("buildAgentViews nesting", () => {
  it("nests children directly after their parent, promotes missing parents and breaks cycles", () => {
    const parent = run({
      tool_call_id: "parent",
      title: "Parent",
      observed_at: time(0),
      tool_status: "completed",
    });
    const child = run({
      tool_call_id: "child",
      parent_tool_call_id: "parent",
      title: "Child",
      observed_at: time(10),
      tool_status: "running",
    });
    const otherRoot = run({
      tool_call_id: "root",
      title: "Other root",
      observed_at: time(5),
      tool_status: "running",
    });
    const orphan = run({
      tool_call_id: "orphan",
      parent_tool_call_id: "missing-parent",
      title: "Orphan",
      observed_at: time(2),
      tool_status: "running",
    });
    const cycleA = run({
      tool_call_id: "cycle-a",
      parent_tool_call_id: "cycle-b",
      title: "A",
      observed_at: time(3),
      tool_status: "running",
    });
    const cycleB = run({
      tool_call_id: "cycle-b",
      parent_tool_call_id: "cycle-a",
      title: "B",
      observed_at: time(4),
      tool_status: "running",
    });
    const views = buildAgentViews({
      runs: [parent, child, otherRoot, orphan, cycleA, cycleB],
      workloads: [],
      turnActive: false,
    });
    expect(views.map((view) => view.id)).toContain("child");
    const ids = views.map((view) => view.id);
    expect(ids.indexOf("child")).toBe(ids.indexOf("parent") + 1);
    const byId = new Map(views.map((view) => [view.id, view]));
    expect(byId.get("parent")).toMatchObject({ depth: 0, parentId: undefined });
    expect(byId.get("child")).toMatchObject({ depth: 1, parentId: "parent" });
    expect(byId.get("orphan")).toMatchObject({ depth: 0, parentId: undefined });
    expect(byId.get("cycle-a")).toBeDefined();
    expect(byId.get("cycle-b")).toBeDefined();
    for (const id of ["cycle-a", "cycle-b"]) {
      expect(byId.get(id)!.depth).toBeLessThanOrEqual(1);
    }
  });
});

describe("buildAgentViews ordering", () => {
  it("orders running and waiting first, then failed, then the rest, newest first in each group", () => {
    const runs = [
      run({ tool_call_id: "run-old", observed_at: time(0) }),
      run({ tool_call_id: "wait-mid", observed_at: time(3) }),
      run({ tool_call_id: "run-new", observed_at: time(5) }),
      run({ tool_call_id: "fail-new", observed_at: time(6) }),
      run({ tool_call_id: "fail-old", observed_at: time(1) }),
      run({ tool_call_id: "done-new", observed_at: time(7), tool_status: "completed" }),
      run({ tool_call_id: "unknown-old", observed_at: time(2), tool_status: "pending" }),
    ];
    const workloads = [
      workload({ work_id: "work-old", source_call_id: "run-old", state: "running" }),
      workload({ work_id: "work-wait", source_call_id: "wait-mid", state: "waiting" }),
      workload({ work_id: "work-new", source_call_id: "run-new", state: "running" }),
      workload({ work_id: "work-fail-new", source_call_id: "fail-new", state: "failed" }),
      workload({ work_id: "work-fail-old", source_call_id: "fail-old", state: "failed" }),
    ];
    const views = buildAgentViews({ runs, workloads, turnActive: false });
    expect(views.map((view) => view.id)).toEqual([
      "run-new",
      "wait-mid",
      "run-old",
      "fail-new",
      "fail-old",
      "done-new",
      "unknown-old",
    ]);
  });
});

describe("agents with a pending request", () => {
  it("shows a running agent as waiting and leaves settled agents alone", () => {
    const views = buildAgentViews({
      runs: [
        run({ tool_call_id: "asks", waiting: true }),
        run({ tool_call_id: "done", tool_status: "complete", waiting: true }),
      ],
      turnActive: true,
    });
    expect(views.map((view) => [view.id, view.state])).toEqual([
      ["asks", "waiting"],
      ["done", "completed"],
    ]);
  });
});

describe("countAgents", () => {
  it("counts waiting agents with running ones, and failed agents", () => {
    const states: AgentState[] = [
      "running",
      "waiting",
      "failed",
      "completed",
      "failed",
      "stopped",
      "started",
      "unknown",
    ];
    const views: AgentView[] = states.map((state, index) => ({
      id: `agent-${index}`,
      state,
      hasDetails: false,
      depth: 0,
    }));
    expect(countAgents(views)).toEqual({ running: 2, failed: 2 });
  });
});

describe("buildAgentViews launches of earlier turns", () => {
  it("lets only the turn that holds a launch keep it running", () => {
    const state = (turnId: string | undefined) =>
      buildAgentViews({
        runs: [run({ turn_id: turnId })],
        turnActive: true,
        activeTurnId: "turn-2",
      })[0]?.state;

    expect(state("turn-1")).toBe("unknown");
    expect(state("turn-2")).toBe("running");
    expect(state(undefined)).toBe("running");
  });
});
