import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import type { WsWatcher } from "../../helpers/causal-waits";

export const RICH_OUTPUT_FILE = "rich-output-report.txt";
export const RICH_OUTPUT_FILE_CONTENT = "RICH_OUTPUT_FILE_PREVIEW\nchecks=38\nfailures=0\n";
export const RICH_OUTPUT_FILE_UPDATED_CONTENT =
  "RICH_OUTPUT_FILE_PREVIEW_UPDATED\nchecks=99\nfailures=0\n";
export const RICH_OUTPUT_IMAGE = "rich-output-image.PNG";
export const RICH_OUTPUT_MISSING_MESSAGE = "File not found in the workspace.";

export async function reopenRichOutputPreviewWithCurrentContents({
  card,
  repositoryPath,
  watcher,
  touch,
  onMissingFile,
}: {
  card: Locator;
  repositoryPath: string;
  watcher: WsWatcher;
  touch: boolean;
  onMissingFile?: () => Promise<void>;
}): Promise<void> {
  const filePath = path.join(repositoryPath, RICH_OUTPUT_FILE);
  const originalContent = fs.readFileSync(filePath, "utf8");
  const toggle = card.getByTestId("rich-output-file-preview-toggle");
  const activate = () => (touch ? toggle.tap() : toggle.click());

  try {
    fs.rmSync(filePath, { force: true });
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    const missingReply = watcher
      .waitForResponse("workspace.file.get", {
        requestWhere: (payload) => payload.path === RICH_OUTPUT_FILE,
      })
      .then(
        () => Promise.reject(new Error("missing-file read unexpectedly succeeded")),
        () => undefined,
      );
    await activate();
    await missingReply;
    await expect(card).toContainText(RICH_OUTPUT_MISSING_MESSAGE);
    await expect(card).not.toContainText(RICH_OUTPUT_FILE_CONTENT.trim());
    await onMissingFile?.();

    await activate();
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    fs.writeFileSync(filePath, originalContent);
    await Promise.all([
      watcher.waitForResponse("workspace.file.get", {
        requestWhere: (payload) => payload.path === RICH_OUTPUT_FILE,
      }),
      activate(),
    ]);
    await expect(card).toContainText(RICH_OUTPUT_FILE_CONTENT.trim());

    await activate();
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    await expect(card).not.toContainText(RICH_OUTPUT_FILE_CONTENT.trim());
    fs.writeFileSync(filePath, RICH_OUTPUT_FILE_UPDATED_CONTENT);

    await Promise.all([
      watcher.waitForResponse("workspace.file.get", {
        requestWhere: (payload) => payload.path === RICH_OUTPUT_FILE,
      }),
      activate(),
    ]);
    await expect(card).toContainText(RICH_OUTPUT_FILE_UPDATED_CONTENT.trim());
    await expect(card).not.toContainText(RICH_OUTPUT_FILE_CONTENT.trim());
  } finally {
    fs.writeFileSync(filePath, originalContent);
  }
}

export function seedRichOutputImage(repositoryPath: string) {
  fs.copyFileSync(
    path.resolve(__dirname, "../../fixtures/rich-output-image.png"),
    path.join(repositoryPath, RICH_OUTPUT_IMAGE),
  );
  return {
    version: 2,
    catalog_version: 1,
    title: "Image evidence",
    spec: {
      root: "report",
      elements: {
        report: { type: "Stack", props: { direction: "vertical" }, children: ["image", "text"] },
        image: { type: "FilePreview", props: { path: RICH_OUTPUT_IMAGE }, children: [] },
        text: { type: "FilePreview", props: { path: RICH_OUTPUT_FILE }, children: [] },
      },
    },
  };
}

const RICH_OUTPUT_CSV = "rich-output-chart-data.csv";
const RICH_OUTPUT_CSV_CONTENT = [
  "recorded_at,route,p50_ms,p95_ms,requests,errors",
  "2026-08-12T10:00:00Z,/api,18.2,29.4,2400,12",
  "2026-08-13T10:00:00Z,/health,16.4,26.1,800,2",
  "2026-08-14T10:00:00Z,/events,15.9,24.8,1700,7",
  "",
].join("\n");

