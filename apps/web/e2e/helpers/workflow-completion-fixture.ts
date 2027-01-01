import { expect, type Page } from "@playwright/test";
import type { SidebarTaskPageResponse, WorkflowSnapshot } from "@/lib/types/http";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";

const COMPLETION_SUMMARY: TaskStatusSummary = {
  revision: 901,
  updated_at: "2099-01-01T00:00:00Z",
  workflow_completion: {
    kind: "condition",
    state: "blocked",
    reason: "check_registration_unknown",
    expected: "A ready PR with required checks passing.",
    observed: "Check registration is unconfirmed.",
    version: "completion-v1",
    url: "https://github.com/kdlbs/kandev/pull/42",
  },
};

const NEXT_COMPLETION_SUMMARY: TaskStatusSummary = {
  revision: 902,
  updated_at: "2099-01-01T00:01:00Z",
  workflow_completion: {
    kind: "condition",
    state: "checking",
    reason: "checking",
    expected: "A ready PR with required checks passing.",
    observed: "Refreshing the linked PR checks.",
    version: "completion-v2",
  },
};

export type WorkflowCompletionFixtureMode = "blocked" | "checking" | "ready" | "fail";

export type WorkflowCompletionFixtureOptions = {
  summary?: TaskStatusSummary;
  mode?: WorkflowCompletionFixtureMode;
};

type RecoveryCall = {
  action: "retry" | "selection";
  body: Record<string, unknown>;
};

type CompletionSummary = TaskStatusSummary["workflow_completion"];

function summaryForMode(
  mode: WorkflowCompletionFixtureMode,
  base: TaskStatusSummary,
): TaskStatusSummary {
  switch (mode) {
    case "checking":
      return NEXT_COMPLETION_SUMMARY;
    case "ready":
      return {
        revision: 903,
        updated_at: "2099-01-01T00:02:00Z",
        workflow_completion: {
          kind: "condition",
          state: "ready",
          reason: "checks_passed",
          expected: "A ready PR with required checks passing.",
          observed: "Checks passed for PR #42.",
          version: "completion-v3",
          url: "https://github.com/kdlbs/kandev/pull/42",
        },
      };
    default:
      return base;
  }
}

export async function installWorkflowCompletionFixture(
  page: Page,
  taskId: string,
  options: WorkflowCompletionFixtureOptions = {},
) {
  const calls: RecoveryCall[] = [];
  const baseSummary = options.summary ?? COMPLETION_SUMMARY;
  let mode: WorkflowCompletionFixtureMode = options.mode ?? "blocked";
  let override: CompletionSummary;
  let cleared = false;
  const currentSummary = (): TaskStatusSummary =>
    override
      ? { ...baseSummary, workflow_completion: override }
      : summaryForMode(mode, baseSummary);

  await page.addInitScript(
    ({ taskId, summary }) => {
      let boot: unknown;
      Object.defineProperty(window, "__KANDEV_BOOT_PAYLOAD__", {
        configurable: true,
        get: () => boot,
        set: (payload) => {
          const task = (
            payload as {
              entities?: {
                tasks?: Record<string, { status_summary?: unknown; statusSummary?: unknown }>;
              };
            }
          )?.entities?.tasks?.[taskId];
          if (task) {
            task.status_summary = summary;
            task.statusSummary = summary;
          }
          boot = payload;
        },
      });
    },
    { taskId, summary: baseSummary },
  );

  await page.route("**/api/v1/workspaces/*/sidebar/query*", async (route) => {
    const response = await route.fetch();
    const data = (await response.json()) as SidebarTaskPageResponse;
    for (const entry of data.entries) {
      if (entry.task?.id === taskId) entry.task.status_summary = currentSummary();
    }
    await route.fulfill({ response, json: data });
  });

  await page.route("**/api/v1/workflows/*/snapshot*", async (route) => {
    const response = await route.fetch();
    const snapshot = (await response.json()) as WorkflowSnapshot;
    const task = snapshot.tasks.find((candidate) => candidate.id === taskId);
    if (task) task.status_summary = currentSummary();
    await route.fulfill({ response, json: snapshot });
  });

  await page.route(
    new RegExp(`/api/v1/tasks/${taskId}/workflow-completion(?:/retry|/selection)?$`),
    async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      if (request.method() === "GET") {
        if (cleared) {
          await route.fulfill({ json: { version: "v6", actions: [], links: [] } });
          return;
        }
        if (mode === "fail") {
          await route.fulfill({ status: 500, json: { error: "workflow completion unavailable" } });
          return;
        }
        const snapshot = currentSummary();
        const completion = snapshot.workflow_completion as CompletionSummary;
        await route.fulfill({
          json: {
            summary: completion,
            version: completion?.version ?? "completion-v1",
            actions: mode === "ready" || mode === "checking" ? [] : ["retry", "selection"],
            links:
              mode === "ready" || mode === "checking"
                ? []
                : [{ id: "linked-pr-42", label: "PR #42: Implement workflow completion" }],
          },
        });
        return;
      }

      const action = url.pathname.endsWith("/retry") ? "retry" : "selection";
      calls.push({ action, body: request.postDataJSON() as Record<string, unknown> });
      if (mode === "fail") {
        await route.fulfill({ status: 500, json: { error: "workflow completion refresh failed" } });
        return;
      }
      const next = summaryForMode(mode === "blocked" ? "checking" : mode, baseSummary);
      const completion = next.workflow_completion as CompletionSummary;
      await route.fulfill({
        json: {
          operation_id: `${action}-completion-operation`,
          version: completion?.version ?? "completion-v2",
          summary: completion,
        },
      });
    },
  );

  return {
    calls,
    async showApprovals(capture: (name: string) => Promise<void>) {
      const status = page.getByTestId("task-workflow-completion-status");
      const run = "https://github.com/kdlbs/kandev/actions/runs/99";
      const pr = "https://github.com/kdlbs/kandev/pull/42";
      for (const [reason, title, url, name] of [
        ["workflow_approval_required", "Waiting for workflow approval", run, "fork-approval"],
        [
          "deployment_approval_required",
          "Waiting for deployment approval",
          run,
          "deployment-approval",
        ],
        ["approval_missing", "Waiting for PR review", pr, "pr-review"],
        ["required_check_running", "Required checks are running", run, "running"],
      ] as const) {
        override = {
          kind: "condition",
          state: "blocked",
          reason,
          version: "v5",
          url,
          expected: "A ready PR with required checks passing.",
          observed: title,
        };
        await page.evaluate(() => window.dispatchEvent(new Event("online")));
        await expect(status.getByRole("status")).toHaveText(title);
        await expect(
          status.getByRole("link", { name: url === run ? "View run" : "View PR" }),
        ).toHaveAttribute("href", url);
        await expect(status.getByRole("button", { name: "Check again" })).toBeEnabled();
        await capture(name);
      }
      cleared = true;
      await page.evaluate(() => window.dispatchEvent(new Event("online")));
      await expect(status).toHaveCount(0);
      await capture("cleared");
      cleared = false;
      override = undefined;
      await page.evaluate(() => window.dispatchEvent(new Event("online")));
      await expect(status.getByRole("status")).toHaveText(
        "Kandev couldn't verify all required checks.",
      );
    },
    setMode(next: WorkflowCompletionFixtureMode) {
      mode = next;
    },
  };
}

export { COMPLETION_SUMMARY, NEXT_COMPLETION_SUMMARY };
