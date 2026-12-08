import { expect, test, type Locator, type Page } from "@playwright/test";
import { seedSSHLayout } from "./ssh-management-layout";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";

// @covers AC-EXECUTORS-SSH-CONNECTIONS-004.16, 004.17, 004.19
export async function exerciseSSHTrustReview(page: Page, baseUrl: string, touch: boolean) {
  const { route } = await seedSSHLayout(baseUrl);
  const oldPin = "SHA256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
  const newPin = "SHA256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb";
  route.destination.fingerprint = oldPin;
  await page.route("**/api/v1/ssh/managed/connections", (r) => r.fulfill({ json: [route] }));
  await page.route(`**/connections/${route.destination.id}/preflight`, (r) =>
    r.fulfill({ json: { stamp: route.stamp, checks: [], ready: false } }),
  );
  let release!: () => void;
  const pending = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(`**/connections/${route.destination.id}/observe`, async (r) => {
    await pending;
    await r.fulfill({
      json: {
        stamp: route.stamp,
        receipt: "ui-review-receipt",
        fingerprint: newPin,
        public_key: "public",
      },
    });
  });
  let trusts = 0;
  await page.route(`**/connections/${route.destination.id}/trust`, async (r) => {
    trusts++;
    expect(r.request().postDataJSON()).toMatchObject({
      expected_stamp: route.stamp,
      receipt: "ui-review-receipt",
      fingerprint: newPin,
    });
    route.destination.fingerprint = newPin;
    route.destination.public_key = "public";
    route.stamp = `${route.stamp}-trusted`;
    await r.fulfill({ json: route });
  });
  await page.goto(`/settings/executors/ssh-connections?id=${route.destination.id}&section=access`);
  const inspect = page.getByRole("button", { name: "Inspect host key", exact: true });
  const savedFingerprint = page.getByText(oldPin, { exact: true });
  await expect(savedFingerprint).toBeVisible();
  const activate = (locator: Locator) => (touch ? locator.tap() : locator.click());
  const accessHeading = page.getByRole("heading", { name: "SSH access", exact: true });
  const setupHeading = page.getByText("Local configuration checks", { exact: true });
  const check = page.getByRole("button", { name: "Check setup", exact: true });
  await activate(page.getByText("Local configuration checks", { exact: true }));
  await activate(check);
  const result = page.getByText("No setup issues found", { exact: true });
  await expect(result).toBeVisible();
  await activate(inspect);
  try {
    await expect(
      page.getByRole("status").filter({ hasText: "Reading the server fingerprint" }),
    ).toBeVisible();
    await expect(result).toBeVisible();
  } finally {
    release();
  }
  const heading = page.getByRole("heading", { name: "Verify this server", exact: true });
  await expect(heading).toBeFocused();
  await expect(accessHeading).toBeVisible();
  await expect(setupHeading).toBeVisible();
  await expect(check).toBeVisible();
  await expect(result).toBeVisible();
  await activate(page.getByRole("button", { name: "Back", exact: true }));
  await expect(inspect).toBeFocused();
  await expect(result).toBeVisible();
  await activate(inspect);
  await expect(heading).toBeFocused();
  await expect(result).toBeVisible();
  await expect(page.getByText("The server identity has changed", { exact: true })).toBeVisible();
  for (const pin of [oldPin, newPin]) {
    const evidence = page.getByText(pin, { exact: true });
    await expect(evidence).toBeVisible();
    if (touch) {
      await expect(evidence).toHaveCSS("word-break", "break-all");
      const { scrollWidth, clientWidth } = await evidence.evaluate((node) => ({
        scrollWidth: node.scrollWidth,
        clientWidth: node.clientWidth,
      }));
      expect(scrollWidth).toBeLessThanOrEqual(clientWidth);
    }
  }
  const confirm = page.getByRole("button", { name: "Trust this host key", exact: true });
  const box = await confirm.boundingBox();
  expect(box).not.toBeNull();
  if (touch) expect(box!.height).toBeGreaterThanOrEqual(44);
  else expect(Math.abs(box!.height - 28)).toBeLessThanOrEqual(1);
  await assertNoDocumentHorizontalOverflow(page);
  for (const theme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme: theme as "light" | "dark" });
    await expect(page.locator("html")).toHaveClass(new RegExp(theme));
    await confirm.scrollIntoViewIfNeeded();
    await page.screenshot({
      path: test.info().outputPath(`ssh-trust-review-${theme}.png`),
      fullPage: true,
    });
  }
  expect(trusts).toBe(0);
  if (touch) await confirm.tap();
  else await confirm.click();
  await expect(inspect).toBeFocused();
  expect(trusts).toBe(1);
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await activate(inspect);
  await expect(
    page.getByRole("status").filter({ hasText: "Host key matches the trusted key" }),
  ).toBeVisible();
  await expect(page.getByText(newPin, { exact: true })).toHaveCount(1);
  await expect(confirm).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Done", exact: true })).toHaveCount(0);
  if (!touch) await expect(inspect).toBeFocused();
  await expect(page.getByRole("button", { name: "Test SSH access", exact: true })).toBeEnabled();
  expect(trusts).toBe(1);
}