function richOutputScript(): string {
  const payload = {
    version: 2,
    catalog_version: 1,
    title: "Release health",
    description: "Focused verification from the current workspace.",
    spec: {
      root: "report",
      elements: {
        report: {
          type: "Stack",
          props: { direction: "vertical" },
          children: ["overview", "latency", "requests", "evidence"],
        },
        overview: {
          type: "Stack",
          props: { direction: "horizontal" },
          children: ["checks", "interpretation"],
        },
        checks: { type: "Group", props: { title: "Checks" }, children: ["counts"] },
        counts: {
          type: "Metrics",
          props: {
            items: [
              { label: "Passed", value: "38", detail: "Focused checks" },
              { label: "Failed", value: "0" },
              { label: "Coverage", value: "94%" },
            ],
          },
          children: [],
        },
        interpretation: { type: "Group", props: { title: "Interpretation" }, children: ["note"] },
        note: {
          type: "Text",
          props: { text: "Focused checks passed. Charts retain accepted CSV data." },
          children: [],
        },
        latency: {
          type: "Chart",
          props: {
            chart_type: "line",
            title: "Latency over time",
            summary: "p95 latency from the workspace CSV.",
            csv: {
              path: RICH_OUTPUT_CSV,
              x_column: "recorded_at",
              series: [{ column: "p95_ms", label: "p95" }],
            },
          },
          children: [],
        },
        requests: {
          type: "Chart",
          props: {
            chart_type: "bar",
            title: "Requests by route",
            summary: "Request and error counts from the same workspace CSV.",
            csv: {
              path: RICH_OUTPUT_CSV,
              x_column: "route",
              series: [
                { column: "requests", label: "Requests" },
                { column: "errors", label: "Errors" },
              ],
            },
          },
          children: [],
        },
        evidence: {
          type: "FilePreview",
          props: {
            path: RICH_OUTPUT_FILE,
            title: "Raw verification report",
            caption: "Workspace-backed evidence. Loaded only when requested.",
          },
          children: [],
        },
      },
    },
  };
  return [
    `e2e:mcp:kandev-rich-output:show_rich_output_kandev(${JSON.stringify(payload)})`,
    'e2e:message("Rich output complete.")',
  ].join("\n");
}

export async function seedRichOutputTask({
  page,
  apiClient,
  seedData,
  title,
  historical = false,
  failureRetry = false,
  taskArtifacts = false,
  payload,
}: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  title: string;
  historical?: boolean;
  failureRetry?: boolean;
  taskArtifacts?: boolean;
  payload?: unknown;
}): Promise<SessionPage> {
  fs.writeFileSync(path.join(seedData.repositoryPath, RICH_OUTPUT_FILE), RICH_OUTPUT_FILE_CONTENT);
  fs.writeFileSync(path.join(seedData.repositoryPath, RICH_OUTPUT_CSV), RICH_OUTPUT_CSV_CONTENT);
  let description = richOutputScript();
  if (failureRetry) description = 'e2e:message("Rich output retry fixture ready.")';
  if (taskArtifacts) description = "e2e:rich-output-task-artifacts";
  if (payload)
    description = `e2e:mcp:kandev-rich-output:show_rich_output_kandev(${JSON.stringify(payload)})\ne2e:message("Rich output complete.")`;
  if (historical) description = 'e2e:message("Historical replay fixture.")';
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
      ...(taskArtifacts ? { executor_profile_id: seedData.worktreeExecutorProfileId } : {}),
    },
  );
  if (historical) {
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.find((entry) => entry.id === task.session_id)?.state;
        },
        { timeout: 30_000 },
      )
      .toBe("WAITING_FOR_INPUT");
    const snapshot = {
      version: 1,
      resolved_charts: [
        {
          block_index: 0,
          labels: ["Accepted sample"],
          series: [{ label: "p95 (ms)", values: [29.4] }],
        },
      ],
    };
    const input = {
      version: 1,
      title: "Historical health",
      blocks: [
        {
          type: "chart",
          chart_type: "bar",
          title: "Historical latency",
          summary: "Stored CSV sample",
          csv: {
            path: "removed.csv",
            x_column: "time",
            series: [{ column: "ms", label: "p95 (ms)" }],
          },
        },
        { type: "metrics", items: [{ label: "Passed", value: "38" }] },
        { type: "file", path: RICH_OUTPUT_FILE },
      ],
    };
    const toolName = "mcp__kandev__show_rich_output_kandev";
    await apiClient.seedSessionMessage(task.session_id, {
      type: "tool_call",
      content: toolName,
      authorType: "agent",
      newTurn: true,
      turnStartedAt: new Date().toISOString(),
      turnCompletedAt: new Date().toISOString(),
      metadata: {
        tool_call_id: "historical-rich-output",
        title: toolName,
        status: "complete",
        normalized: {
          kind: "generic",
          generic: {
            name: "other",
            input,
            output: {
              content: [{ type: "text", text: JSON.stringify(snapshot) }],
              structuredContent: snapshot,
            },
          },
        },
      },
    });
  }
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  if (failureRetry) {
    await seedRichOutputFailureMessage(
      apiClient,
      task.session_id,
      'StatusList item "Build" has unsupported status "success".',
    );
    await seedRichOutputSuccessMessage(apiClient, task.session_id);
  }
  return session;
}

