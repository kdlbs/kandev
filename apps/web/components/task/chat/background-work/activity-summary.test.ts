import { createInstance, type TFunction } from "i18next";
import { describe, expect, it } from "vitest";
import messages from "@/src/locales/en/task.json";
import type { RunState, WorkloadRunObservation } from "@/lib/types/background-work";
import type { CommandWait, Message } from "@/lib/types/http";
import type { AgentState, AgentView } from "@/lib/subagents/subagent-views";
import { countRecentFailures, latestUserMessageTime, summarizeActivity } from "./activity-summary";

const BASE_TIME = "2026-12-30T10:00:00Z";
const LATER = "2026-12-30T10:01:00Z";
const LATEST = "2026-12-30T10:02:00Z";
const SESSION_ID = "session-1";
const TASK_ID = "task-1";
const WAIT_AGENT = "wait-agent";

async function english(): Promise<TFunction> {
  return createInstance().init({ lng: "en", resources: { en: { task: messages } } });
}

function agent(id: string, state: AgentState, overrides: Partial<AgentView> = {}): AgentView {
  return {
    id,
    title: id,
    state,
    hasDetails: true,
    depth: 0,
    ...overrides,
  };
}

function workload(
  id: string,
  state: RunState,
  overrides: Partial<WorkloadRunObservation> = {},
): WorkloadRunObservation {
  return {
    work_id: id,
    title: id,
    kind: "shell",
    state,
    capabilities: {
      discovery: "snapshot",
      output: "none",
      transcript: false,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    },
    revision: 1,
    ...overrides,
  };
}

function childWorkload(id: string, state: RunState): WorkloadRunObservation {
  return workload(id, state, { kind: "subagent", title: `Agent ${id}` });
}

function userMessage(createdAt: string, id = `user-${createdAt}`): Message {
  return {
    id,
    session_id: SESSION_ID as Message["session_id"],
    task_id: TASK_ID as Message["task_id"],
    author_type: "user",
    type: "message",
    content: "go",
    created_at: createdAt,
  };
}

function agentMessage(authorType: "agent" | "user", createdAt: string): Message {
  return {
    ...userMessage(createdAt),
    id: `message-${authorType}-${createdAt}`,
    author_type: authorType,
  };
}

async function runSummary(input: {
  agents?: AgentView[];
  runningWorkloads?: WorkloadRunObservation[];
  workloads?: WorkloadRunObservation[];
  commandWait?: CommandWait | null;
  prompts?: Message[];
}) {
  return summarizeActivity({
    agents: input.agents ?? [],
    runningWorkloads: input.runningWorkloads ?? [],
    workloads: input.workloads ?? [],
    commandWait: input.commandWait,
    prompts: input.prompts ?? [],
    t: await english(),
  });
}

function commandWait(overrides: Partial<CommandWait> = {}): CommandWait {
  return {
    phase: "live",
    active: 0,
    started: 0,
    observed: 0,
    completed: 0,
    failed: 0,
    interrupted: 0,
    ...overrides,
  };
}

describe("combined activity labels", () => {
  it.each([
    {
      name: "running agents and running background jobs",
      agents: [agent("a", "running"), agent("b", "running")],
      running: [workload("w1", "running"), workload("w2", "running")],
      expected: "2 agents · 2 background",
      kinds: ["agents", "background"],
    },
    {
      name: "one running agent",
      agents: [agent("a", "running")],
      expected: "1 agent",
      kinds: ["agents"],
    },
    {
      name: "three running background jobs",
      agents: [],
      running: [workload("w1", "running"), workload("w2", "running"), workload("w3", "running")],
      expected: "3 background",
      kinds: ["background"],
    },
    {
      name: "one running agent and one recent failed agent",
      agents: [agent("a", "running"), agent("b", "failed", { finishedAt: LATER })],
      prompts: [userMessage(BASE_TIME)],
      expected: "1 agent · 1 failed",
      kinds: ["agents", "failed"],
    },
    {
      name: "one recent failed background job",
      workloads: [workload("w1", "failed", { finished_at: LATER })],
      prompts: [userMessage(BASE_TIME)],
      expected: "1 failed",
      kinds: ["failed"],
    },
    {
      name: "two recent failures",
      agents: [agent("a", "failed", { finishedAt: LATER })],
      workloads: [workload("w1", "failed", { finished_at: LATER })],
      prompts: [userMessage(BASE_TIME)],
      expected: "2 failed",
      kinds: ["failed"],
    },
    {
      name: "agents, background jobs, and failures",
      agents: [agent("a", "running"), agent("b", "failed", { finishedAt: LATER })],
      running: [workload("w1", "running")],
      workloads: [workload("w1", "running")],
      prompts: [userMessage(BASE_TIME)],
      expected: "1 agent · 1 background · 1 failed",
      kinds: ["agents", "background", "failed"],
    },
  ])("renders $name", async ({ agents, running, workloads, prompts, expected, kinds }) => {
    const result = await runSummary({
      agents,
      runningWorkloads: running,
      workloads: workloads ?? running,
      prompts,
    });
    expect(result.label).toBe(expected);
    expect(result.segments.map((segment) => segment.kind)).toEqual(kinds);
  });

  it("is hidden when nothing runs and nothing failed recently", async () => {
    const result = await runSummary({
      agents: [agent("done", "completed"), agent("stopped", "stopped")],
      workloads: [workload("done", "completed")],
      prompts: [userMessage(BASE_TIME)],
    });
    expect(result.visible).toBe(false);
    expect(result.segments).toEqual([]);
  });
});

