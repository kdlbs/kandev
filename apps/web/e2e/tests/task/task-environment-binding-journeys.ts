import { expect, type Locator, type Page, type Route } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { openTaskSession } from "../../helpers/session";
import {
  captureEnvironmentSurface,
  chooseBindingSecret,
  cleanupEnvironmentTask,
  openDesktopEnvironmentPanel,
  openPhoneEnvironmentPanel,
  repositoryBindingKeys,
  seedEnvironmentTask,
  type EnvironmentFixture,
  type EnvironmentSurfaceKey,
} from "./task-environment-panel-helpers";
import {
  cleanupEnvironmentSelectionFixture,
  expectBindingPreviewRequest,
  PREVIEW_SECRET_PLACEHOLDER,
  routeEnvironmentPreview,
  seedEnvironmentSelectionFixture,
} from "./task-environment-binding-preview-helpers";

async function clickOrTap(locator: Locator, mobile: boolean) {
  if (mobile) await locator.tap();
  else await locator.click();
}

function observeRepositoryPatches(page: Page, repositoryId: string) {
  let count = 0;
  page.on("request", (request) => {
    if (
      request.method() === "PATCH" &&
      new URL(request.url()).pathname === "/api/v1/repositories/" + repositoryId
    ) {
      count += 1;
    }
  });
  return () => count;
}

async function currentBindings(apiClient: ApiClient, repositoryId: string) {
  return (await apiClient.getRepository(repositoryId)).secret_bindings ?? [];
}

async function openBindingEditor(page: Page, repositoryId: string, key: string, mobile: boolean) {
  await clickOrTap(page.getByTestId("env-binding-edit-" + repositoryId + "-" + key), mobile);
  const editor = page.getByTestId("env-binding-editor");
  await expect(editor).toBeVisible();
  return editor;
}

async function assertStaleAndReload(page: Page, editor: Locator, mobile: boolean) {
  const reload = page.getByTestId("env-binding-stale-reload");
  await expect(reload).toBeVisible();
  await expect(editor.getByRole("alert")).toBeVisible();
  await clickOrTap(reload, mobile);
  await expect(reload).toHaveCount(0);
  await expect(page.getByTestId("env-binding-latest-review")).toBeVisible();
}

async function makeSecret(
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: EnvironmentFixture,
  name: string,
) {
  const secret = await apiClient.createSecret(name, "synthetic-" + name + "-value", {
    scope: "workspace",
    workspaceId: seedData.workspaceId,
  });
  fixture.additionalSecretIds = [...(fixture.additionalSecretIds ?? []), secret.id];
  return secret;
}