export async function seedRichOutputFailureMessage(
  apiClient: ApiClient,
  sessionId: string,
  diagnostic: string,
): Promise<void> {
  const toolName = "mcp__kandev__show_rich_output_kandev";
  await apiClient.seedSessionMessage(sessionId, {
    type: "tool_call",
    content: toolName,
    authorType: "agent",
    newTurn: true,
    turnStartedAt: new Date().toISOString(),
    turnCompletedAt: new Date().toISOString(),
    metadata: {
      tool_call_id: `rich-output-failure-${Date.now()}`,
      title: toolName,
      status: "error",
      normalized: {
        kind: "generic",
        generic: {
          name: "other",
          input: { kind: "other", raw_input: { secret: "never display submitted arguments" } },
          output: {
            structuredContent: null,
            content: [{ type: "text", text: JSON.stringify({ message: diagnostic }) }],
          },
        },
      },
    },
  });
}

export async function seedRichOutputSuccessMessage(
  apiClient: ApiClient,
  sessionId: string,
): Promise<void> {
  const toolName = "mcp__kandev__show_rich_output_kandev";
  const payload = {
    version: 2,
    catalog_version: 1,
    title: "Release health",
    spec: {
      root: "report",
      elements: {
        report: {
          type: "Stack",
          props: { direction: "vertical" },
          children: ["checks", "chart", "evidence"],
        },
        checks: {
          type: "StatusList",
          props: {
            items: [
              {
                label: "Corrected verification",
                status: "passed",
                detail: "The corrected report remains available.",
              },
            ],
          },
          children: [],
        },
        chart: {
          type: "Chart",
          props: {
            chart_type: "bar",
            title: "Build results",
            summary: "Completed and failed checks in this report.",
            labels: ["Passed", "Failed"],
            series: [
              { label: "Checks", values: [38, 0] },
              { label: "Retries", values: [2, 0] },
            ],
          },
          children: [],
        },
        evidence: {
          type: "FilePreview",
          props: { path: RICH_OUTPUT_FILE, title: "Raw verification report" },
          children: [],
        },
      },
    },
  };
  await apiClient.seedSessionMessage(sessionId, {
    type: "tool_call",
    content: toolName,
    authorType: "agent",
    metadata: {
      tool_call_id: "rich-output-retry-success",
      title: toolName,
      status: "complete",
      normalized: {
        kind: "generic",
        generic: {
          name: "other",
          input: { kind: "other", raw_input: payload },
          output: { content: "Rich output accepted." },
        },
      },
    },
  });
}

export async function checkRichDiffPreview(page: Page, apiClient: ApiClient, seedData: SeedData) {
  const filename = "comparison.patch";
  const context = Array.from({ length: 727 }, (_, n) =>
    n === 25 ? " " + "x".repeat(500) : " line " + n,
  );
  fs.writeFileSync(
    path.join(seedData.repositoryPath, filename),
    ["--- a", "+++ b", "@@ -1,729 +1,728 @@", "-old", "-extra", "+new", ...context].join("\n"),
  );
  const session = await seedRichOutputTask({
    page,
    apiClient,
    seedData,
    title: "Diff preview",
    payload: {
      version: 2,
      catalog_version: 1,
      title: "Comparison",
      spec: {
        root: "file",
        elements: {
          file: {
            type: "FilePreview",
            props: { path: filename },
            children: [],
          },
        },
      },
    },
  });
  const card = session.activeChat().getByTestId("rich-output-file");
  await expect(session.activeChat().getByTestId("rich-output")).toHaveCount(1);
  await expect(card.getByTestId("rich-output-file-preview-toggle")).toHaveAttribute(
    "aria-expanded",
    "true",
  );
  const side = card.getByRole("button", { name: "Side by side" });
  await expect(side).toHaveAttribute("aria-pressed", "true");
  await expect(card.getByRole("row").filter({ hasText: "-old" })).toContainText("+new");
  await expect(card.getByRole("columnheader", { name: "Before" })).toBeVisible();
  await expect(
    card.getByRole("row").filter({ hasText: "-extra" }).getByRole("cell").nth(1),
  ).toBeEmpty();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await card.getByRole("button", { name: "Next", exact: true }).click();
  await card.getByRole("button", { name: "Unified", exact: true }).press("Enter");
  await expect(card.getByText("line 119", { exact: true })).toHaveCount(1);
  await side.click();
  await expect(card.getByText("line 119", { exact: true })).toHaveCount(2);
  const next = card.getByRole("button", { name: "Next", exact: true });
  for (let pageNumber = 2; pageNumber <= 7; pageNumber++) await next.click();
  await expect(card.getByText("line 726", { exact: true })).toHaveCount(2);
  await expect(next).toBeDisabled();
  const toggle = card.getByTestId("rich-output-file-preview-toggle");
  await toggle.click();
  await toggle.click();
  await expect(side).toHaveAttribute("aria-pressed", "true");
  await expect(card.getByText("-old", { exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
}
