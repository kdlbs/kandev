import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { SessionPage } from "../../pages/session-page";

const WIDE_MERMAID_MESSAGE = [
  "Wide diagram:",
  "",
  "```mermaid",
  "sequenceDiagram",
  "  participant Runner as Runner (in-job)",
  "  participant Collector as OTel Collector (internal)",
  "  participant Poller as Poller (cron, outbound)",
  "  participant GitHub as GitHub Actions API",
  "  participant Tempo as Tempo Trace Store",
  "  Runner->>Collector: OTLP push lock/determinator spans (live, trace=hash(run_id))",
  "  Poller->>GitHub: GET /actions/runs + /jobs (outbound polling)",
  "  GitHub-->>Poller: run/job/step timestamps",
  "  Poller->>Collector: OTLP emit workflow+job+step spans (same trace=hash(run_id))",
  "  Collector->>Tempo: forward both sources",
  "```",
].join("\n");

export const GLUED_MERMAID_MESSAGE = [
  "```mermaid",
  "flowchart LR",
  "  A --> B",
  "```Following prose after the diagram.",
].join("\n");

export const CHAINED_LABEL_MERMAID_MESSAGE = [
  "```mermaid",
  "flowchart LR",
  '  A -->|"calls"| B -->|"runs"| C',
  "```",
].join("\n");

export const TALL_MERMAID_MESSAGE = [
  "```mermaid",
  "flowchart TD",
  ...Array.from({ length: 16 }, (_, index) => `  S${index}[Step ${index}] --> S${index + 1}`),
  "```",
].join("\n");

/** Wide enough that its fit scale reaches the minimum, so it still overflows horizontally. */
export const MINIMUM_SCALE_MERMAID_MESSAGE = [
  "```mermaid",
  "flowchart LR",
  ...Array.from({ length: 120 }, (_, index) => `  V${index}[Stage ${index}] --> V${index + 1}`),
  "```",
].join("\n");

export const WIDE_PLAN_MERMAID = [
  "```mermaid",
  "flowchart LR",
  ...Array.from({ length: 24 }, (_, index) => `  W${index}[Stage ${index}] --> W${index + 1}`),
  "```",
].join("\n");

/** The frame shows the whole drawing, without a vertical scroll range. */
export async function expectFullDiagramHeight(region: Locator): Promise<void> {
  await expect(region.locator("svg").first()).toBeVisible({ timeout: 30_000 });
  await expect
    .poll(() => region.evaluate((el) => el.scrollHeight - el.clientHeight))
    .toBeLessThanOrEqual(1);
}

export async function seedTaskWithWideMermaidMessage(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
  messageContent = WIDE_MERMAID_MESSAGE,
): Promise<{ session: SessionPage; sessionId: string; taskId: string }> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("createTaskWithAgent did not return a session_id");

  await apiClient.seedSessionMessage(task.session_id, {
    type: "message",
    content: messageContent,
  });

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  return { session, sessionId: task.session_id, taskId: task.id };
}

export async function expectMermaidDiagramFitsViewport(session: SessionPage): Promise<void> {
  const block = session.activeChat().locator(".mermaid-block").last();
  await expect(block).toBeVisible({ timeout: 30_000 });
  await expect(block.locator(".mermaid-scroll-region svg")).toBeVisible({ timeout: 30_000 });

  await expect
    .poll(
      async () =>
        block.evaluate((element) => {
          const scrollRegion = element.querySelector<HTMLElement>(".mermaid-scroll-region");
          if (!scrollRegion) return false;
          return scrollRegion.scrollWidth <= scrollRegion.clientWidth + 1;
        }),
      { timeout: 10_000 },
    )
    .toBe(true);
}

export async function expectMermaidRecovery(session: SessionPage): Promise<void> {
  const chat = session.activeChat();
  const diagram = chat.locator(".mermaid-block").last();
  await expect(diagram).toBeVisible();
  await expect(diagram.locator(".mermaid-scroll-region svg")).toBeVisible();

  const prose = chat.getByText("Following prose after the diagram.", { exact: true });
  await expect(prose).toBeVisible();
  expect(await prose.evaluate((element) => element.closest("pre, .mermaid-block"))).toBeNull();
  const proseHandle = await prose.elementHandle();
  expect(proseHandle).not.toBeNull();
  expect(
    await diagram.evaluate(
      (element, following) =>
        Boolean(
          following &&
          element.compareDocumentPosition(following) & Node.DOCUMENT_POSITION_FOLLOWING,
        ),
      proseHandle,
    ),
  ).toBe(true);
}

export async function expectMermaidMessageUnchanged(
  apiClient: ApiClient,
  sessionId: string,
  expectedContent: string,
): Promise<void> {
  const { messages } = await apiClient.listSessionMessages(sessionId);
  expect(messages.some((message) => message.content === expectedContent)).toBe(true);
}

export async function expectChainedMermaidDiagram(diagram: Locator): Promise<void> {
  await expect(diagram).toHaveCount(1, { timeout: 30_000 });
  const svg = diagram.locator('svg[id^="mermaid-"]');
  await expect(svg).toHaveCount(1, { timeout: 30_000 });
  await expect(svg).toBeVisible({ timeout: 30_000 });

  const nodeLabels = svg.locator("g.node span.nodeLabel");
  await expect(nodeLabels).toHaveCount(3);
  expect((await nodeLabels.allTextContents()).map((text) => text.trim()).sort()).toEqual([
    "A",
    "B",
    "C",
  ]);

  const edgeLabels = svg.locator("g.edgeLabel span.edgeLabel");
  await expect(edgeLabels).toHaveCount(2);
  expect((await edgeLabels.allTextContents()).map((text) => text.trim()).sort()).toEqual([
    "calls",
    "runs",
  ]);
  await expect(svg.locator('path[data-et="edge"]')).toHaveCount(2);
}
