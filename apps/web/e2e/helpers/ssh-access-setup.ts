import { expect, test, type Page, type Locator } from "@playwright/test";
import { seedSSHLayout } from "./ssh-management-layout";
import { assertNoDocumentHorizontalOverflow, requireBox } from "./layout-assertions";
import pseudoSettings from "../../src/locales/pseudo/settings.json";
import { dwell } from "./causal-waits";

/** UI metadata/transport fixtures only. The containers project proves actual SSH. */
export async function exerciseSSHAccess(page: Page, baseUrl: string, touch: boolean) {
  if (!touch) await page.setViewportSize({ width: 1440, height: 1000 });
  const { identity, route } = await seedSSHLayout(baseUrl);
  route.destination.fingerprint = "SHA256:public-host-fixture";
  route.destination.verified_route = route.stamp;
  const activate = (locator: Locator) => (touch ? locator.tap() : locator.click());
  const operations: string[] = [];
  page.on("request", (request) => {
    if (
      request.method() === "POST" &&
      /\/ssh\/managed\/connections\/[^/]+\/(test|trust|observe|preflight|enroll)$/.test(
        new URL(request.url()).pathname,
      )
    )
      operations.push(request.url());
  });
  await page.route("**/api/v1/ssh/managed/connections", (request) =>
    request.fulfill({ json: [route] }),
  );
  await page.route(`**/connections/${route.destination.id}/preflight`, (request) =>
    request.fulfill({ json: { stamp: route.stamp, checks: [], ready: true } }),
  );
  let installs = 0;
  let releaseInstall!: () => void;
  const pendingInstall = new Promise<void>((resolve) => {
    releaseInstall = resolve;
  });
  await page.route(
    `**/api/v1/ssh/managed/connections/${route.destination.id}/enroll`,
    async (request) => {
      installs++;
      const body = request.request().postDataJSON();
      expect(body.expected_stamp).toBe(route.stamp);
      expect(body.key_fingerprint).toBe(identity.fingerprint);
      if (body.mode === "password") expect(body.password === "disposable-ui-password").toBe(true);
      else {
        expect(body.mode).toBe("identity");
        expect(body.bootstrap_identity_id).toBe(identity.id);
        expect(body).not.toHaveProperty("password");
      }
      route.latest_enrollment = {
        request_id: body.request_id,
        connection_id: route.destination.id,
        stamp: route.stamp,
        key_fingerprint: identity.fingerprint,
        created_at: new Date().toISOString(),
        state: installs === 1 ? "verified" : "outcome_unknown",
      };
      if (installs === 1) await pendingInstall;
      await request.fulfill({ json: route.latest_enrollment });
    },
  );
  await page.goto(`/settings/executors/ssh-connections?id=${route.destination.id}`);
  await expect(page.getByRole("heading", { name: "Layout connection", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Install public key", exact: true })).toBeVisible();
  await expect(page.getByLabel("SSH password", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("tablist")).toHaveCount(0);
  const check = page.getByRole("button", { name: "Check setup", exact: true });
  await expect(check).toBeVisible();
  await dwell(
    page,
    250,
    "negative-assertion",
    "opening a saved connection must not invoke any SSH operation",
  );
  expect(operations).toEqual([]);
  await expect(page.getByText("SSH access verified", { exact: true })).toBeVisible();
  await activate(check);
  const result = page.getByText("No setup issues found", { exact: true });
  await expect(result).toBeVisible();
  const access = page.getByRole("heading", { name: "Sign-in", exact: true });
  const setup = page.getByText("Local checks", { exact: true });
  const initialOffset = await setupOffset(access, setup);
  await activate(page.getByRole("button", { name: "Install public key", exact: true }));
  const surface = page.getByRole("dialog", { name: "Install public key", exact: true });
  await expect(surface).toBeVisible();
  await expect(surface.getByText("deploy@layout.invalid:22", { exact: true })).toBeVisible();
  await expect(
    surface.getByRole("button", { name: "Review installation", exact: true }),
  ).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Check setup", exact: true })).toHaveCount(0);
  for (const theme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: theme });
    await expect(page.locator("html")).toHaveClass(new RegExp(theme));
    await page
      .getByRole("heading", { name: "Install public key", exact: true })
      .scrollIntoViewIfNeeded();
    await page.screenshot({ path: test.info().outputPath(`ssh-install-choice-${theme}.png`) });
  }
  await activate(surface.getByRole("button", { name: "Copy public key", exact: true }));
  await expect(surface.getByRole("button", { name: "Copy public key", exact: true })).toBeVisible();
  expect(installs).toBe(0);
  await activate(surface.getByRole("button", { name: "Back", exact: true }));
  await activate(surface.getByRole("button", { name: "Use SSH password", exact: true }));
  const password = page.getByLabel("SSH password", { exact: true });
  await expect(password).toBeFocused();
  const passwordLayout = await enrollmentFieldLayout(surface, password);
  expect(operations).toHaveLength(1);
  await password.fill("discarded-ui-password");
  await activate(page.getByRole("button", { name: "Close setup", exact: true }));
  await expect(result).toBeVisible();
  expect(await setupOffset(access, setup)).toEqual(initialOffset);
  await activate(page.getByRole("button", { name: "Install public key", exact: true }));
  await activate(page.getByRole("button", { name: "Use SSH password", exact: true }));
  await expect(password).toHaveValue("");
  await password.fill("discarded-ui-password");
  if (touch) await activate(surface.getByRole("button", { name: "Close setup", exact: true }));
  else await page.keyboard.press("Escape");
  await expect(surface).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Install public key", exact: true })).toBeFocused();
  await activate(page.getByRole("button", { name: "Back to connections", exact: true }));
  await expect(password).toHaveCount(0);
  const row = page.locator(`a[id="ssh-row-${route.destination.id}"]`);
  await expect(row).toBeFocused();
  await activate(row);
  await expect(password).toHaveCount(0);
  await activate(page.getByRole("button", { name: "Install public key", exact: true }));
  await activate(page.getByRole("button", { name: "Use SSH password", exact: true }));
  await expect(password).toHaveValue("");
  await password.fill("disposable-ui-password");
  await activate(page.getByRole("button", { name: "Review installation", exact: true }));
  const confirmation = page.getByRole("region", { name: "Authorize this key", exact: true });
  await expect(confirmation).toContainText("deploy@layout.invalid:22");
  await expect(confirmation).toContainText(route.destination.fingerprint);
  await expect(confirmation).toContainText(identity.fingerprint);
  for (const theme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: theme });
    await expect(page.locator("html")).toHaveClass(new RegExp(theme));
    await confirmation
      .getByRole("button", { name: "Install public key", exact: true })
      .scrollIntoViewIfNeeded();
    await page.screenshot({ path: test.info().outputPath(`ssh-install-review-${theme}.png`) });
  }
  const installed = page.waitForResponse((response) =>
    response.url().endsWith(`/${route.destination.id}/enroll`),
  );
  await activate(confirmation.getByRole("button", { name: "Install public key", exact: true }));
  try {
    await expect(password).toHaveCount(0);
    const running = page
      .getByRole("status")
      .filter({ hasText: "Installing the key and checking access" });
    await expect(running).toBeVisible();
    for (const theme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme: theme });
      await running.scrollIntoViewIfNeeded();
      await page.screenshot({ path: test.info().outputPath(`ssh-install-pending-${theme}.png`) });
    }
  } finally {
    releaseInstall();
  }
  expect((await installed).ok()).toBe(true);
  await expect(password).toHaveCount(0);
  await expect(
    page.getByText("Key installed and remote access verified.", { exact: true }),
  ).toBeVisible();
  await expect(
    confirmation.getByRole("button", { name: "Install public key", exact: true }),
  ).toBeFocused();
  expect(installs).toBe(1);
  await assertNoDocumentHorizontalOverflow(page);
  await page.screenshot({
    path: test.info().outputPath("ssh-access-verified.png"),
    fullPage: true,
  });
  await activate(page.getByRole("button", { name: "Close setup", exact: true }));
  await expect(
    page.getByText("Key installed and remote access verified.", { exact: true }),
  ).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Install public key", exact: true })).toBeFocused();
  await activate(page.getByRole("button", { name: "Install public key", exact: true }));
  await activate(page.getByRole("button", { name: "Use SSH password", exact: true }));
  await expect(password).toHaveValue("");
  await activate(page.getByRole("button", { name: "Close setup", exact: true }));
  await expect(password).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Install public key", exact: true })).toBeFocused();
  await activate(page.getByRole("button", { name: "Install public key", exact: true }));
  await activate(page.getByRole("button", { name: "Use an existing identity", exact: true }));
  const picker = page.locator("#ssh-enrollment-identity");
  await expect(picker).toBeFocused();
  expect(await enrollmentFieldLayout(surface, picker)).toEqual(passwordLayout);
  await picker.selectOption(identity.id);
  await activate(page.getByRole("button", { name: "Review installation", exact: true }));
  await expect(confirmation).toContainText(identity.label);
  await activate(confirmation.getByRole("button", { name: "Install public key", exact: true }));
  const uncertain = page.getByRole("status").filter({ hasText: "Enrollment was interrupted" });
  await expect(uncertain).toBeVisible();
  await expect(password).toHaveCount(0);
  for (const theme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: theme });
    await uncertain.scrollIntoViewIfNeeded();
    await page.screenshot({ path: test.info().outputPath(`ssh-install-unknown-${theme}.png`) });
  }

  expect(installs).toBe(2);
  await activate(surface.getByRole("button", { name: "Close setup", exact: true }));
  await exerciseRejectedLogin(page, route.destination.id, activate, operations);
  await page.evaluate(() => {
    document.cookie = "kandev_locale=pseudo; path=/; max-age=31536000; SameSite=Lax";
  });
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "pseudo");
  await page
    .getByRole("button", { name: pseudoSettings["sshManager.ui.installKey"], exact: true })
    .click();
  await expect(
    page.getByRole("button", {
      name: pseudoSettings["sshManager.experience.useIdentity"],
      exact: true,
    }),
  ).toBeVisible();
  await assertNoDocumentHorizontalOverflow(page);
  await page.screenshot({ path: test.info().outputPath("ssh-install-pseudo.png") });
}