/** Covers stale target, delete and occupied-key guards, merge, reload, and late 409 recovery. */
export async function runStaleBindingJourney(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  mobile: boolean,
): Promise<void> {
  const surface: EnvironmentSurfaceKey = mobile ? "phone/stale" : "desktop/stale";
  const key = "E2E_STALE_BINDING";
  let fixture: EnvironmentFixture | undefined;
  try {
    fixture = await seedEnvironmentTask(
      apiClient,
      seedData,
      (mobile ? "Phone" : "Desktop") + " stale binding",
      { bindKeys: [key] },
    );
    const changedSecret = await makeSecret(apiClient, seedData, fixture, "Stale external change");
    const alternateSecret = await makeSecret(
      apiClient,
      seedData,
      fixture,
      "Stale alternate target",
    );
    const unrelatedSecret = await makeSecret(
      apiClient,
      seedData,
      fixture,
      "Stale unrelated binding",
    );
    await openTaskSession(page, fixture.taskId);
    const panel = mobile
      ? await openPhoneEnvironmentPanel(page)
      : await openDesktopEnvironmentPanel(page);
    const pagePatchCount = observeRepositoryPatches(page, seedData.repositoryId);

    const editor = await openBindingEditor(page, seedData.repositoryId, key, mobile);
    await page.getByTestId("env-binding-key").fill("E2E_STALE_RENAMED");
    await chooseBindingSecret(page, alternateSecret.name, mobile);
    await apiClient.updateRepository(seedData.repositoryId, {
      secret_bindings: [...fixture.baselineBindings, { key, secret_id: changedSecret.id }],
    });
    let expectedPatchCount = pagePatchCount();
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await assertStaleAndReload(page, editor, mobile);
    expect(pagePatchCount()).toBe(expectedPatchCount);
    await captureEnvironmentSurface(
      page,
      surface,
      "A changed original key-to-secret pair is rejected and the editor offers a reviewed reload without issuing a repository write.",
      { suffix: "changed-target" },
    );
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await expect(editor).toHaveCount(0);
    await expect
      .poll(() => currentBindings(apiClient, seedData.repositoryId))
      .toContainEqual({ key: "E2E_STALE_RENAMED", secret_id: alternateSecret.id });

    const occupiedEditor = await openBindingEditor(
      page,
      seedData.repositoryId,
      "E2E_STALE_RENAMED",
      mobile,
    );
    await page.getByTestId("env-binding-key").fill("E2E_STALE_OCCUPIED");
    const current = await currentBindings(apiClient, seedData.repositoryId);
    await apiClient.updateRepository(seedData.repositoryId, {
      secret_bindings: [...current, { key: "E2E_STALE_OCCUPIED", secret_id: changedSecret.id }],
    });
    expectedPatchCount = pagePatchCount();
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await assertStaleAndReload(page, occupiedEditor, mobile);
    expect(pagePatchCount()).toBe(expectedPatchCount);
    await captureEnvironmentSurface(
      page,
      surface,
      "A concurrent binding that occupies the draft key is preserved; the editor reloads before the user chooses another target.",
      { suffix: "occupied-target" },
    );
    await page.getByTestId("env-binding-key").fill("E2E_STALE_OCCUPIED_RETRY");
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await expect(occupiedEditor).toHaveCount(0);
    await expect
      .poll(() => currentBindings(apiClient, seedData.repositoryId))
      .toContainEqual({ key: "E2E_STALE_OCCUPIED_RETRY", secret_id: alternateSecret.id });
    await expect
      .poll(() => currentBindings(apiClient, seedData.repositoryId))
      .toContainEqual({ key: "E2E_STALE_OCCUPIED", secret_id: changedSecret.id });

    const deletedEditor = await openBindingEditor(
      page,
      seedData.repositoryId,
      "E2E_STALE_OCCUPIED_RETRY",
      mobile,
    );
    await page.getByTestId("env-binding-key").fill("E2E_STALE_DELETED_RETRY");
    const beforeDelete = await currentBindings(apiClient, seedData.repositoryId);
    await apiClient.updateRepository(seedData.repositoryId, {
      secret_bindings: beforeDelete.filter((binding) => binding.key !== "E2E_STALE_OCCUPIED_RETRY"),
    });
    expectedPatchCount = pagePatchCount();
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await assertStaleAndReload(page, deletedEditor, mobile);
    expect(pagePatchCount()).toBe(expectedPatchCount);
    await captureEnvironmentSurface(
      page,
      surface,
      "A deleted original binding is rejected until the user reloads and reviews the preserved draft.",
      { suffix: "deleted-target" },
    );
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await expect(deletedEditor).toHaveCount(0);
    await expect
      .poll(() => currentBindings(apiClient, seedData.repositoryId))
      .toContainEqual({ key: "E2E_STALE_DELETED_RETRY", secret_id: alternateSecret.id });

    const unrelatedCurrent = await currentBindings(apiClient, seedData.repositoryId);
    await apiClient.updateRepository(seedData.repositoryId, {
      secret_bindings: [
        ...unrelatedCurrent,
        { key: "E2E_STALE_UNRELATED", secret_id: unrelatedSecret.id },
      ],
    });
    const mergeEditor = await openBindingEditor(
      page,
      seedData.repositoryId,
      "E2E_STALE_DELETED_RETRY",
      mobile,
    );
    await chooseBindingSecret(page, changedSecret.name, mobile);
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await expect(mergeEditor).toHaveCount(0);
    await expect
      .poll(() => currentBindings(apiClient, seedData.repositoryId))
      .toContainEqual({ key: "E2E_STALE_UNRELATED", secret_id: unrelatedSecret.id });
    await expect
      .poll(() => currentBindings(apiClient, seedData.repositoryId))
      .toContainEqual({ key: "E2E_STALE_DELETED_RETRY", secret_id: changedSecret.id });

    const lateEditor = await openBindingEditor(
      page,
      seedData.repositoryId,
      "E2E_STALE_DELETED_RETRY",
      mobile,
    );
    await chooseBindingSecret(page, alternateSecret.name, mobile);
    const repositoryRoute = new RegExp("/api/v1/repositories/" + seedData.repositoryId + "$");
    const returnLateConflict = async (route: Route) => {
      if (route.request().method() === "PATCH") {
        await route.fulfill({
          status: 409,
          contentType: "application/json",
          body: JSON.stringify({
            error_code: "repository_version_conflict",
            message: "The repository changed while the binding was being saved.",
          }),
        });
        return;
      }
      await route.continue();
    };
    await page.route(repositoryRoute, returnLateConflict);
    expectedPatchCount = pagePatchCount();
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await assertStaleAndReload(page, lateEditor, mobile);
    expect(pagePatchCount()).toBe(expectedPatchCount + 1);
    await captureEnvironmentSurface(
      page,
      surface,
      "A late repository version conflict preserves the draft and latest unrelated binding, then exposes reload before retry.",
      { suffix: "late-version-conflict" },
    );
    await page.unroute(repositoryRoute, returnLateConflict);
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await expect(lateEditor).toHaveCount(0);
    await expect
      .poll(() => currentBindings(apiClient, seedData.repositoryId))
      .toContainEqual({ key: "E2E_STALE_DELETED_RETRY", secret_id: alternateSecret.id });
    await expect
      .poll(() => currentBindings(apiClient, seedData.repositoryId))
      .toContainEqual({ key: "E2E_STALE_UNRELATED", secret_id: unrelatedSecret.id });
    await captureEnvironmentSurface(
      page,
      surface,
      "After review and retry, the intended binding is saved and unrelated concurrent work remains intact.",
      { suffix: "resolved" },
    );
    await expect(panel).toBeVisible();
  } finally {
    await cleanupEnvironmentTask(apiClient, seedData, fixture);
  }
}

