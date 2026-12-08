import { type Page } from "@playwright/test";
import { expect } from "../../fixtures/test-base";

type BackgroundWorkApi = {
  listBackgroundWorkloads: (sessionId: string) => Promise<{
    workloads: Array<{
      work_id: string;
      title: string;
      kind?: string;
      state: string;
      source_call_id?: string;
      finished_at?: string | null;
    }>;
  }>;
};

export type SubagentWorkload = {
  workId: string;
  sourceCallId: string;
  state: string;
  finishedAt: string;
};

async function subagentWorkloads(apiClient: BackgroundWorkApi, sessionId: string) {
  const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
  return workloads.filter((workload) => workload.kind === "subagent");
}

/**
 * Asserts the durable projection keeps exactly one subagent row, keyed by the
 * launch tool call, and that it settled with a completion timestamp.
 */
export async function expectSingleCompletedSubagentWorkload(
  apiClient: BackgroundWorkApi,
  sessionId: string,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const rows = await subagentWorkloads(apiClient, sessionId);
        if (rows.length !== 1) return `rows:${rows.length}`;
        const row = rows[0];
        if (!row) return "rows:0";
        return `${row.state}|${row.work_id === row.source_call_id}|${Boolean(row.finished_at)}`;
      },
      {
        timeout: 30_000,
        message: "expected exactly one completed subagent workload keyed by its launch tool call",
      },
    )
    .toBe("completed|true|true");
}

export async function readSingleCompletedSubagentWorkload(
  apiClient: BackgroundWorkApi,
  sessionId: string,
): Promise<SubagentWorkload> {
  await expectSingleCompletedSubagentWorkload(apiClient, sessionId);
  const rows = await subagentWorkloads(apiClient, sessionId);
  const row = rows[0];
  if (!row) throw new Error("completed subagent workload disappeared after the assertion");
  return {
    workId: row.work_id,
    sourceCallId: row.source_call_id ?? "",
    state: row.state,
    finishedAt: row.finished_at ?? "",
  };
}

/**
 * Asserts a resume or reload neither duplicates the subagent row nor rewrites
 * its original completion timestamp.
 */
export async function expectSubagentWorkloadPreserved(
  apiClient: BackgroundWorkApi,
  sessionId: string,
  workload: SubagentWorkload,
): Promise<void> {
  await expect
    .poll(
      async () => {
        const rows = await subagentWorkloads(apiClient, sessionId);
        if (rows.length !== 1) return `rows:${rows.length}`;
        const row = rows[0];
        if (!row) return "rows:0";
        return [
          row.state,
          row.work_id === workload.workId,
          row.source_call_id === workload.sourceCallId,
          row.finished_at === workload.finishedAt,
        ].join("|");
      },
      {
        timeout: 30_000,
        message: "expected the original completed subagent workload to stay settled",
      },
    )
    .toBe("completed|true|true|true");
}

export async function expectNoBackgroundJobsChip(page: Page): Promise<void> {
  await expect(page.getByTestId("background-work-chip")).toHaveCount(0);
}