describe("combined activity label counts", () => {
  it("counts running and waiting agents but not stopped, started, or unknown agents", async () => {
    const result = await runSummary({
      agents: [
        agent("run", "running"),
        agent("wait", "waiting"),
        agent("stop", "stopped"),
        agent("start", "started"),
        agent("unknown", "unknown"),
      ],
    });
    expect(result.runningAgents).toBe(2);
    expect(result.label).toBe("2 agents");
  });

  it("counts foreground and background agents separately from background jobs", async () => {
    const result = await runSummary({
      agents: [
        agent("foreground", "running"),
        agent("workload-agent", "running", { workload: childWorkload("sub-1", "running") }),
      ],
      runningWorkloads: [
        workload("job-1", "running"),
        childWorkload("sub-1", "running"),
        childWorkload("sub-2", "running"),
      ],
      workloads: [
        workload("job-1", "running"),
        childWorkload("sub-1", "running"),
        childWorkload("sub-2", "running"),
      ],
    });
    expect(result.label).toBe("2 agents · 1 background");
  });
});

describe("recent failures", () => {
  it("uses agent and job finish times, falling back to start times", async () => {
    const result = await runSummary({
      agents: [
        agent("finished-after", "failed", { finishedAt: LATER, startedAt: BASE_TIME }),
        agent("started-after", "failed", { startedAt: LATER }),
        agent("finished-before", "failed", { finishedAt: BASE_TIME, startedAt: BASE_TIME }),
      ],
      workloads: [
        workload("job-finished", "failed", { finished_at: LATER, started_at: BASE_TIME }),
        workload("job-started", "failed", { started_at: LATER }),
      ],
      prompts: [userMessage(BASE_TIME)],
    });
    expect(result.failed).toBe(4);
    expect(result.label).toBe("4 failed");
  });

  it("does not count a finish equal to the newest user message", async () => {
    const result = await runSummary({
      agents: [agent("equal", "failed", { finishedAt: LATER })],
      workloads: [workload("equal-job", "failed", { finished_at: LATER })],
      prompts: [userMessage(LATER)],
    });
    expect(result.failed).toBe(0);
    expect(result.visible).toBe(false);
  });

  it("counts nothing without a loaded user message", async () => {
    const result = await runSummary({
      agents: [agent("failed", "failed", { finishedAt: LATER })],
      workloads: [workload("failed-job", "failed", { finished_at: LATER })],
    });
    expect(result.failed).toBe(0);
    expect(result.visible).toBe(false);
  });

  it("clears after a new user message", async () => {
    const agents = [agent("failed", "failed", { finishedAt: LATER })];
    const oldTurn = await runSummary({
      agents,
      prompts: [userMessage(BASE_TIME)],
    });
    expect(oldTurn.failed).toBe(1);
    const newTurn = await runSummary({
      agents,
      prompts: [userMessage(BASE_TIME), userMessage(LATEST)],
    });
    expect(newTurn.failed).toBe(0);
    expect(newTurn.visible).toBe(false);
  });

  it("uses only user messages and ignores malformed timestamps", async () => {
    const msgs = [
      agentMessage("agent", LATEST),
      userMessage("not-a-time", "bad"),
      userMessage(BASE_TIME, "good"),
    ];
    expect(latestUserMessageTime(msgs)).toBe(BigInt(Date.parse(BASE_TIME)) * BigInt(1_000_000));
    const failed = countRecentFailures({
      agents: [agent("failed", "failed", { finishedAt: LATER })],
      workloads: [],
      newestUserMessageAt: latestUserMessageTime(msgs),
    });
    expect(failed).toBe(1);
  });
});