/** A created secret remains available when the binding write fails; retry changes only the binding. */
export async function runPartialBindingJourney(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  mobile: boolean,
): Promise<void> {
  const surface: EnvironmentSurfaceKey = mobile ? "phone/partial" : "desktop/partial";
  let fixture: EnvironmentFixture | undefined;
  let failBindingWrite = true;
  let bindingWrites = 0;
  let secretCreates = 0;
  try {
    fixture = await seedEnvironmentTask(
      apiClient,
      seedData,
      (mobile ? "Phone" : "Desktop") + " partial binding",
    );
    const preview = await routeEnvironmentPreview(page);
    page.on("request", (request) => {
      if (request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/secrets") {
        secretCreates += 1;
      }
    });
    await openTaskSession(page, fixture.taskId);
    const panel = mobile
      ? await openPhoneEnvironmentPanel(page)
      : await openDesktopEnvironmentPanel(page);
    const opener = panel.getByTestId("env-binding-add-" + seedData.repositoryId);
    await clickOrTap(opener, mobile);
    const bindingKey = "E2E_PARTIAL_BINDING";
    await page.getByTestId("env-binding-key").fill(bindingKey);
    await clickOrTap(page.getByTestId("env-binding-create-secret"), mobile);
    const secretEditor = page.getByTestId("env-secret-editor");
    await expect(secretEditor).toBeVisible();
    expectBindingPreviewRequest(
      preview.requests(),
      seedData.repositoryId,
      bindingKey,
      PREVIEW_SECRET_PLACEHOLDER,
    );
    const secretName = "Environment partial binding secret";
    await page.getByTestId("env-secret-name").fill(secretName);
    await page.getByTestId("env-secret-value").fill("synthetic-partial-binding-value");

    const secretCreated = page.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname === "/api/v1/secrets" &&
        response.status() === 201,
    );
    const sharedOwnerChoice = page.getByRole("radio", { name: "Shared", exact: true });
    if (await sharedOwnerChoice.count()) {
      await clickOrTap(sharedOwnerChoice, mobile);
      await clickOrTap(page.getByTestId("env-secret-save"), mobile);
      await expect(page.getByRole("alert")).toBeVisible();
      await clickOrTap(page.getByTestId("env-secret-save"), mobile);
    } else {
      await clickOrTap(page.getByTestId("env-secret-save"), mobile);
    }
    const createdSecret = (await (await secretCreated).json()) as { id: string; name: string };
    expect(createdSecret.name).toBe(secretName);
    await expect(page.getByTestId("env-binding-editor")).toBeVisible();
    expect(await repositoryBindingKeys(apiClient, seedData.repositoryId)).not.toContain(bindingKey);

    const repositoryRoute = new RegExp("/api/v1/repositories/" + seedData.repositoryId + "$");
    const failPatch = async (route: Route) => {
      if (route.request().method() === "PATCH" && failBindingWrite) {
        bindingWrites += 1;
        await route.fulfill({
          status: 500,
          contentType: "application/json",
          body: JSON.stringify({
            error_code: "internal_error",
            message: "temporary write failure",
          }),
        });
        return;
      }
      await route.continue();
    };
    await page.route(repositoryRoute, failPatch);
    const previewCount = preview.requestCount();
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    const retryBinding = page.getByTestId("env-binding-partial-retry");
    await expect(retryBinding).toBeVisible();
    await expect.poll(() => preview.requestCount()).toBeGreaterThan(previewCount);
    expectBindingPreviewRequest(
      preview.requests(),
      seedData.repositoryId,
      bindingKey,
      createdSecret.id,
    );
    await expect(page.getByTestId("env-binding-save")).toHaveText("Retry binding");
    await expect(page.getByTestId("env-binding-create-secret")).toHaveCount(0);
    const listedSecrets = await apiClient.listSecrets({
      scope: "workspace",
      workspaceId: seedData.workspaceId,
    });
    expect(listedSecrets.filter((secret) => secret.name === secretName)).toHaveLength(1);
    expect(await repositoryBindingKeys(apiClient, seedData.repositoryId)).not.toContain(bindingKey);
    await captureEnvironmentSurface(
      page,
      surface,
      "Secret creation succeeded once, the binding request failed, and the editor retains the secret for a binding-only retry.",
      { suffix: "binding-failed" },
    );

    failBindingWrite = false;
    await page.unroute(repositoryRoute, failPatch);
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await expect(page.getByTestId("env-binding-editor")).toHaveCount(0);
    await expect
      .poll(() => currentBindings(apiClient, seedData.repositoryId))
      .toContainEqual({ key: bindingKey, secret_id: createdSecret.id });
    expect(bindingWrites).toBe(1);
    expect(secretCreates).toBe(1);
    const reloadedSecrets = await apiClient.listSecrets({
      scope: "workspace",
      workspaceId: seedData.workspaceId,
    });
    expect(reloadedSecrets.filter((secret) => secret.name === secretName)).toHaveLength(1);
    await expect(
      panel.getByTestId("env-binding-" + seedData.repositoryId + "-" + bindingKey),
    ).toBeVisible();
    await captureEnvironmentSurface(
      page,
      surface,
      "Retry writes the existing secret reference once without creating another secret, and the panel shows the completed binding.",
      { suffix: "binding-retried" },
    );
  } finally {
    await cleanupEnvironmentTask(apiClient, seedData, fixture);
  }
}

