import { describe, expect, it } from "vitest";
import type {
  RunState,
  WorkloadCapabilities,
  WorkloadRunObservation,
} from "@/lib/types/background-work";
import type { Message } from "@/lib/types/http";
import {
  countRecentUnknownWorkloads,
  filterWorkloadsByQuery,
  resolveInitialBackgroundWorkTab,
  selectActiveWorkloads,
  selectHistoryWorkloads,
  selectRunningWorkloads,
  selectWorkloadsForTab,
  uniqueWorkloads,
} from "./workload-views";

const CAPABILITIES: WorkloadCapabilities = {
  discovery: "snapshot",
  output: "stream",
  transcript: false,
  parentage: false,
  reasoning_summary: false,
  attributable_usage: false,
};

function workload(
  workId: string,
  state: RunState,
  overrides: Partial<WorkloadRunObservation> = {},
): WorkloadRunObservation {
  return {
    work_id: workId,
    title: overrides.title ?? workId,
    kind: overrides.kind ?? "shell",
    state,
    capabilities: CAPABILITIES,
    revision: 1,
    ...overrides,
  };
}

describe("workload view selectors", () => {
  it.each<RunState>([
    "running",
    "waiting",
    "completed",
    "failed",
    "interrupted",
    "ended",
    "unknown",
  ])("classifies %s into exactly one shared view", (state) => {
    const rows = [workload("work-1", state)];
    const running = selectRunningWorkloads(rows).length;
    const active = selectActiveWorkloads(rows).length;
    const history = selectHistoryWorkloads(rows).length;

    // Every accepted record belongs to exactly one tab, and only running
    // records enter the composer summary.
    expect(active + history).toBe(1);
    expect(active).toBe(state === "running" || state === "waiting" ? 1 : 0);
    expect(running).toBe(state === "running" ? 1 : 0);
    expect(history).toBe(active === 1 ? 0 : 1);
  });

  it("keeps running-only summaries independent from waiting and unknown work", () => {
    const rows = [
      workload("running-shell", "running", { kind: "shell" }),
      workload("running-agent", "running", { kind: "subagent" }),
      workload("waiting-agent", "waiting", { kind: "subagent" }),
      workload("unknown-shell", "unknown", { kind: "shell" }),
      workload("completed-shell", "completed", { kind: "shell" }),
    ];

    expect(selectRunningWorkloads(rows).map((row) => row.work_id)).toEqual([
      "running-shell",
      "running-agent",
    ]);
    expect(selectActiveWorkloads(rows).map((row) => row.work_id)).toEqual([
      "running-shell",
      "running-agent",
      "waiting-agent",
    ]);
    expect(selectHistoryWorkloads(rows).map((row) => row.work_id)).toEqual([
      "unknown-shell",
      "completed-shell",
    ]);
  });

  it("never counts the same accepted row twice and prefers the newest revision", () => {
    const rows = [
      workload("work-1", "running", { revision: 1, title: "old title" }),
      workload("work-1", "completed", { revision: 2, title: "new title" }),
      workload("work-2", "running"),
    ];

    const unique = uniqueWorkloads(rows);
    expect(unique.map((row) => [row.work_id, row.revision, row.title])).toEqual([
      ["work-1", 2, "new title"],
      ["work-2", 1, "work-2"],
    ]);
    expect(selectRunningWorkloads(rows)).toHaveLength(1);
    expect(selectHistoryWorkloads(rows)).toHaveLength(1);
  });

  it("handles empty and unknown-only lists without inventing active work", () => {
    expect(selectRunningWorkloads([])).toEqual([]);
    expect(selectActiveWorkloads([])).toEqual([]);
    expect(selectHistoryWorkloads([])).toEqual([]);
    expect(resolveInitialBackgroundWorkTab([])).toBe("history");

    const unknownOnly = [workload("unknown", "unknown")];
    expect(selectRunningWorkloads(unknownOnly)).toEqual([]);
    expect(selectActiveWorkloads(unknownOnly)).toEqual([]);
    expect(selectHistoryWorkloads(unknownOnly)).toHaveLength(1);
    expect(resolveInitialBackgroundWorkTab(unknownOnly)).toBe("history");
  });

  it("selects Active when running or waiting work exists, History otherwise", () => {
    expect(resolveInitialBackgroundWorkTab([workload("running", "running")])).toBe("active");
    expect(resolveInitialBackgroundWorkTab([workload("waiting", "waiting")])).toBe("active");
    expect(resolveInitialBackgroundWorkTab([workload("completed", "completed")])).toBe("history");
    expect(resolveInitialBackgroundWorkTab([workload("unknown", "unknown")])).toBe("history");
    expect(
      selectWorkloadsForTab(
        [workload("running", "running"), workload("completed", "completed")],
        "history",
      ).map((row) => row.work_id),
    ).toEqual(["completed"]);
  });

  it("filters the selected tab by title or kind without changing order", () => {
    const rows = [
      workload("build", "running", { title: "Build watcher", kind: "shell" }),
      workload("review", "running", { title: "Review auth", kind: "subagent" }),
    ];

    expect(filterWorkloadsByQuery(rows, "  BUILD  ").map((row) => row.work_id)).toEqual(["build"]);
    expect(filterWorkloadsByQuery(rows, "subagent").map((row) => row.work_id)).toEqual(["review"]);
    expect(filterWorkloadsByQuery(rows, "")).toEqual(rows);
    expect(filterWorkloadsByQuery(rows, "missing")).toEqual([]);
  });
});