async function enrollmentFieldLayout(surface: Locator, field: Locator) {
  const id = await field.getAttribute("id");
  const input = await requireBox(field, "enrollment input");
  const label = await requireBox(surface.locator(`label[for="${id}"]`), "enrollment label");
  return {
    height: Math.round(input.height),
    labelGap: Math.round(input.y - label.y - label.height),
  };
}

async function exerciseRejectedLogin(
  page: Page,
  connectionId: string,
  activate: (locator: Locator) => Promise<void>,
  operations: string[],
) {
  await page.route(`**/connections/${connectionId}/test`, (request) =>
    request.fulfill({
      status: 400,
      json: { error: "ssh_authentication_rejected", hop: "destination" },
    }),
  );
  const testAccess = page.getByRole("button", { name: "Test SSH access", exact: true });
  await activate(testAccess);
  await expect(testAccess).toBeFocused();
  const failure = page.getByRole("alert");
  await expect(failure).toHaveCount(1);
  await expect(failure).toContainText("SSH access could not be verified");
  await expect(failure).toContainText("rejected this identity");
  const install = page.getByRole("button", { name: "Install public key", exact: true });
  const setup = page.getByRole("button", { name: "Review setup checks", exact: true });
  await expect(install).toBeEnabled();
  await expect(setup).toBeEnabled();
  await activate(setup);
  await expect(page.getByText("Local checks", { exact: true })).toBeFocused();
  await expect(failure).toBeVisible();
  expect(operations.map((url) => new URL(url).pathname.split("/").at(-1))).toEqual([
    "preflight",
    "enroll",
    "enroll",
    "test",
  ]);
}

