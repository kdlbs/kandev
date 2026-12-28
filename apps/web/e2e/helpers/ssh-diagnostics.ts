import { expect, test, type Locator, type Page } from "@playwright/test";
import { seedSSHLayout } from "./ssh-management-layout";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
export async function exerciseSSHDiagnostics(page: Page, baseUrl: string, touch: boolean) {
  const { route } = await seedSSHLayout(baseUrl);
  route.destination.fingerprint = "SHA256:public-fixture-host";
  await page.route("**/api/v1/ssh/managed/connections", (r) => r.fulfill({ json: [route] }));
  let response = { stamp: route.stamp, ready: true, checks: [] as { code: string; hop: string }[] };
  let inspections = 0;
  let trustWrites = 0;
  await page.route(`**/connections/${route.destination.id}/observe`, (request) => {
    inspections++;
    return request.fulfill({
      json: {
        stamp: route.stamp,
        receipt: "inspection",
        fingerprint: "SHA256:observed",
        public_key: "public",
      },
    });
  });
  await page.route(`**/connections/${route.destination.id}/trust`, (request) => {
    trustWrites++;
    return request.abort();
  });
  let fail = false;
  let checkRequests = 0;
  let loginRequests = 0;
  await page.route(`**/connections/${route.destination.id}/preflight`, (r) => {
    checkRequests++;
    return r.fulfill(
      fail ? { status: 503, json: { error: "ssh_operation_failed" } } : { json: response },
    );
  });
  await page.route(`**/connections/${route.destination.id}/test`, (r) => {
    loginRequests++;
    return r.fulfill({
      status: 400,
      json: { error: "ssh_authentication_rejected", hop: "destination" },
    });
  });
  await page.goto(
    `/settings/executors/ssh-connections?id=${route.destination.id}&section=diagnostics`,
  );
  await expect(page.getByRole("tablist")).toHaveCount(0);
  const check = page.getByRole("button", { name: "Check setup", exact: true });
  const login = page.getByRole("button", { name: "Test SSH access", exact: true });
  const heading = page.getByText("Local checks", { exact: true });
  await expect(page.getByText("Local checks", { exact: true })).toBeFocused();
  await expect(
    page.getByText("This does not attempt an SSH login.", { exact: false }),
  ).toBeVisible();
  await expect(login).toHaveCount(1);
  const liveHeading = page.getByRole("heading", { name: "Sign-in", exact: true });
  const livePosition = (await liveHeading.boundingBox())!;
  const setupPosition = (await heading.boundingBox())!;
  expect(setupPosition.y).toBeGreaterThan(livePosition.y + livePosition.height);
  expect(checkRequests).toBe(0);
  expect(loginRequests).toBe(0);
  for (const control of [check, login]) {
    const height = (await control.boundingBox())!.height;
    if (touch) expect(height).toBeGreaterThanOrEqual(44);
    else expect(Math.abs(height - 28)).toBeLessThanOrEqual(1);
  }
  const activate = (control: Locator) => (touch ? control.tap() : control.press("Enter"));
  if (touch) {
    await check.tap();
  } else {
    await page.keyboard.press("Tab");
    await expect(check).toBeFocused();
    await page.keyboard.press("Enter");
  }
  await expect(page.getByText("No setup issues found", { exact: true })).toBeVisible();
  await expect(page.getByText("SSH access verified", { exact: true })).toHaveCount(0);
  expect(checkRequests).toBe(1);
  expect(loginRequests).toBe(0);
  await activate(login);
  const loginFailure = page
    .getByRole("alert")
    .filter({ hasText: "SSH access could not be verified" });
  await expect(loginFailure).toHaveCount(1);
  await expect(loginFailure).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: "No setup issues found" })).toBeVisible();
  response = {
    stamp: route.stamp,
    ready: false,
    checks: [
      { code: "ssh_agent_empty", hop: "destination" },
      { code: "ssh_trust_required", hop: "bastion" },
      { code: "ssh_future_problem", hop: "" },
    ],
  };
  await activate(check);
  await expect(page.getByText("3 setup issues need attention", { exact: true })).toBeVisible();
  await expect(loginFailure).toBeVisible();
  const destinationIssues = page
    .locator("section")
    .filter({
      has: page.getByRole("heading", { name: "Destination", exact: true }),
    })
    .filter({ has: page.getByRole("heading", { name: "SSH agent", exact: true }) })
    .last();
  const issueBox = (await destinationIssues.boundingBox())!;
  const row = heading.locator("xpath=ancestor::*[@data-settings-row][1]");
  const rowBox = (await row.boundingBox())!;
  const descriptionBox = (await row.locator('[id^="settings-row-description-"]').boundingBox())!;
  const checkBox = (await check.boundingBox())!;
  expect(issueBox.x).toBeGreaterThanOrEqual(descriptionBox.x - 1);
  expect(issueBox.x + issueBox.width).toBeLessThanOrEqual(
    descriptionBox.x + descriptionBox.width + 1,
  );
  expect(Math.abs(checkBox.x + checkBox.width - rowBox.x - rowBox.width)).toBeLessThanOrEqual(1);
  if ((page.viewportSize()?.width ?? 0) < 768) {
    expect(checkBox.y).toBeGreaterThanOrEqual(descriptionBox.y + descriptionBox.height);
  } else {
    expect(descriptionBox.x + descriptionBox.width).toBeLessThanOrEqual(checkBox.x);
  }

  await expect(
    page.getByText(
      "Compare the fingerprint with the server administrator or console. If it matches, select Trust this host key.",
    ),
  ).toBeVisible();
  await activate(page.getByRole("button", { name: "Verify this server", exact: true }));
  await expect(page.getByText("SHA256:observed", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Trust this host key", exact: true }),
  ).toBeVisible();
  expect(inspections).toBe(1);
  expect(trustWrites).toBe(0);
  await activate(page.getByRole("button", { name: "Back", exact: true }));
  await expect(page.getByText("3 setup issues need attention", { exact: true })).toBeVisible();
  const agentIssue = page.getByRole("listitem").filter({
    has: page.getByRole("heading", { name: "SSH agent", exact: true }),
  });
  await expect(
    agentIssue.getByRole("button", { name: "View identity", exact: true }),
  ).toBeVisible();
  const remedy = page.getByRole("button", { name: "View identity", exact: true });
  await expect(
    page.getByText(
      "The SSH agent has no usable keys. Add a key to this agent or select a managed identity.",
    ),
  ).toBeVisible();
  await expect(remedy).toBeVisible();
  const code = page.getByText("ssh_future_problem", { exact: true });
  await expect(code).not.toBeVisible();
  const unknownIssue = page.getByRole("listitem").filter({ hasText: "The operation failed." });
  await activate(unknownIssue.getByText("Technical details", { exact: true }));
  await expect(code).toBeVisible();
  for (const theme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme: theme as "light" | "dark" });
    await expect(page.locator("html")).toHaveClass(new RegExp(theme));
    await page.screenshot({
      path: test.info().outputPath(`ssh-diagnostics-${theme}.png`),
      fullPage: true,
    });
  }
  await activate(remedy);
  await expect(page).toHaveURL(/tab=identities/);
  await activate(page.getByRole("button", { name: "Back to identities", exact: true }));
  await expect(page).toHaveURL(new RegExp(`id=${route.destination.id}`));
  await expect(page.getByRole("heading", { name: "Layout connection", exact: true })).toBeVisible();
  await expect(check).toBeVisible();
  await activate(check);
  await expect(page.getByText("3 setup issues need attention", { exact: true })).toBeVisible();
  fail = true;
  await activate(check);
  const checkFailure = page
    .getByRole("alert")
    .filter({ hasText: "Could not complete setup checks" });
  await expect(checkFailure).toHaveCount(1);
  await expect(checkFailure).toBeVisible();
  await expect(page.getByText("3 setup issues need attention", { exact: true })).toHaveCount(0);
  for (const theme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: theme });
    await checkFailure.scrollIntoViewIfNeeded();
    await page.screenshot({ path: test.info().outputPath(`ssh-diagnostics-failed-${theme}.png`) });
  }
  await activate(login);
  await expect(loginFailure).toBeVisible();
  await assertNoDocumentHorizontalOverflow(page);
}
