import { expect, type Locator, type Page } from "@playwright/test";
import type { PrAssetCapture } from "./pr-asset-capture";
import type { RecoveryTransport } from "./remote-continuity-restart-transport";
import {
  activeLunaSummary,
  type ContinuitySessionFixture,
} from "./remote-continuity-restart-fixture";
import type { SessionPage } from "../pages/session-page";

export type ContinuityUiContext = {
  page: Page;
  mobile: boolean;
  session: SessionPage;
  prCapture: PrAssetCapture;
};

export function activeSummary(ctx: ContinuityUiContext): Locator {
  return ctx.session.activeChat().getByTestId("remote-continuity-summary");
}

export function activeEditor(ctx: ContinuityUiContext): Locator {
  return ctx.session.activeChat().getByTestId("chat-input-editor");
}

export function activeSubmit(ctx: ContinuityUiContext): Locator {
  return ctx.session.activeChat().getByTestId("submit-message-button");
}

export async function activate(ctx: ContinuityUiContext, locator: Locator): Promise<void> {
  if (ctx.mobile) await locator.tap();
  else await locator.click();
}

export async function captureSurface(
  ctx: ContinuityUiContext,
  surface: string,
  caption: string,
  fullPage = false,
): Promise<void> {
  const viewport = ctx.mobile ? "phone" : "desktop";
  await ctx.prCapture.screenshot(`remote-continuity-restart-${viewport}-${surface}`, {
    caption,
    fullPage,
  });
}

async function renderedMessageIds(session: SessionPage): Promise<string[]> {
  return session
    .activeChat()
    .locator("[data-message-id]")
    .evaluateAll((elements) =>
      elements
        .map((element) => element.getAttribute("data-message-id") ?? "")
        .filter((value) => value.length > 0),
    );
}

export async function expectActiveInventory(
  ctx: ContinuityUiContext,
  sessionFixture: ContinuitySessionFixture,
): Promise<void> {
  await expect(ctx.session.activeChat()).toBeVisible({ timeout: 20_000 });
  const expectedIds = sessionFixture.inventory.rows.map((row) => row.id);
  await expect
    .poll(() => renderedMessageIds(ctx.session), { timeout: 20_000 })
    .toEqual(expectedIds);
  for (const row of sessionFixture.inventory.rows) {
    await expect(ctx.session.activeChat().locator(`[data-message-id="${row.id}"]`)).toContainText(
      row.content,
    );
  }
}

export async function switchToSession(
  ctx: ContinuityUiContext,
  target: ContinuitySessionFixture,
): Promise<void> {
  if (ctx.mobile) {
    await ctx.page.getByTestId("mobile-sessions-pill").tap();
    const row = ctx.page.getByTestId(`mobile-session-row-${target.id}`);
    await expect(row).toBeVisible();
    await row.tap();
  } else {
    const tab = ctx.page.getByTestId(`session-tab-${target.id}`);
    await expect(tab).toBeVisible();
    await tab.click();
  }
  await expect(ctx.session.activeChat()).toContainText(
    `${target.name} original conversation message`,
  );
  await expectActiveInventory(ctx, target);
}

function indicatorLabel(target: ContinuitySessionFixture, indicator: "progress" | "attention") {
  const status = indicator === "progress" ? "Session check in progress" : "Needs attention";
  return `${target.name}: ${status}`;
}

export async function expectDesktopIndicator(
  ctx: ContinuityUiContext,
  target: ContinuitySessionFixture,
  indicator: "progress" | "attention" | null,
): Promise<void> {
  const marker = ctx.page.getByTestId(`session-tab-recovery-${target.id}`);
  if (indicator === null) {
    await expect(marker).toHaveCount(0);
    return;
  }
  await expect(marker).toBeVisible();
  await expect(marker).toHaveAttribute("data-recovery", indicator);
  await expect(marker).toHaveAttribute("aria-label", indicatorLabel(target, indicator));
}

export async function expectMobilePillIndicator(
  ctx: ContinuityUiContext,
  target: ContinuitySessionFixture,
  indicator: "progress" | "attention" | null,
): Promise<void> {
  const pill = ctx.page.getByTestId("mobile-sessions-pill");
  const marker = ctx.page.getByTestId(`mobile-sessions-pill-recovery-${target.id}`);
  if (indicator === null) {
    await expect(marker).toHaveCount(0);
    const title = (await pill.getAttribute("title")) ?? "";
    if (title === target.name || title.startsWith(`${target.name} ·`)) {
      await expect(pill).not.toHaveAttribute(
        "aria-label",
        new RegExp("Session check in progress|Needs attention"),
      );
    }
    return;
  }
  const status = indicator === "progress" ? "Session check in progress" : "Needs attention";
  await expect(pill).toHaveAttribute("aria-label", new RegExp(status));
  await expect(marker).toHaveAttribute("data-recovery", indicator);
}

export async function openMobilePickerIndicators(
  ctx: ContinuityUiContext,
  activeId: string,
): Promise<void> {
  await ctx.page.getByTestId("mobile-sessions-pill").tap();
  await expect(ctx.page.getByTestId(`mobile-session-row-${activeId}`)).toBeVisible();
  await ctx.page.getByTestId(`mobile-session-row-${activeId}`).tap();
}