async function setupOffset(access: Locator, setup: Locator) {
  const origin = await requireBox(access, "SSH access");
  const position = await requireBox(setup, "SSH setup");
  return { x: Math.round(position.x - origin.x), y: Math.round(position.y - origin.y) };
}

// @covers AC-EXECUTORS-SSH-SETUP-002.1, 002.2
export async function exerciseSSHStoredResult(page: Page, baseUrl: string, touch: boolean) {
  if (!touch) await page.setViewportSize({ width: 1440, height: 1000 });
  const { route } = await seedSSHLayout(baseUrl);
  route.destination.fingerprint = "SHA256:public-host-fixture";
  route.destination.last_test = {
    stamp: route.stamp,
    at: "2026-12-27T18:00:00Z",
    code: "ssh_authentication_rejected",
    hop: "destination",
  };
  const activate = (locator: Locator) => (touch ? locator.tap() : locator.click());
  await page.route("**/api/v1/ssh/managed/connections", (request) =>
    request.fulfill({ json: [route] }),
  );
  await page.route(`**/connections/${route.destination.id}/test`, (request) => {
    route.destination.verified_route = route.stamp;
    route.destination.last_test = { stamp: route.stamp, at: "2026-12-27T19:00:00Z" };
    return request.fulfill({ json: route });
  });
  await page.goto("/settings/executors/ssh-connections");
  const row = page.locator(`a[id="ssh-row-${route.destination.id}"]`);
  await expect(row).toContainText("rejected this identity");
  await activate(row);
  const failed = page.getByRole("alert").filter({ hasText: "rejected this identity" });
  await expect(failed).toBeVisible();
  await expect(page.getByRole("button", { name: "Test SSH access", exact: true })).toHaveAttribute(
    "data-variant",
    "default",
  );
  await expect(page.locator('time[datetime="2026-12-27T18:00:00Z"]')).toBeVisible();
  await page.reload();
  await expect(failed).toBeVisible();
  await failed.scrollIntoViewIfNeeded();
  await assertNoDocumentHorizontalOverflow(page);
  await page.screenshot({ path: test.info().outputPath("stored-result-failed.png") });
  await activate(page.getByRole("button", { name: "Test SSH access", exact: true }));
  await expect(failed).toHaveCount(0);
  await expect(page.locator('time[datetime="2026-12-27T19:00:00Z"]')).toBeVisible();
  await page.reload();
  await expect(page.getByText("SSH access verified", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Test SSH access", exact: true })).toHaveAttribute(
    "data-variant",
    "outline",
  );
  await expect(page.locator('time[datetime="2026-12-27T19:00:00Z"]')).toBeVisible();
  await page.getByText("SSH access verified", { exact: true }).scrollIntoViewIfNeeded();
  await assertNoDocumentHorizontalOverflow(page);
  await page.screenshot({ path: test.info().outputPath("stored-result-verified.png") });
  await activate(page.getByRole("button", { name: "Back to connections", exact: true }));
  await expect(row).not.toContainText("rejected this identity");
  await expect(row).toContainText("SSH access verified");
}
