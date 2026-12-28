import { test, expect } from "../../fixtures/test-base";
import {
  createLinkThroughUI,
  linkRow,
  machineRow,
  RemoteHelperPool,
  revokeMachine,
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
    await revokeMachine(page, secondRow);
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

  test("a chosen ending and its secret stay usable until the link closes", async ({
    testPage: page,
  }) => {
    test.setTimeout(120_000);
    const link = await createLinkThroughUI(page, "Lab boxes", "lab-boxes");
    const row = linkRow(page, link);

    // The secret is gone from the page until someone asks for it again.
    await page.reload();
    await expect(row).toContainText("/m/lab-boxes");
    await expect(page.getByText(link.secret)).toHaveCount(0);
    await row.getByRole("button", { name: "Show secret" }).click();
    const shown = row.getByTestId("remote-machine-link-secret");
    await expect(shown).toHaveText(link.secret);

    // People type the words with spaces and capitals.
    const typed = ((await shown.textContent()) ?? "").replaceAll("-", " ").toUpperCase();
    const helper = pool.start(link.linkUrl, typed);
    const machine = machineRow(page, await helper.fingerprint());
    await machine.getByTestId("remote-machine-approve").click();
    await expect(machine).toHaveAttribute("data-state", "online");
    await expect(shown).toHaveText(link.secret);
    await row.getByRole("button", { name: "Hide secret" }).click();
    await expect(shown).toHaveCount(0);

    // A second active link cannot take the ending, and the form keeps its values.
    await page.getByTestId("remote-machines-new-link").click();
    const dialog = page.getByTestId("remote-machine-link-dialog");
    await dialog.getByLabel("Label").fill("Second batch");
    await dialog.getByLabel("Link ending (optional)").fill("Lab-Boxes");
    await expect(dialog.getByText(/\/m\/lab-boxes$/)).toBeVisible();
    await dialog.getByRole("button", { name: "Create link" }).click();
    await expect(dialog.getByText(/^This ending is in use by an active link/)).toBeVisible();
    await expect(dialog.getByLabel("Label")).toHaveValue("Second batch");
    await expect(dialog.getByLabel("Link ending (optional)")).toHaveValue("Lab-Boxes");
    await dialog.getByRole("button", { name: "Cancel" }).click();

    await row.getByRole("button", { name: "Close link" }).click();
    await expect(row.getByTestId("remote-machine-link-state")).toHaveText("closed");
    await expect(row.getByRole("button", { name: "Show secret" })).toHaveCount(0);

    const renewed = await createLinkThroughUI(page, "Lab boxes again", "lab-boxes");
    expect(renewed.linkUrl).toBe(link.linkUrl);
    const stale = pool.start(link.linkUrl, link.secret);
    expect(await stale.exitCode()).toBe(1);
    expect(stale.output()).toContain("rejected");
    await expect(machine).toHaveAttribute("data-state", "online");
    await expect(linkRow(page, renewed)).toContainText("0 machines");
  });
});
