import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { dwell, waitForHttp } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

const executorId = "exec-sprites";
const createPath = /^\/api\/v1\/executors\/exec-sprites\/profiles$/;
const tokenKey = "SPRITES_API_TOKEN";

async function profileIds(api: ApiClient) {
  const { executors } = await api.listExecutors();
  const owner = executors.find((item) => item.id === executorId);
  expect(owner).toBeDefined();
  return (owner?.profiles ?? []).map((profile) => profile.id).sort();
}

async function capture(page: Page, state: string) {
  await assertNoDocumentHorizontalOverflow(page, state);
  await page.screenshot({
    path: test.info().outputPath(`sprites-${state}.png`),
    animations: "disabled",
  });
}

function keyPicker(page: Page) {
  return page
    .locator('[data-slot="card"]')
    .filter({ has: page.getByText(/^(API Key|API token)$/) })
    .getByRole("combobox");
}

async function activate(control: Locator, phone: boolean) {
  if (phone) {
    await control.tap();
  } else {
    await control.click();
  }
}

async function openDraft(page: Page, phone: boolean, name: string) {
  await page.route("**/api/v1/sprites/status?*", (route) =>
    route.fulfill({ json: { connected: true, token_configured: true, instance_count: 0 } }),
  );
  await page.route("**/api/v1/sprites/instances?*", (route) => route.fulfill({ json: [] }));
  await page.goto("/settings/executor/exec-sprites");
  const add = page
    .getByTestId("executor-profiles-card-exec-sprites")
    .getByRole("button", { name: "Add", exact: true });
  if (phone) {
    await expect(add).toBeVisible();
    expect((await add.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await add.tap();
  } else {
    await add.press("Enter");
  }
  await expect(page).toHaveURL("/settings/executors/new/sprites?executorId=exec-sprites");
  await page.locator("#profile-name").fill(name);
  await expect(page.getByText("Sprites API key is required.", { exact: true })).toBeVisible();
  const saveBar = page.getByTestId("settings-floating-save");
  const save = saveBar.getByRole("button", { name: "Save changes" });
  await expect(save).toBeEnabled();
  await save.click();
  await expect(page.locator("#profile-sprites-api-key")).toBeFocused();
  await expect(keyPicker(page)).toBeVisible();
  await capture(page, "required");
  return saveBar;
}

// @covers AC-EXECUTORS-PROFILE-EDITOR-001.2, AC-EXECUTORS-PROFILE-EDITOR-001.7, AC-EXECUTORS-PROFILE-EDITOR-001.18
export async function addSecondSpritesProfile(page: Page, api: ApiClient, phone: boolean) {
  const suffix = crypto.randomUUID().slice(0, 8);
  const name = `SpritesV2-${suffix}`;
  const secrets: string[] = [];
  const profiles: string[] = [];
  let testFailed = false;
  let testError: unknown;
  let cleanupFailures: unknown[] = [];
  try {
    const first = await api.createSecret(`sprites-one-${suffix}`, "fixture-one");
    secrets.push(first.id);
    const second = await api.createSecret(`sprites-two-${suffix}`, "fixture-two");
    secrets.push(second.id);
    const sibling = await api.createExecutorProfile(executorId, {
      name: `Sprites-${suffix}`,
      env_vars: [{ key: tokenKey, secret_id: first.id }],
    });
    profiles.push(sibling.id);
    const before = await profileIds(api);
    let posts = 0;
    await page.route(
      (url) => createPath.test(url.pathname),
      async (route) => {
        if (route.request().method() !== "POST") return route.continue();
        posts++;
        if (posts === 1)
          return route.fulfill({ status: 400, json: { error: "Profile creation rejected" } });
        await route.continue();
      },
    );
    const bar = await openDraft(page, phone, name);
    await dwell(
      page,
      150,
      "negative-assertion",
      "Opening Add and entering a name must not submit a profile",
    );
    expect(posts).toBe(0);
    await activate(keyPicker(page), phone);
    await activate(
      page.getByRole("listbox").getByRole("option", { name: second.name, exact: true }),
      phone,
    );
    const rejected = waitForHttp(page, "POST", createPath);
    await activate(bar.getByRole("button", { name: "Save changes" }), phone);
    expect((await rejected).status()).toBe(400);
    await expect(page.getByText("Profile creation rejected", { exact: true })).toBeVisible();
    await expect(page.locator("#profile-name")).toHaveValue(name);
    await expect(keyPicker(page)).toHaveText(second.name);
    expect(await profileIds(api)).toEqual(before);
    await capture(page, "retry");
    const accepted = waitForHttp(page, "POST", createPath);
    await activate(bar.getByRole("button", { name: "Retry save" }), phone);
    const response = await accepted;
    expect(response.ok()).toBe(true);
    const { id } = await response.json();
    profiles.push(id);
    const binding = { key: tokenKey, secret_id: second.id };
    expect(response.request().postDataJSON()).toMatchObject({ name });
    expect(response.request().postDataJSON().env_vars).toEqual([binding]);
    await expect(page).toHaveURL(`/settings/executors/${id}`);
    await page.reload();
    await expect(page.locator("#profile-name")).toHaveValue(name);
    await expect(keyPicker(page)).toHaveText(second.name);
    await capture(page, "saved");
    expect(posts).toBe(2);
    expect(await profileIds(api)).toEqual([...before, id].sort());
    expect((await api.getExecutorProfile(executorId, id)).env_vars).toMatchObject([binding]);
    expect((await api.getExecutorProfile(executorId, sibling.id)).env_vars).toMatchObject([
      { key: tokenKey, secret_id: first.id },
    ]);
  } catch (error) {
    testFailed = true;
    testError = error;
  } finally {
    const profileCleanup = await Promise.allSettled(
      profiles.map((id) => api.deleteExecutorProfile(id)),
    );
    const secretCleanup = await Promise.allSettled(secrets.map((id) => api.deleteSecret(id)));
    const cleanup = [...profileCleanup, ...secretCleanup];
    cleanupFailures = cleanup
      .filter((result) => result.status === "rejected")
      .map((result) => result.reason);
  }
  if (testFailed) throw testError;
  if (cleanupFailures.length) {
    throw new AggregateError(cleanupFailures, "Could not remove Sprites test fixtures");
  }
}