/** Displays launch dispositions, blocks a save when preview fails, and accepts only a reviewed retry. */
export async function runSelectionBindingJourney(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  mobile: boolean,
): Promise<void> {
  const surface: EnvironmentSurfaceKey = mobile ? "phone/conflict" : "desktop/conflict";
  let fixture: Awaited<ReturnType<typeof seedEnvironmentSelectionFixture>> | undefined;
  try {
    fixture = await seedEnvironmentSelectionFixture(
      apiClient,
      seedData,
      (mobile ? "Phone" : "Desktop") + " selection review",
    );
    const preview = await routeEnvironmentPreview(page);
    const dispositions = [
      {
        key: "E2E_SELECTION_REPOSITORY",
        origin: { kind: "repository" as const, name: fixture.repositoryName },
        disposition: "selected" as const,
      },
      {
        key: "ANTHROPIC_API_KEY",
        origin: { kind: "agent_profile" as const },
        disposition: "excluded" as const,
      },
      {
        key: "E2E_SELECTION_EXECUTOR",
        origin: { kind: "executor_profile" as const },
        disposition: "overridden" as const,
      },
      {
        key: "E2E_SELECTION_CONFLICT",
        origin: { kind: "repository" as const, name: fixture.repositoryName },
        disposition: "conflicting" as const,
      },
      {
        key: "E2E_SELECTION_CONFLICT",
        origin: { kind: "agent_profile" as const },
        disposition: "conflicting" as const,
      },
      {
        key: "E2E_SELECTION_CONFLICT",
        origin: { kind: "executor_profile" as const },
        disposition: "conflicting" as const,
      },
    ];
    const conflicts = [
      {
        key: "E2E_SELECTION_CONFLICT",
        origins: [
          { kind: "repository" as const, name: fixture.repositoryName },
          { kind: "agent_profile" as const },
          { kind: "executor_profile" as const },
        ],
      },
    ];
    preview.setSources(dispositions, conflicts);
    await page.reload();
    await openTaskSession(page, fixture.environment.taskId);
    const panel = mobile
      ? await openPhoneEnvironmentPanel(page)
      : await openDesktopEnvironmentPanel(page);
    await expect(
      panel.getByTestId(
        "env-disposition-repository-" + seedData.repositoryId + "-E2E_SELECTION_REPOSITORY",
      ),
    ).toHaveText("Selected");
    await expect(panel.getByTestId("env-disposition-agent_profile-ANTHROPIC_API_KEY")).toHaveText(
      "Excluded",
    );
    await expect(
      panel.getByTestId("env-disposition-executor_profile-E2E_SELECTION_EXECUTOR"),
    ).toHaveText("Overridden");
    await expect(
      panel.getByTestId(
        "env-disposition-repository-" + seedData.repositoryId + "-E2E_SELECTION_CONFLICT",
      ),
    ).toHaveText("Conflicting");
    await expect(
      panel.getByTestId("env-disposition-agent_profile-E2E_SELECTION_CONFLICT"),
    ).toHaveText("Conflicting");
    await captureEnvironmentSurface(
      page,
      surface,
      "Synthetic preview metadata displays selected, provider-excluded, overridden, and conflicting source dispositions without exposing secret values.",
      { suffix: "launch-dispositions" },
    );

    const patches = observeRepositoryPatches(page, seedData.repositoryId);
    await openBindingEditor(page, seedData.repositoryId, "E2E_SELECTION_CONFLICT", mobile);
    await chooseBindingSecret(page, fixture.environment.secretName, mobile);
    preview.setUnavailable();
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await expect(page.getByTestId("env-binding-preview-unavailable")).toBeVisible();
    expect(patches()).toBe(0);
    await expect
      .poll(() => repositoryBindingKeys(apiClient, seedData.repositoryId))
      .toContain("E2E_SELECTION_CONFLICT");
    await captureEnvironmentSurface(
      page,
      surface,
      "When the preview action fails, the editor states that checking is unavailable and has not submitted a repository mutation.",
      { suffix: "preview-unavailable" },
    );

    preview.setSources(dispositions, conflicts);
    await clickOrTap(page.getByTestId("env-binding-preview-retry"), mobile);
    await expect(page.getByTestId("env-binding-preview-unavailable")).toHaveCount(0);
    const reviewedConflict = page.getByTestId("env-binding-conflict");
    await expect(reviewedConflict).toBeVisible();
    const previewSources = reviewedConflict.getByTestId("env-binding-preview-source");
    await expect(previewSources).toHaveCount(3);
    await expect(reviewedConflict).toContainText("Conflicting");
    await captureEnvironmentSurface(
      page,
      surface,
      "Retry returns the three conflicting origins for the same draft key and requires the user to review before save.",
      { suffix: "conflict-review" },
    );
    if (mobile) {
      await previewSources.nth(2).scrollIntoViewIfNeeded();
      await expect(previewSources.nth(2)).toBeInViewport();
      await expect(page.getByTestId("env-binding-save")).toBeInViewport();
      await captureEnvironmentSurface(
        page,
        surface,
        "On the phone, scrolling the review brings the third conflict origin into view while Save remains visible.",
        { suffix: "conflict-review-details" },
      );
    }
    await clickOrTap(page.getByTestId("env-binding-save"), mobile);
    await expect(page.getByTestId("env-binding-editor")).toHaveCount(0);
    await expect
      .poll(() => currentBindings(apiClient, seedData.repositoryId))
      .toContainEqual({
        key: "E2E_SELECTION_CONFLICT",
        secret_id: fixture.environment.secretId,
      });
    expect(preview.requestCount()).toBeGreaterThanOrEqual(3);
    expect(patches()).toBe(1);
    await captureEnvironmentSurface(
      page,
      surface,
      "After reviewing the successful retry, the binding is saved and selected/excluded/overridden source statuses remain visible.",
      { suffix: "reviewed-save" },
    );
  } finally {
    await cleanupEnvironmentSelectionFixture(apiClient, seedData, fixture);
  }
}