describe("combined command wait labels", () => {
  it.each([
    {
      name: "finished command wait without agents",
      wait: commandWait({ phase: "awaiting", completed: 1, finished_work_ids: ["job"] }),
      jobs: [workload("job", "completed")],
      agents: [],
      expected: "1 finished",
    },
    {
      name: "failed command wait without agents",
      wait: commandWait({ phase: "inspect", failed: 1, finished_work_ids: ["job"] }),
      jobs: [workload("job", "failed", { finished_at: LATER })],
      agents: [],
      messages: [userMessage(BASE_TIME)],
      expected: "1 failed",
      kinds: ["failed"],
    },
    {
      name: "active command wait without agents",
      wait: commandWait({ phase: "live", active: 1, live_work_ids: ["job"] }),
      jobs: [workload("job", "running")],
      agents: [],
      expected: "1 background",
    },
    {
      name: "finished command wait with a running agent",
      wait: commandWait({ phase: "awaiting", completed: 1, finished_work_ids: ["job"] }),
      jobs: [workload("job", "completed")],
      agents: [agent("a", "running")],
      expected: "1 agent · 1 finished",
    },
    {
      name: "active command wait with a running agent",
      wait: commandWait({ phase: "live", active: 1, live_work_ids: ["job"] }),
      jobs: [workload("job", "running")],
      agents: [agent("a", "running")],
      expected: "1 agent · 1 background",
    },
    {
      name: "failed command wait with a running agent",
      wait: commandWait({ phase: "inspect", failed: 1, finished_work_ids: ["job"] }),
      jobs: [workload("job", "failed", { finished_at: LATER })],
      agents: [agent("a", "running")],
      messages: [userMessage(BASE_TIME)],
      expected: "1 agent · 1 failed",
      kinds: ["agents", "failed"],
    },
    {
      name: "subagent-only command wait is not counted as background",
      wait: commandWait({
        phase: "live",
        active: 1,
        live_work_ids: ["sub-1"],
      }),
      jobs: [childWorkload("sub-1", "running")],
      agents: [agent("a", "running", { workload: childWorkload("sub-1", "running") })],
      expected: "1 agent",
      kinds: ["agents"],
    },
  ])("$name", async ({ name, wait, jobs, agents, expected, messages, kinds }) => {
    const result = await runSummary({
      agents,
      runningWorkloads: jobs.filter((job) => job.state === "running"),
      workloads: jobs,
      commandWait: wait,
      prompts: messages,
    });
    expect(result.label, name).toBe(expected);
    if (kinds)
      expect(
        result.segments.map((segment) => segment.kind),
        name,
      ).toEqual(kinds);
  });

  it("keeps a command-wait subagent row in the Agents section", async () => {
    const subagentJob = childWorkload("sub-old", "failed");
    const result = await runSummary({
      agents: [
        agent("sub-old", "failed", {
          finishedAt: LATER,
          startedAt: BASE_TIME,
          workload: subagentJob,
        }),
      ],
      workloads: [subagentJob],
      commandWait: commandWait({ phase: "inspect", failed: 1, finished_work_ids: ["sub-old"] }),
      prompts: [userMessage(BASE_TIME)],
    });
    expect(result.summaryAgents.map((entry) => entry.id)).toEqual(["sub-old"]);
    expect(result.label).toBe("1 failed");
  });
});

describe("summary agent selection and order", () => {
  it("lists running and waiting agents before recent finished agents", async () => {
    const result = await runSummary({
      agents: [
        agent("old", "completed", { finishedAt: BASE_TIME, startedAt: BASE_TIME }),
        agent("recent", "completed", { finishedAt: LATER, startedAt: BASE_TIME }),
        agent("waiting", "waiting"),
        agent("running", "running"),
        agent("failed", "failed", { finishedAt: LATER }),
      ],
      prompts: [userMessage(BASE_TIME)],
    });
    expect(result.summaryAgents.map((entry) => entry.id)).toEqual([
      "waiting",
      "running",
      "recent",
      "failed",
    ]);
  });

  it("includes wait-referenced agents and omits all finished agents without a user message", async () => {
    const waitJob = childWorkload(WAIT_AGENT, "failed");
    const result = await runSummary({
      agents: [
        agent("completed", "completed", { finishedAt: LATER }),
        agent(WAIT_AGENT, "failed", { finishedAt: BASE_TIME, workload: waitJob }),
      ],
      workloads: [waitJob],
      commandWait: commandWait({ phase: "inspect", failed: 1, finished_work_ids: [WAIT_AGENT] }),
      prompts: [],
    });
    expect(result.summaryAgents.map((entry) => entry.id)).toEqual([WAIT_AGENT]);
  });
});
