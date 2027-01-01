import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";

// Saved-prompt transfer: the Settings > Prompts toolbar exports the full
// document (or one prompt from its row) and imports a kandev_prompts YAML.
// Downloads go through a temporary anchor, so Playwright's "download" event
// is the correct signal, the same pattern automations-export.spec.ts uses.

const EXPORT_ROUTE = "**/api/v1/prompts/export";

function promptRow(page: import("@playwright/test").Page, name: string) {
  return page.locator(`[data-testid="prompt-list-item"][data-prompt-name="${name}"]`);
}

test.describe("Prompts settings transfer", () => {
  test.afterEach(async ({ apiClient }) => {
    const { prompts } = await apiClient.listPrompts();
    for (const prompt of prompts) {
      if (!prompt.builtin) {
        await apiClient.deletePrompt(prompt.id).catch(() => undefined);
      }
    }
  });

  test("Export all opens the dialog with the backend document and downloads prompts.yaml", async ({
    testPage,
    apiClient,
    backend,
  }) => {
    test.setTimeout(60_000);
    await apiClient.createPrompt("transfer-export-source", "Export me verbatim.");

    await testPage.goto("/settings/prompts");
    await expect(promptRow(testPage, "transfer-export-source")).toBeVisible();

    const exportResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "GET" && response.url().includes("/api/v1/prompts/export"),
    );
    await testPage.getByTestId("prompt-export-all-button").click();
    await exportResponse;
    const dialog = testPage.getByRole("dialog", { name: "Export prompts" });
    await expect(dialog).toBeVisible();
    const document = dialog.getByRole("textbox");
    await expect(document).toHaveValue(/type: kandev_prompts/);
    await expect(document).toHaveValue(/transfer-export-source/);

    const downloadPromise = testPage.waitForEvent("download");
    await dialog.getByRole("button", { name: "Download" }).click();
    const download = await downloadPromise;
    expect(download.suggestedFilename()).toBe("prompts.yaml");

    const savedPath = path.join(backend.tmpDir, `prompts-export-${Date.now()}.yaml`);
    await download.saveAs(savedPath);
    expect(fs.readFileSync(savedPath, "utf8")).toContain("transfer-export-source");
  });

  test("the row Export button downloads a single-prompt document", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(60_000);
    await apiClient.createPrompt("transfer-row-source", "Row export content.");

    await testPage.goto("/settings/prompts");
    const row = promptRow(testPage, "transfer-row-source");
    await expect(row).toBeVisible();

    // The single-prompt export lives under /api/v1/prompts/<id>/export.
    const exportResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "GET" &&
        /\/api\/v1\/prompts\/[^/]+\/export$/.test(response.url()),
    );
    await row.getByTestId("prompt-export-button").click();
    await exportResponse;
    const dialog = testPage.getByRole("dialog", { name: "Export prompt" });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("textbox")).toHaveValue(/name: transfer-row-source/);

    const downloadPromise = testPage.waitForEvent("download");
    await dialog.getByRole("button", { name: "Download" }).click();
    const download = await downloadPromise;
    expect(download.suggestedFilename()).toBe("prompts.yaml");
  });

  test("an export failure toasts the reason and opens no dialog", async ({ testPage }) => {
    test.setTimeout(60_000);
    await testPage.route(EXPORT_ROUTE, async (route) => {
      await route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({ error: "simulated export failure" }),
      });
    });

    await testPage.goto("/settings/prompts");
    const exportResponse = testPage.waitForResponse((response) =>
      response.url().includes("/api/v1/prompts/export"),
    );
    await testPage.getByTestId("prompt-export-all-button").click();
    await exportResponse;

    const toast = testPage
      .getByTestId("toast-message")
      .filter({ hasText: /simulated export failure/ });
    await expect(toast).toBeVisible();
    await expect(testPage.getByRole("dialog", { name: "Export prompts" })).toHaveCount(0);
  });

  test("import creates new prompts, skips existing names, and refreshes without a reload", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(60_000);
    await apiClient.createPrompt("transfer-existing", "Already saved.");

    await testPage.goto("/settings/prompts");
    await expect(promptRow(testPage, "transfer-existing")).toBeVisible();

    await testPage.getByTestId("prompt-import-button").click();
    const dialog = testPage.getByRole("dialog", { name: "Import prompts" });
    await expect(dialog).toBeVisible();
    const paste = dialog.getByLabel("Or paste YAML");
    await expect(dialog.getByRole("button", { name: "Import" })).toBeDisabled();
    await paste.fill(
      [
        "version: 1",
        "type: kandev_prompts",
        "prompts:",
        "  - name: transfer-fresh",
        "    content: Imported from another instance.",
        "  - name: transfer-existing",
        "    content: Ignored duplicate.",
        "",
      ].join("\n"),
    );
    const importResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" && response.url().includes("/api/v1/prompts/import"),
    );
    await dialog.getByRole("button", { name: "Import" }).click();
    await importResponse;

    const toast = testPage
      .getByTestId("toast-message")
      .filter({ hasText: /Created: transfer-fresh/ });
    await expect(toast).toBeVisible();
    await expect(toast).toContainText(/Skipped \(already exist\): transfer-existing/);
    await expect(dialog).toBeHidden();

    // The refreshed list shows the new prompt without a page reload.
    await expect(promptRow(testPage, "transfer-fresh")).toBeVisible();
    const { prompts } = await apiClient.listPrompts();
    expect(prompts.some((prompt) => prompt.name === "transfer-fresh")).toBe(true);
    expect(prompts.find((prompt) => prompt.name === "transfer-existing")?.content).toBe(
      "Already saved.",
    );

    // A reload proves the imported prompt survives the initial list
    // hydration, not only the live refresh.
    await testPage.reload();
    await expect(promptRow(testPage, "transfer-fresh")).toBeVisible();
    await expect(promptRow(testPage, "transfer-existing")).toBeVisible();
  });

  test("an uploaded YAML file fills the paste field and imports", async ({ testPage, backend }) => {
    test.setTimeout(60_000);
    const documentPath = path.join(backend.tmpDir, `prompts-upload-${Date.now()}.yaml`);
    fs.writeFileSync(
      documentPath,
      [
        "version: 1",
        "type: kandev_prompts",
        "prompts:",
        "  - name: transfer-uploaded",
        "    content: Uploaded through the file picker.",
        "",
      ].join("\n"),
      "utf8",
    );

    await testPage.goto("/settings/prompts");
    await testPage.getByTestId("prompt-import-button").click();
    const dialog = testPage.getByRole("dialog", { name: "Import prompts" });
    await expect(dialog).toBeVisible();

    await dialog.getByLabel("Upload YAML file").setInputFiles(documentPath);
    const paste = dialog.getByLabel("Or paste YAML");
    await expect(paste).toHaveValue(/transfer-uploaded/);
    const importResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" && response.url().includes("/api/v1/prompts/import"),
    );
    await dialog.getByRole("button", { name: "Import" }).click();
    await importResponse;

    await expect(
      testPage.getByTestId("toast-message").filter({ hasText: /Created: transfer-uploaded/ }),
    ).toBeVisible();
    await expect(promptRow(testPage, "transfer-uploaded")).toBeVisible();
  });

  test("a rejected import keeps the dialog and its YAML and toasts the backend reason", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(60_000);
    await testPage.goto("/settings/prompts");

    await testPage.getByTestId("prompt-import-button").click();
    const dialog = testPage.getByRole("dialog", { name: "Import prompts" });
    await expect(dialog).toBeVisible();
    const rejectedDocument = [
      "version: 1",
      "type: kandev_workflows",
      "prompts:",
      "  - name: never-created",
      "    content: Should not be created.",
      "",
    ].join("\n");
    await dialog.getByLabel("Or paste YAML").fill(rejectedDocument);
    const importResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" && response.url().includes("/api/v1/prompts/import"),
    );
    await dialog.getByRole("button", { name: "Import" }).click();
    await importResponse;

    const toast = testPage
      .getByTestId("toast-message")
      .filter({ hasText: /unsupported export type/ });
    await expect(toast).toBeVisible();
    // The dialog stays open with the YAML intact so the user can fix it.
    await expect(dialog).toBeVisible();
    await expect(dialog.getByLabel("Or paste YAML")).toHaveValue(/kandev_workflows/);
    const { prompts } = await apiClient.listPrompts();
    expect(prompts.some((prompt) => prompt.name === "never-created")).toBe(false);
  });

  test("transfer controls stay disabled while a create draft is open", async ({ testPage }) => {
    test.setTimeout(60_000);
    await testPage.goto("/settings/prompts");
    const exportAll = testPage.getByTestId("prompt-export-all-button");
    const importButton = testPage.getByTestId("prompt-import-button");
    await expect(exportAll).toBeEnabled();
    await expect(importButton).toBeEnabled();

    await testPage.getByTestId("prompt-create-button").click();
    await expect(testPage.getByTestId("prompt-create-form")).toBeVisible();
    await expect(exportAll).toBeDisabled();
    await expect(importButton).toBeDisabled();

    await testPage
      .getByTestId("prompt-create-form")
      .getByRole("button", { name: "Cancel" })
      .click();
    await expect(testPage.getByTestId("prompt-create-form")).toHaveCount(0);
    await expect(exportAll).toBeEnabled();
    await expect(importButton).toBeEnabled();
  });
});