const OPENCODE_AGENT = "opencode-acp";
const USER_TIME = "2026-12-30T10:00:00Z";
const AFTER_USER_TIME = "2026-12-30T10:01:00Z";
const AFTER_LIMIT_TIME = "2026-12-30T10:00:00.000001Z";
const AGENT_TIME = "2026-12-30T10:05:00Z";

function message(
  authorType: Message["author_type"],
  createdAt: string,
): Pick<Message, "author_type" | "created_at"> {
  return { author_type: authorType, created_at: createdAt };
}

function recentUnknownCount({
  workloads,
  messages = [message("user", USER_TIME), message("agent", AGENT_TIME)],
  agentName = OPENCODE_AGENT,
  commandWait = null,
  processDetected = false,
}: {
  workloads: WorkloadRunObservation[];
  messages?: ReturnType<typeof message>[];
  agentName?: string | null;
  commandWait?: Parameters<typeof countRecentUnknownWorkloads>[0]["commandWait"];
  processDetected?: boolean;
}) {
  return countRecentUnknownWorkloads({
    agentName,
    workloads,
    messages,
    commandWait,
    processDetected,
  });
}

describe("countRecentUnknownWorkloads boundaries", () => {
  it("leaves out subagents, which History does not list", () => {
    const rows = [workload("child", "unknown", { kind: "subagent", started_at: AFTER_USER_TIME })];

    expect(recentUnknownCount({ workloads: rows })).toBe(0);
  });

  const messages = [message("user", USER_TIME), message("agent", AGENT_TIME)];

  it("counts only recent unknown jobs across waiting and terminal history", () => {
    const rows = [
      workload("unknown-before", "unknown", { started_at: "2026-12-30T09:59:59Z" }),
      workload("unknown-at-limit", "unknown", { started_at: USER_TIME }),
      workload("unknown-after", "unknown", { started_at: AFTER_LIMIT_TIME }),
      workload("unknown-after-2", "unknown", { started_at: AFTER_USER_TIME }),
      workload("waiting-after", "waiting", { started_at: "2026-12-30T10:02:00Z" }),
      workload("completed-after", "completed", { started_at: "2026-12-30T10:03:00Z" }),
      workload("failed-after", "failed", { started_at: "2026-12-30T10:04:00Z" }),
      workload("ended-after", "ended", { started_at: "2026-12-30T10:05:00Z" }),
    ];

    expect(recentUnknownCount({ workloads: rows, messages })).toBe(2);
  });

  it("hides the count when a running job, command wait or process is shown", () => {
    const recentUnknown = workload("recent", "unknown", { started_at: AFTER_USER_TIME });
    const running = workload("running", "running", { started_at: "2026-12-30T10:02:00Z" });
    const commandWait = {
      phase: "live" as const,
      active: 1,
      completed: 0,
      failed: 0,
      interrupted: 0,
      started: 1,
      observed: 1,
    };

    expect(recentUnknownCount({ workloads: [recentUnknown, running], messages })).toBe(0);
    expect(recentUnknownCount({ workloads: [recentUnknown], messages, commandWait })).toBe(0);
    expect(
      recentUnknownCount({ workloads: [recentUnknown], messages, processDetected: true }),
    ).toBe(0);
  });

  it("uses the oldest message when the loaded window has no user message", () => {
    const rows = [
      workload("before-oldest", "unknown", { started_at: "2026-12-30T09:59:59Z" }),
      workload("at-oldest", "unknown", { started_at: USER_TIME }),
      workload("after-oldest", "unknown", { started_at: "2026-12-30T10:00:01Z" }),
      workload("after-later", "unknown", { started_at: "2026-12-30T10:06:00Z" }),
    ];
    const agentMessages = [message("agent", AGENT_TIME), message("agent", USER_TIME)];

    expect(recentUnknownCount({ workloads: rows, messages: agentMessages })).toBe(2);
    expect(recentUnknownCount({ workloads: rows, messages: [] })).toBe(0);
  });
});

describe("countRecentUnknownWorkloads ownership and freshness", () => {
  const messages = [message("user", USER_TIME)];
  const recent = [workload("recent", "unknown", { started_at: AFTER_USER_TIME })];

  it("returns zero for another agent type and ignores missing or invalid boundaries", () => {
    expect(recentUnknownCount({ workloads: recent, messages, agentName: "codex-acp" })).toBe(0);
    expect(recentUnknownCount({ workloads: recent, messages, agentName: null })).toBe(0);
    expect(
      recentUnknownCount({
        workloads: [
          workload("missing-started", "unknown"),
          workload("invalid-started", "unknown", { started_at: "2026-02-30T00:00:00Z" }),
        ],
        messages,
      }),
    ).toBe(0);
    expect(recentUnknownCount({ workloads: recent, messages: [message("user", "invalid")] })).toBe(
      0,
    );
  });

  it("uses the newest revision once for duplicate work ids", () => {
    const rows = [
      workload("work", "unknown", { revision: 1, started_at: AFTER_USER_TIME }),
      workload("work", "unknown", { revision: 2, started_at: "2026-12-30T10:02:00Z" }),
      workload("work", "completed", { revision: 3, started_at: "2026-12-30T10:03:00Z" }),
    ];

    expect(recentUnknownCount({ workloads: rows, messages })).toBe(0);
    expect(recentUnknownCount({ workloads: rows.slice(0, 2), messages })).toBe(1);
  });
});
