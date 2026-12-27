import { expect, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";

// The legacy launch creates a tracked job. End that job while the scripted
// process probe still reports live, leaving only host evidence.
export async function showProcessFallback(page: Page, apiClient: ApiClient, sessionId: string) {
  const processChip = page.getByTestId("background-process-chip");
  await expect(page.getByTestId("background-work-chip")).toBeVisible();
  await expect(processChip).toHaveCount(0);
  const { workloads } = await apiClient.listBackgroundWorkloads(sessionId);
  expect(workloads).toHaveLength(1);
  const [job] = workloads;
  if (!job) throw new Error("Missing detached job");
  await apiClient.recordBackgroundWorkload(sessionId, {
    work_id: job.work_id,
    title: job.title,
    kind: "shell",
    state: "ended",
    revision: (job.revision ?? 0) + 1,
  });
  await expect(processChip).toBeVisible();
  return processChip;
}
