import { test, expect } from "../../fixtures/test-base";
import {
  createLinkThroughUI,
  machineRow,
  RemoteHelperPool,
  revokeMachine,
} from "../../helpers/remote-machine-helper";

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
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(0);

    await approve.tap();
    await expect(row).toHaveAttribute("data-state", "online");
    await revokeMachine(page, row, true);
    await expect(row).toHaveAttribute("data-state", "revoked");
    expect(await helper.exitCode()).toBe(2);
  });
});
