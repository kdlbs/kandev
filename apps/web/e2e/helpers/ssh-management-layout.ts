import { randomUUID } from "node:crypto";
import { expect, test, type Locator, type Page } from "@playwright/test";
import { assertNoDocumentHorizontalOverflow, requireBox } from "./layout-assertions";

export async function seedSSHLayout(baseUrl: string, name = "Layout connection") {
  const post = async (path: string, body: unknown) => {
    const response = await fetch(`${baseUrl}/api/v1/ssh/managed${path}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    expect(response.ok).toBe(true);
    return response.json();
  };
  const identity = await post("/identities", {
    request_id: randomUUID(),
    kind: "generate",
    label: "Layout identity",
  });
  const route = await post("/connections", {
    request_id: randomUUID(),
    expected_version: 0,
    connection: {
      name,
      host: "layout.invalid",
      port: 22,
      user: "deploy",
      identity_id: identity.id,
    },
  });
  return { identity, route };
}

// @covers AC-EXECUTORS-SSH-CONNECTIONS-004.8, 004.9, 004.12, 004.22
export async function exerciseSSHLayout(page: Page, baseUrl: string, mobile: boolean) {
  const { route } = await seedSSHLayout(baseUrl);
  const url = `/settings/executors/ssh-connections?id=${route.destination.id}`;
  const touch = mobile && (await page.evaluate(() => navigator.maxTouchPoints > 0));
  const activate = (locator: Locator) => (touch ? locator.tap() : locator.click());
  const operations: string[] = [];
  page.on("request", (request) => {
    const path = new URL(request.url()).pathname;
    if (/\/ssh\/managed\/connections\/[^/]+\/(test|trust|observe|preflight|enroll)$/.test(path))
      operations.push(path);
  });

  const heading = (name: string) => page.getByRole("heading", { name, exact: true });
  const endpoint = page.getByText("deploy@layout.invalid:22", { exact: true });
  const inspect = page.getByRole("button", { name: "Inspect host key", exact: true });
  for (const section of ["", "&section=overview", "&section=access", "&section=diagnostics"]) {
    await page.goto(url + section);
    await expect(heading("Layout connection")).toBeVisible();
    await expect(endpoint).toHaveCount(1);
    await expect(endpoint).toBeVisible();
    await expect(page.getByText("Layout identity", { exact: true })).toBeVisible();
    await expect(page.getByRole("tablist")).toHaveCount(0);
    await expect(inspect).toHaveCount(1);
    await expect(inspect).toBeVisible();
  }
  const accessGroup = page
    .locator("section")
    .filter({ has: heading("Access") })
    .last();
  await expect(accessGroup.locator("[data-settings-row]")).toHaveCount(3);
  await expect(accessGroup.getByText("Server key", { exact: true })).toBeVisible();
  await expect(inspect).toHaveAttribute("data-variant", "default");
  await expect(
    accessGroup.getByRole("button", { name: "Test SSH access", exact: true }),
  ).toHaveAttribute("aria-disabled", "true");
  expect(await accessGroup.locator('button[data-variant="default"]').count()).toBe(1);
  await expect(page.getByLabel("Host", { exact: true })).toHaveCount(0);
  await expect(page.getByLabel("SSH password", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Delete connection", exact: true })).toBeVisible();
  const edit = page.getByRole("button", { name: "Edit", exact: true });
  const box = await edit.boundingBox();
  expect(box).not.toBeNull();
  if (mobile) expect(box!.height).toBeGreaterThanOrEqual(44);
  else expect(Math.abs(box!.height - 28)).toBeLessThanOrEqual(1);
  await assertNoDocumentHorizontalOverflow(page);
  await page.screenshot({
    path: test.info().outputPath("ssh-connection-detail.png"),
    fullPage: true,
  });

  await activate(edit);
  await expect(page.getByLabel("Host", { exact: true })).toHaveValue("layout.invalid");
  const bastion = page.locator("summary").filter({ hasText: "Use a bastion" });
  await expect(bastion.locator("svg")).toBeVisible();
  await activate(bastion);
  await expect(bastion.locator("..")).toHaveJSProperty("open", true);
  await activate(bastion);
  await expect(bastion.locator("..")).toHaveJSProperty("open", false);
  await activate(page.getByRole("button", { name: "Cancel", exact: true }));
  await expect(edit).toBeFocused();
  await activate(edit);
  await page.getByLabel("Name", { exact: true }).fill("Renamed layout connection");
  const saved = page.waitForResponse(
    (r) =>
      r.url().includes(`/connections/${route.destination.id}`) && r.request().method() === "PATCH",
  );
  await activate(page.getByRole("button", { name: "Save changes", exact: true }));
  expect((await saved).ok()).toBe(true);
  await expect(heading("Renamed layout connection")).toBeVisible();
  await expect(inspect).toBeVisible();
  await page.reload();
  await expect(heading("Renamed layout connection")).toBeVisible();
  await activate(page.getByRole("button", { name: "Back to connections", exact: true }));
  const row = page.locator(`a[id="ssh-row-${route.destination.id}"]`);
  await expect(row).toHaveCount(1);
  await expect(row).toContainText("deploy@layout.invalid:22");
  await expect(row).toBeFocused();
  const collection = await requireBox(page.getByRole("tabpanel"), "connection collection");
  if (touch) await row.tap();
  else await row.press("Enter");
  await expect(heading("Renamed layout connection")).toBeVisible();
  await expect(inspect).toHaveCount(1);
  await expect(inspect).toBeVisible();
  const detail = await requireBox(page.getByTestId("ssh-connection-detail"), "connection detail");
  expect(Math.abs(detail.x - collection.x)).toBeLessThanOrEqual(1);
  expect(Math.abs(detail.width - collection.width)).toBeLessThanOrEqual(1);
  await assertNoDocumentHorizontalOverflow(page);
  expect(operations).toEqual([]);
}

export async function exerciseSSHDetailNarrowPane(page: Page, baseUrl: string) {
  const name = "LongConnectionName".repeat(6);
  const { route } = await seedSSHLayout(baseUrl, name);
  // A 1920 × 720 desktop at 200% zoom exposes a 960 × 360 CSS pixel viewport.
  await page.setViewportSize({ width: 960, height: 360 });
  await page.goto(`/settings/executors/ssh-connections?id=${route.destination.id}`);
  await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
  await assertNoDocumentHorizontalOverflow(page);
  const scroller = page.getByTestId("settings-scroll-container");
  await expect(scroller).toHaveCSS("overflow-y", "auto");
  const check = page.getByRole("button", { name: "Check setup", exact: true });
  await check.scrollIntoViewIfNeeded();
  await expect.poll(() => scroller.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
  expect(
    await check.evaluate((element) => {
      const scrollOwners = [];
      for (let node = element.parentElement; node; node = node.parentElement) {
        if (
          /^(auto|scroll)$/.test(getComputedStyle(node).overflowY) &&
          node.scrollHeight > node.clientHeight
        ) {
          scrollOwners.push(node.dataset.testid);
        }
      }
      return scrollOwners;
    }),
  ).toEqual(["settings-scroll-container"]);
}

export async function exerciseSSHCollection(page: Page, baseUrl: string) {
  const { route } = await seedSSHLayout(baseUrl);
  const response = await fetch(`${baseUrl}/api/v1/ssh/managed/connections`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      request_id: randomUUID(),
      expected_version: 0,
      connection: { ...route.destination, id: undefined, version: 0, revision: 0 },
    }),
  });
  expect(response.ok).toBe(true);
  const duplicate = await response.json();
  await page.goto("/settings/executors/ssh-connections");
  const rows = page.getByRole("link").filter({ hasText: "Layout connection" });
  await expect(rows.filter({ hasText: route.destination.id })).toHaveCount(1);
  await expect(rows.filter({ hasText: duplicate.destination.id })).toHaveCount(1);
  await assertSSHCollectionToolbar(page);

  await expect(rows.filter({ hasText: route.destination.id })).toContainText(
    "deploy@layout.invalid:22",
  );
  await page.evaluate(() => localStorage.setItem("theme", "dark"));
  await page.reload();
  await expect(page.locator("html")).toHaveClass(/dark/);
  await assertNoDocumentHorizontalOverflow(page);
  await page.evaluate(() => localStorage.setItem("theme", "light"));
  await page.reload();
  await expect(page.locator("html")).not.toHaveClass(/dark/);
  await assertNoDocumentHorizontalOverflow(page);
  await page.evaluate(() => {
    document.cookie = "kandev_locale=pseudo; path=/; max-age=31536000; SameSite=Lax";
  });
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "pseudo");
  await expect(rows.filter({ hasText: route.destination.id })).toHaveCount(1);
  await assertNoDocumentHorizontalOverflow(page);
}

export async function exerciseSSHIdentityRemoval(page: Page, baseUrl: string, touch: boolean) {
  const name = `Unused identity ${randomUUID()}`;
  const response = await fetch(`${baseUrl}/api/v1/ssh/managed/identities`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ request_id: randomUUID(), kind: "generate", label: name }),
  });
  expect(response.ok).toBe(true);
  const identity = await response.json();
  await page.goto(`/settings/executors/ssh-connections?tab=identities&id=${identity.id}`);
  await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
  const remove = page.getByRole("button", { name: "Delete identity", exact: true });
  const activate = (locator: Locator) => (touch ? locator.tap() : locator.click());
  await activate(remove);
  const confirmation = page.getByRole("dialog", { name: "Delete identity", exact: true });
  await expect(confirmation).toBeVisible();
  await activate(confirmation.getByRole("button", { name: "Cancel", exact: true }));
  await expect(remove).toBeFocused();
  await activate(remove);
  const deleted = page.waitForResponse(
    (r) =>
      new URL(r.url()).pathname.endsWith(`/identities/${identity.id}`) &&
      r.request().method() === "DELETE",
  );
  await activate(confirmation.getByRole("button", { name: "Delete identity", exact: true }));
  expect((await deleted).ok()).toBe(true);
  await expect(page).not.toHaveURL(/id=/);
  await expect(page.getByRole("button", { name: "New identity", exact: true })).toBeFocused();
  await expect(page.getByRole("link").filter({ hasText: name })).toHaveCount(0);
}

// @covers AC-EXECUTORS-SSH-CONNECTIONS-004.13
export async function assertSSHCollectionToolbar(page: Page) {
  const title = await page
    .getByRole("heading", { name: "SSH connections", exact: true })
    .boundingBox();
  const tabs = await page.getByRole("tablist").boundingBox();
  const create = await page.locator("#ssh-create-resource").boundingBox();
  expect(title).not.toBeNull();
  expect(tabs).not.toBeNull();
  expect(create).not.toBeNull();
  expect(tabs!.y).toBeGreaterThan(title!.y + title!.height);
  expect(Math.abs(tabs!.x - title!.x)).toBeLessThanOrEqual(1);
  if ((page.viewportSize()?.width ?? 1280) < 768) {
    expect(create!.y).toBeGreaterThanOrEqual(tabs!.y + tabs!.height);
    expect(Math.abs(create!.x - title!.x)).toBeLessThanOrEqual(1);
    const toolbar = await page.locator("#ssh-create-resource").locator("..").boundingBox();
    expect(Math.abs(create!.width - toolbar!.width)).toBeLessThanOrEqual(1);
  } else {
    expect(
      Math.abs(create!.y + create!.height / 2 - (tabs!.y + tabs!.height / 2)),
    ).toBeLessThanOrEqual(1);
    expect(create!.x - (tabs!.x + tabs!.width)).toBeGreaterThanOrEqual(8);
    expect(create!.x - (tabs!.x + tabs!.width)).toBeLessThanOrEqual(24);
  }
}
