import { switchMobileTaskView } from "./mobile-task-views";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import { expect, type SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { watchWs } from "./causal-waits";
import { waitForAgentMessage, waitForSessionDone, waitForWorkspacePath } from "./session";
import { SessionPage } from "../pages/session-page";

const PREVIEW_IMAGE = "workspace-preview.png";
const PUBLISHED_ALIAS = `sandbox:/mnt/data/ux3656/${PREVIEW_IMAGE}`;
const PUBLISHED_IMAGE_ALT = "Published preview";
const PUBLISHED_LINK_NAME = "Open published preview";
const WORKSPACE_PREVIEW_FIXTURE = path.resolve(__dirname, "../fixtures/rich-output-image.png");

function publicationPayload() {
  return {
    version: 2,
    catalog_version: 1,
    title: "Published preview",
    spec: {
      root: "file",
      elements: {
        file: {
          type: "FilePreview",
          props: { path: PREVIEW_IMAGE, sandboxUri: PUBLISHED_ALIAS },
          children: [],
        },
      },
    },
  };
}

function observeWorkspaceFileGets(page: Page): string[] {
  const paths: string[] = [];
  page.on("websocket", (socket) => {
    if (!socket.url().endsWith("/ws")) return;
    socket.on("framesent", ({ payload }) => {
      const text = typeof payload === "string" ? payload : payload.toString();
      try {
        const frame = JSON.parse(text) as { action?: string; payload?: { path?: unknown } };
        if (frame.action === "workspace.file.get" && typeof frame.payload?.path === "string") {
          paths.push(frame.payload.path);
        }
      } catch {
        // Gateway-adjacent sockets can carry non-JSON frames.
      }
    });
  });
  return paths;
}

async function expectViewerImage(page: Page) {
  const image = page.getByRole("img", { name: PREVIEW_IMAGE, exact: true });
  await expect(image).toBeVisible();
  await expect(image).toHaveAttribute("src", /^data:image\/png;base64,/);
  await expect
    .poll(() =>
      image.evaluate((node: HTMLImageElement) => `${node.naturalWidth}x${node.naturalHeight}`),
    )
    .toBe("640x320");
}

export async function verifyLocalMarkdownLinks(page: Page, api: ApiClient, seed: SeedData) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-local-links-"));
  const report = path.join(dir, "report.md");
  const image = path.join(dir, "chart one.png");
  let workspacePreviewPath: string | null = null;
  let restoredWorkspacePreviewPath: string | null = null;
  const popups: Page[] = [];
  const recordPopup = (popup: Page) => popups.push(popup);
  page.on("popup", recordPopup);
  fs.writeFileSync(report, "# External report marker\n\nOriginal local file.\n");
  fs.writeFileSync(
    image,
    Buffer.from(
      "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=",
      "base64",
    ),
  );
  fs.writeFileSync(path.join(dir, "broken.png"), fs.readFileSync(image).subarray(0, 16));
  try {
    const content = [
      `[Sandbox export](sandbox:/mnt/data/${PREVIEW_IMAGE})`,
      `[View generated image](./${PREVIEW_IMAGE})`,
      `![${PUBLISHED_IMAGE_ALT}](${PUBLISHED_ALIAS})`,
      `[${PUBLISHED_LINK_NAME}](${PUBLISHED_ALIAS})`,
      `[Open local report](${report})`,
      `[![Local chart](${encodeURI(image)} "Chart source")](${report})`,
      `![Missing chart](${dir}/missing.png)`,
      `![Broken chart](${dir}/broken.png)`,
    ].join("\n\n");
    const script = [
      `e2e:mcp:kandev-rich-output:show_rich_output_kandev(${JSON.stringify(publicationPayload())})`,
      `e2e:message(${JSON.stringify(content)})`,
    ].join("\n");
    const task = await api.createTaskWithAgent(
      seed.workspaceId,
      "Local Markdown links",
      seed.agentProfileId,
      {
        description: script,
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("Missing session");
    const workspacePath = await waitForWorkspacePath(api, task.id, task.session_id);
    workspacePreviewPath = path.join(workspacePath, PREVIEW_IMAGE);
    fs.copyFileSync(WORKSPACE_PREVIEW_FIXTURE, workspacePreviewPath);
    await waitForAgentMessage(api, task.session_id, "Open local report");
    const fileGets = observeWorkspaceFileGets(page);
    const gateway = watchWs(page);
    await page.goto(`/t/${task.id}`);
    const session = new SessionPage(page);
    await session.waitForLoad();
    const isMobile = (page.viewportSize()?.width ?? 1280) < 768;
    const taskPath = `/t/${task.id}`;
    const response = page
      .getByTestId("agent-message-highlight")
      .filter({ hasText: "Open local report" })
      .last();
    await expect(response).toBeVisible({ timeout: 15_000 });
    const previewReads = () =>
      fileGets.filter(
        (requestPath) => requestPath === PREVIEW_IMAGE || requestPath.endsWith(`/${PREVIEW_IMAGE}`),
      );
    const expectTaskUrl = () => {
      const current = new URL(page.url());
      expect(current.pathname).toBe(taskPath);
      expect(current.search).toBe("");
      expect(current.hash).toBe("");
    };

    const expectPublishedImage = async (scope: Locator = response) => {
      const button = scope.getByRole("button", {
        name: `Open ${PUBLISHED_IMAGE_ALT}`,
        exact: true,
      });
      await expect(button).toBeVisible({ timeout: 15_000 });
      const thumbnail = button.locator("img");
      await expect(thumbnail).toHaveAttribute("src", /^data:image\/png;base64,/);
      await expect
        .poll(() =>
          thumbnail.evaluate(
            (node: HTMLImageElement) => `${node.naturalWidth}x${node.naturalHeight}`,
          ),
        )
        .toBe("640x320");
    };

    const verifyPublishedLink = async (useKeyboard = false) => {
      await expectPublishedImage();
      const link = response.getByRole("link", { name: PUBLISHED_LINK_NAME, exact: true });
      await expect(link).toBeVisible();
      await expect(link).not.toHaveAttribute("href", /sandbox:/);
      const readsBefore = previewReads().length;
      const tabsBefore = await page
        .locator(".dv-default-tab")
        .filter({ hasText: PREVIEW_IMAGE })
        .count();
      const read = gateway.waitForResponse("workspace.file.get", {
        requestWhere: (payload) => String(payload.path ?? "").endsWith(PREVIEW_IMAGE),
      });
      if (isMobile || !useKeyboard) {
        if (isMobile) await link.tap();
        else await link.click();
      } else {
        await link.focus();
        await expect(link).toBeFocused();
        await page.keyboard.press("Enter");
      }
      await read;
      await expect.poll(() => previewReads().length).toBeGreaterThan(readsBefore);
      expect(popups).toHaveLength(0);
      expectTaskUrl();
      if (isMobile) {
        const viewer = page.getByTestId("mobile-file-viewer-panel");
        await expect(viewer).toBeVisible();
        await expect(viewer.getByText(PREVIEW_IMAGE, { exact: true }).first()).toBeVisible();
        await viewer.getByRole("button", { name: "Close" }).tap();
        await expect(viewer).toHaveCount(0);
      } else {
        const tab = page.locator(".dv-default-tab:visible").filter({ hasText: PREVIEW_IMAGE });
        await expect(tab).toHaveCount(1);
        expect(
          await page.locator(".dv-default-tab").filter({ hasText: PREVIEW_IMAGE }).count(),
        ).toBe(tabsBefore + 1);
        await expectViewerImage(page);
        await tab.locator(".dv-default-tab-action").click();
        await expect(
          page.locator(".dv-default-tab").filter({ hasText: PREVIEW_IMAGE }),
        ).toHaveCount(tabsBefore);
      }
      await expect(session.activeChat()).toBeVisible();
      expect(popups).toHaveLength(0);
      expectTaskUrl();
    };

    const verifyPublishedImageDialog = async () => {
      await expectPublishedImage();
      const trigger = response.getByRole("button", {
        name: `Open ${PUBLISHED_IMAGE_ALT}`,
        exact: true,
      });
      await trigger.click();
      const dialog = page.getByRole("dialog").last();
      await expect(dialog).toBeVisible();
      const fullImage = dialog.getByRole("img");
      await expect
        .poll(() => fullImage.evaluate((node: HTMLImageElement) => node.naturalWidth))
        .toBeGreaterThan(0);
      if (isMobile) await expect(page.getByTestId("mobile-file-viewer-panel")).toHaveCount(0);
      await page.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      expectTaskUrl();
    };

    const verifyGeneratedImageLink = async (expectedReadsBefore: number, useKeyboard = false) => {
      const rejectedLabel = response.getByText("Sandbox export", { exact: true });
      await expect(rejectedLabel).toBeVisible();
      await expect(response.getByRole("link", { name: "Sandbox export", exact: true })).toHaveCount(
        0,
      );
      await expect(response.locator("a").filter({ hasText: "Sandbox export" })).toHaveCount(0);
      await expect(
        response.locator('a[href=""], a[href^="sandbox:"], a[href^="javascript:"]'),
      ).toHaveCount(0);
      expect(
        await rejectedLabel.evaluate((node) => ({
          anchor: node.closest("a") !== null,
          parentAnchor: node.parentElement?.closest("a") !== null,
          tabIndex: (node as HTMLElement).tabIndex,
        })),
      ).toEqual({ anchor: false, parentAnchor: false, tabIndex: -1 });

      await rejectedLabel.click();
      await page.evaluate(
        () => new Promise<void>((resolve) => requestAnimationFrame(() => resolve())),
      );
      expect(previewReads()).toHaveLength(expectedReadsBefore);
      expect(popups).toHaveLength(0);
      expectTaskUrl();

      const validLink = response.getByRole("link", { name: "View generated image", exact: true });
      await expect(validLink).toBeVisible();
      await expect(validLink).toHaveAttribute("href", `./${PREVIEW_IMAGE}`);
      const read = gateway.waitForResponse("workspace.file.get", {
        requestWhere: (payload) => String(payload.path ?? "").endsWith(PREVIEW_IMAGE),
      });
      if (isMobile) {
        await validLink.tap();
      } else if (useKeyboard) {
        await validLink.focus();
        await expect(validLink).toBeFocused();
        await page.keyboard.press("Enter");
      } else {
        await validLink.click();
      }
      await read;
      await expect.poll(() => previewReads().length).toBe(expectedReadsBefore + 1);
      expect(popups).toHaveLength(0);
      expectTaskUrl();

      await expectViewerImage(page);
      if (isMobile) {
        const viewer = page.getByTestId("mobile-file-viewer-panel");
        await expect(viewer).toBeVisible();
        await expect(viewer.getByText(PREVIEW_IMAGE, { exact: true }).first()).toBeVisible();
        await viewer.getByRole("button", { name: "Close" }).tap();
        await expect(viewer).toHaveCount(0);
      } else {
        const tab = page.locator(".dv-default-tab:visible").filter({ hasText: PREVIEW_IMAGE });
        await expect(tab).toBeVisible();
        await expect(page.getByText(PREVIEW_IMAGE, { exact: true }).first()).toBeVisible();
        await tab.locator(".dv-default-tab-action").click();
        await expect(
          page.locator(".dv-default-tab").filter({ hasText: PREVIEW_IMAGE }),
        ).toHaveCount(0);
      }
      await expect(session.activeChat()).toBeVisible();
      expect(popups).toHaveLength(0);
      expectTaskUrl();
    };

    await verifyPublishedImageDialog();
    await verifyGeneratedImageLink(previewReads().length);
    await verifyPublishedLink(false);

    const imageButton = response.getByRole("button", { name: "Open Local chart", exact: true });
    const thumbnail = imageButton.locator("img");
    await expect(thumbnail).toBeVisible();
    await expect(thumbnail).toHaveAttribute("title", "Chart source");
    await expect
      .poll(() => thumbnail.evaluate((node) => (node as HTMLImageElement).naturalWidth))
      .toBeGreaterThan(0);
    await imageButton.click();
    const imageDialog = page.getByRole("dialog").last();
    await expect(imageDialog).toBeVisible();
    const fullImage = imageDialog.getByRole("img");
    await expect(fullImage).toBeVisible();
    await expect
      .poll(() => fullImage.evaluate((node) => (node as HTMLImageElement).naturalWidth))
      .toBeGreaterThan(0);
    expect(new URL(page.url()).pathname).toBe(taskPath);
    await expect(page.getByTestId("markdown-preview-toggle")).toHaveCount(0);
    await page.evaluate(async () => {
      const finiteAnimations = document.getAnimations().filter((animation) => {
        const iterations = animation.effect?.getComputedTiming().iterations;
        return typeof iterations === "number" && Number.isFinite(iterations);
      });
      await Promise.all(
        finiteAnimations.map((animation) => animation.finished.catch(() => undefined)),
      );
    });
    const viewport = page.viewportSize();
    const dialogBounds = await imageDialog.boundingBox();
    expect(viewport).not.toBeNull();
    expect(dialogBounds).not.toBeNull();
    expect(dialogBounds!.x).toBeGreaterThanOrEqual(0);
    expect(dialogBounds!.y).toBeGreaterThanOrEqual(0);
    expect(dialogBounds!.x + dialogBounds!.width).toBeLessThanOrEqual(viewport!.width);
    expect(dialogBounds!.y + dialogBounds!.height).toBeLessThanOrEqual(viewport!.height);
    if (isMobile) {
      await expect(page.getByTestId("mobile-file-viewer-panel")).toHaveCount(0);
    }
    await page.keyboard.press("Escape");
    await expect(imageDialog).toBeHidden();
    await expect(response.getByRole("status").filter({ hasText: "Missing chart" })).toContainText(
      "Unavailable",
    );
    await expect(response.getByRole("status").filter({ hasText: "Broken chart" })).toContainText(
      "Unavailable",
    );
    const reportRead = gateway.waitForResponse("workspace.file.get", {
      requestWhere: (payload) => String(payload.path ?? "").endsWith("report.md"),
    });
    await response.getByRole("link", { name: "Open local report", exact: true }).click();
    await reportRead;
    expect(new URL(page.url()).pathname).toBe(taskPath);
    await expect(page.getByTestId("markdown-preview-toggle").first()).toBeVisible();
    await expect(page.getByRole("heading", { name: "External report marker" })).toBeVisible();
    if (isMobile) {
      await expect(page.getByTestId("mobile-file-viewer-panel")).toBeVisible();
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      ).toBe(true);
    }
    expect(popups).toHaveLength(0);
    expectTaskUrl();

    await page.reload();
    if (isMobile) {
      await switchMobileTaskView(page, "Chat");
    } else {
      await session.showSessionContext();
    }
    await expect(session.activeChat()).toBeVisible({ timeout: 15_000 });
    await expect(response).toBeVisible({ timeout: 15_000 });
    await expectPublishedImage();
    await verifyGeneratedImageLink(previewReads().length, !isMobile);
    await verifyPublishedLink(!isMobile);

    const restored = await api.createTaskWithAgent(
      seed.workspaceId,
      "Restored published Markdown links",
      seed.agentProfileId,
      {
        description: 'e2e:message("Restored preview fixture ready.")',
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
      },
    );
    if (!restored.session_id) throw new Error("Missing session");
    const restoredWorkspace = await waitForWorkspacePath(api, restored.id, restored.session_id);
    restoredWorkspacePreviewPath = path.join(restoredWorkspace, PREVIEW_IMAGE);
    fs.copyFileSync(WORKSPACE_PREVIEW_FIXTURE, restoredWorkspacePreviewPath);
    await waitForSessionDone(api, restored.id, restored.session_id, "restored preview fixture");
    const seededPrompt = await api.seedSessionMessage(restored.session_id, {
      type: "message",
      authorType: "user",
      content: "Restored published preview turn",
      newTurn: true,
      turnStartedAt: new Date().toISOString(),
    });
    const toolName = "mcp__kandev__show_rich_output_kandev";
    await api.seedSessionMessage(restored.session_id, {
      type: "tool_call",
      content: toolName,
      authorType: "agent",
      metadata: {
        tool_call_id: "restored-published-preview",
        title: toolName,
        status: "complete",
        normalized: {
          kind: "generic",
          generic: {
            name: "kandev-rich-output/show_rich_output_kandev",
            input: publicationPayload(),
            output: { content: [{ type: "text", text: "Rich output accepted." }] },
          },
        },
      },
    });
    await api.seedToolCallMessages(restored.session_id, 101);
    await api.seedSessionMessage(restored.session_id, {
      type: "message",
      content: [
        `![${PUBLISHED_IMAGE_ALT}](${PUBLISHED_ALIAS})`,
        `[${PUBLISHED_LINK_NAME}](${PUBLISHED_ALIAS})`,
      ].join("\n\n"),
      authorType: "agent",
    });
    if (seededPrompt.turnId) await api.completeSessionTurn(seededPrompt.turnId);
    await page.goto(`/t/${restored.id}`);
    const restoredSession = new SessionPage(page);
    await restoredSession.waitForLoad();
    const restoredResponse = page
      .getByTestId("agent-message-highlight")
      .filter({ hasText: PUBLISHED_LINK_NAME })
      .last();
    await expect(restoredResponse).toBeVisible({ timeout: 20_000 });
    await expectPublishedImage(restoredResponse);
    const restoredLink = restoredResponse.getByRole("link", {
      name: PUBLISHED_LINK_NAME,
      exact: true,
    });
    await expect(restoredLink).toBeVisible();
    await expect(restoredLink).not.toHaveAttribute("href", /sandbox:/);
    if (isMobile) await restoredLink.tap();
    else {
      await restoredLink.focus();
      await expect(restoredLink).toBeFocused();
      await page.keyboard.press("Enter");
    }
    await expectViewerImage(page);
    if (isMobile) {
      const viewer = page.getByTestId("mobile-file-viewer-panel");
      await expect(viewer).toBeVisible();
      await viewer.getByRole("button", { name: "Close" }).tap();
      await expect(viewer).toHaveCount(0);
    } else {
      const tab = page.locator(".dv-default-tab:visible").filter({ hasText: PREVIEW_IMAGE });
      await expect(tab).toBeVisible();
      await tab.locator(".dv-default-tab-action").click();
      await expect(page.locator(".dv-default-tab").filter({ hasText: PREVIEW_IMAGE })).toHaveCount(
        0,
      );
    }
    await expect(restoredSession.activeChat()).toBeVisible();
    expect(popups).toHaveLength(0);
  } finally {
    page.off("popup", recordPopup);
    for (const popup of popups) await popup.close().catch(() => undefined);
    fs.rmSync(dir, { recursive: true, force: true });
    if (workspacePreviewPath) fs.rmSync(workspacePreviewPath, { force: true });
    if (restoredWorkspacePreviewPath) fs.rmSync(restoredWorkspacePreviewPath, { force: true });
  }
}
