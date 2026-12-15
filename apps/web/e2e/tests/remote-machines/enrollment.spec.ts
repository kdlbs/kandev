import { test, expect } from "../../fixtures/test-base";
import {
  createLinkThroughUI,
  linkRow,
  machineRow,
  RemoteHelperPool,
} from "../../helpers/remote-machine-helper";

test.describe("remote machine enrollment", () => {
  let pool: RemoteHelperPool;
  test.beforeEach(() => {
    pool = new RemoteHelperPool();
  });
  test.afterEach(async () => {
    await pool.stopAll();
  });

  test("enrolls machines concurrently through one link", async ({ testPage: page }) => {
    test.setTimeout(120_000);
    const link = await createLinkThroughUI(page, "Lab boxes");

    const first = pool.start(link.linkUrl, link.secret);
    const second = pool.start(link.linkUrl, link.secret);
    const [firstPrint, secondPrint] = await Promise.all([
      first.fingerprint(),
      second.fingerprint(),
    ]);
    expect(firstPrint).not.toBe(secondPrint);
    expect(first.output()).not.toContain(link.secret);

    const firstRow = machineRow(page, firstPrint);
    const secondRow = machineRow(page, secondPrint);
    await expect(firstRow).toHaveAttribute("data-state", "pending");
    await expect(secondRow).toHaveAttribute("data-state", "pending");
    await expect(linkRow(page, link)).toContainText("2 machines");

    await secondRow.getByTestId("remote-machine-approve").click();
    await expect(secondRow).toHaveAttribute("data-state", "online");
    await expect(firstRow).toHaveAttribute("data-state", "pending");
    await firstRow.getByTestId("remote-machine-approve").click();
    await expect(firstRow).toHaveAttribute("data-state", "online");
    await expect.poll(() => second.output()).toContain("Connected");

    const third = pool.start(link.linkUrl, link.secret);
    const thirdRow = machineRow(page, await third.fingerprint());
    await thirdRow.getByTestId("remote-machine-approve").click();
    await expect(thirdRow).toHaveAttribute("data-state", "online");

    // Exiting the helper ends that machine; revoking stops the helper.
    first.proc.kill("SIGINT");
    expect(await first.exitCode()).toBe(0);
    await expect(firstRow).toHaveAttribute("data-state", "ended");
    await secondRow.getByTestId("remote-machine-revoke").click();
    await expect(secondRow).toHaveAttribute("data-state", "revoked");
    expect(await second.exitCode()).toBe(2);

    // Closing the link expires a pending claim and refuses new ones, while the
    // approved machine stays online.
    const fourth = pool.start(link.linkUrl, link.secret);
    const fourthRow = machineRow(page, await fourth.fingerprint());
    await expect(fourthRow).toHaveAttribute("data-state", "pending");
    await linkRow(page, link).getByRole("button", { name: "Close link" }).click();
    await expect(fourthRow).toHaveAttribute("data-state", "expired");
    expect(await fourth.exitCode()).toBe(2);
    const late = pool.start(link.linkUrl, link.secret);
    expect(await late.exitCode()).toBe(1);
    expect(late.output()).toContain("rejected");
    await expect(thirdRow).toHaveAttribute("data-state", "online");

    await page.reload();
    await expect(thirdRow).toHaveAttribute("data-state", "online");
    await firstRow.getByTestId("remote-machine-dismiss").click();
    await expect(firstRow).toHaveCount(0);
  });

  test("a declined prompt sends nothing", async ({ testPage: page }) => {
    const link = await createLinkThroughUI(page, "Declined");
    const helper = pool.start(link.linkUrl, link.secret, "n");
    expect(await helper.exitCode()).toBe(0);
    await page.reload();
    await expect(linkRow(page, link)).toContainText("0 machines");
  });
});