export async function expectMobileRowIndicator(
  ctx: ContinuityUiContext,
  target: ContinuitySessionFixture,
  indicator: "progress" | "attention" | null,
): Promise<void> {
  const marker = ctx.page.getByTestId(`mobile-session-recovery-${target.id}`);
  if (indicator === null) {
    await expect(marker).toHaveCount(0);
    return;
  }
  await expect(ctx.page.getByTestId(`mobile-session-state-${target.id}`)).toHaveCount(0);
  const label = ctx.page
    .getByTestId(`mobile-session-row-${target.id}`)
    .getByText(target.name, { exact: true });
  await expect(label).toBeVisible();
  expect(await label.evaluate((node) => node.scrollWidth <= node.clientWidth)).toBe(true);
  await expect(marker).toBeVisible();
  await expect(marker).toHaveAttribute("data-recovery", indicator);
  await expect(marker).toHaveAttribute("aria-label", indicatorLabel(target, indicator));
}

export async function attachDraftFile(
  ctx: ContinuityUiContext,
  name: string,
  content: string,
): Promise<void> {
  const upload = ctx.page.waitForResponse(
    (response) =>
      response.url().includes("/api/v1/attachments") && response.request().method() === "POST",
    { timeout: 20_000 },
  );
  await ctx.session
    .activeChat()
    .locator('input[type="file"]')
    .first()
    .setInputFiles({
      name,
      mimeType: "text/plain",
      buffer: Buffer.from(content),
    });
  const response = await upload;
  expect(response.ok()).toBeTruthy();
  await expect(ctx.session.activeChat().getByText(name, { exact: false })).toBeVisible();
}

export async function inspectRecoveryDetails(
  ctx: ContinuityUiContext,
  sessionName: string,
  expected: Record<string, string>,
  screenshotPath?: string,
): Promise<void> {
  const summary = activeSummary(ctx);
  const trigger = summary.getByTestId("remote-continuity-details");
  const panel = ctx.page.getByTestId("remote-continuity-details-panel");
  await activate(ctx, trigger);
  await expect(panel).toBeVisible();
  await expect(panel.getByTestId("remote-continuity-detail-session")).toHaveText(sessionName);
  for (const [key, value] of Object.entries(expected)) {
    await expect(panel.getByTestId(`remote-continuity-detail-${key}`)).toContainText(value);
  }
  if (ctx.mobile) {
    const viewport = ctx.page.viewportSize();
    const box = await panel.boundingBox();
    expect(box).not.toBeNull();
    expect(box!.x).toBeGreaterThanOrEqual(0);
    if (viewport) expect(box!.x + box!.width).toBeLessThanOrEqual(viewport.width + 1);
    const close = panel.getByRole("button", { name: "Close", exact: true });
    expect((await close.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    const body = panel.locator("[data-vaul-no-drag]");
    await expect(body).toHaveCSS("overflow-y", "auto");
  }
  if (screenshotPath) await ctx.page.screenshot({ path: screenshotPath });
  await captureSurface(
    ctx,
    screenshotPath ? "review-details" : "details",
    `${sessionName} recovery details stay readable and scoped.`,
  );
  if (ctx.mobile) {
    await panel.getByRole("button", { name: "Close", exact: true }).tap();
  } else {
    await ctx.page.keyboard.press("Escape");
  }
  await expect(panel).toBeHidden();
  await expect(trigger).toBeFocused();
}

export async function verifyCloudFacts(
  ctx: ContinuityUiContext,
  sessionName: string,
): Promise<void> {
  const trigger = ctx.page.getByTestId("executor-settings-button");
  await expect(trigger).toBeVisible();
  if (ctx.mobile) await trigger.tap();
  else await trigger.click();
  const surface = ctx.page.getByTestId(
    ctx.mobile ? "executor-settings-drawer" : "executor-settings-popover",
  );
  await expect(surface).toBeVisible();
  const facts = ctx.page.getByTestId("remote-continuity-facts");
  await expect(facts).toBeVisible();
  await expect(ctx.page.getByTestId("remote-continuity-selected-session")).toContainText(
    sessionName,
  );
  await expect(surface.getByText("Sprites sandbox", { exact: true })).toBeVisible();
  await captureSurface(
    ctx,
    "cloud",
    "Workspace readiness stays separate from selected session facts.",
  );
  if (ctx.mobile) {
    await surface.getByRole("button", { name: "Close", exact: true }).tap();
  } else {
    await trigger.click();
  }
  await expect(surface).toBeHidden();
}

export async function verifyStalledMarker(
  ctx: ContinuityUiContext,
  session: ContinuitySessionFixture,
  transport: RecoveryTransport,
) {
  const marker = ctx.mobile ? expectMobilePillIndicator : expectDesktopIndicator;
  transport.bump(
    session.id,
    activeLunaSummary({
      last_progress_at: new Date(Date.now() - 57_000).toISOString(),
    }),
  );
  await expect(ctx.page.getByTestId("executor-recovery-progress")).toHaveText(
    "Still checking saved messages",
  );
  await marker(ctx, session, "progress");
  await expect(activeSummary(ctx)).toHaveAttribute("data-progress", "blocked", { timeout: 10_000 });
  await marker(ctx, session, "attention");
}
