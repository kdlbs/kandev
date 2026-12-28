import type { Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import {
  createLinkThroughUI,
  linkRow,
  machineRow,
  RemoteHelperPool,
  revokeMachine,
} from "../../helpers/remote-machine-helper";

async function expectNoSidewaysScroll(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

test.describe("remote machine enrollment on a phone", () => {
  let pool: RemoteHelperPool;
  test.beforeEach(() => {
    pool = new RemoteHelperPool();
  });
  test.afterEach(async () => {
    await pool.stopAll();
  });

  test("approves and revokes with full-width touch actions", async ({ testPage: page }) => {
    test.setTimeout(90_000);
    const link = await createLinkThroughUI(page, "Phone batch");
    const helper = pool.start(link.linkUrl, link.secret);
    const row = machineRow(page, await helper.fingerprint());
    await expect(row).toHaveAttribute("data-state", "pending");

    const approve = row.getByTestId("remote-machine-approve");
    const [rowBox, approveBox] = await Promise.all([row.boundingBox(), approve.boundingBox()]);
    expect(approveBox!.height).toBeGreaterThanOrEqual(44);
    expect(approveBox!.width).toBeGreaterThan(rowBox!.width * 0.8);
    await expectNoSidewaysScroll(page);

    await approve.tap();
    await expect(row).toHaveAttribute("data-state", "online");
    await revokeMachine(page, row, true);
    await expect(row).toHaveAttribute("data-state", "revoked");
    expect(await helper.exitCode()).toBe(2);
  });

  test("shows a link's secret again with touch-sized actions", async ({ testPage: page }) => {
    const link = await createLinkThroughUI(page, "Phone secret", "phone-boxes-with-a-long-name");
    const row = linkRow(page, link);
    const show = row.getByRole("button", { name: "Show secret" });
    const [rowBox, showBox] = await Promise.all([row.boundingBox(), show.boundingBox()]);
    expect(showBox!.height).toBeGreaterThanOrEqual(44);
    expect(showBox!.width).toBeGreaterThan(rowBox!.width * 0.8);

    await show.tap();
    await expect(row.getByTestId("remote-machine-link-secret")).toHaveText(link.secret);
    const copy = row.getByRole("button", { name: "Copy secret" });
    expect((await copy.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await expectNoSidewaysScroll(page);
    await copy.tap();
    await row.getByRole("button", { name: "Hide secret" }).tap();
    await expect(row.getByTestId("remote-machine-link-secret")).toHaveCount(0);
  });
});
