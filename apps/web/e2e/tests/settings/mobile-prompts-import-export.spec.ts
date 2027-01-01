import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";

// Phone parity for saved-prompt transfer: the toolbar and row Export controls
// keep touch-sized targets without horizontal overflow, and the export and
// import flows complete from a phone the same way they do on desktop.

const PHONE_VIEWPORT = { width: 390, height: 844 };

function promptRow(page: import("@playwright/test").Page, name: string) {
  return page.locator(`[data-testid="prompt-list-item"][data-prompt-name="${name}"]`);
}

async function expectNoHorizontalOverflow(page: import("@playwright/test").Page) {
  const hasOverflow = await page.evaluate(
    () => document.documentElement.scrollWidth > window.innerWidth,
  );
  expect(hasOverflow).toBe(false);
}

test.use({ trace: "retain-on-failure" });

test.afterEach(async ({ apiClient }) => {
  const { prompts } = await apiClient.listPrompts();
  for (const prompt of prompts) {
    if (!prompt.builtin) {
      await apiClient.deletePrompt(prompt.id).catch(() => undefined);
    }
  }
});

test.describe("Prompts settings transfer on a phone", () => {
  test("toolbar and row Export controls are touch-sized and Export all downloads", async ({
    testPage,
    apiClient,
    backend,
  }) => {
    test.setTimeout(60_000);
    await testPage.setViewportSize(PHONE_VIEWPORT);
    await apiClient.createPrompt("phone-transfer-export", "Phone export content.");

    await testPage.goto("/settings/prompts");
    const row = promptRow(testPage, "phone-transfer-export");
    await expect(row).toBeVisible();

    const exportAll = testPage.getByTestId("prompt-export-all-button");
    const importButton = testPage.getByTestId("prompt-import-button");
    const createButton = testPage.getByTestId("prompt-create-button");
    const rowExport = row.getByTestId("prompt-export-button");
    const [exportAllBox, importBox, createBox, rowExportBox] = await Promise.all([
      exportAll.boundingBox(),
      importButton.boundingBox(),
      createButton.boundingBox(),
      rowExport.boundingBox(),
    ]);
    expect(exportAllBox).not.toBeNull();
    expect(importBox).not.toBeNull();
    expect(createBox).not.toBeNull();
    expect(rowExportBox).not.toBeNull();
    expect(exportAllBox!.height).toBeGreaterThanOrEqual(44);
    expect(importBox!.height).toBeGreaterThanOrEqual(44);
    expect(createBox!.height).toBeGreaterThanOrEqual(44);
    expect(rowExportBox!.height).toBeGreaterThanOrEqual(44);
    await expectNoHorizontalOverflow(testPage);

    const exportResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "GET" && response.url().includes("/api/v1/prompts/export"),
    );
    await exportAll.tap();
    await exportResponse;
    const dialog = testPage.getByRole("dialog", { name: "Export prompts" });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("textbox")).toHaveValue(/phone-transfer-export/);

    const downloadPromise = testPage.waitForEvent("download");
    await dialog.getByRole("button", { name: "Download" }).tap();
    const download = await downloadPromise;
    expect(download.suggestedFilename()).toBe("prompts.yaml");
    const savedPath = path.join(backend.tmpDir, `prompts-phone-export-${Date.now()}.yaml`);
    await download.saveAs(savedPath);
    expect(fs.readFileSync(savedPath, "utf8")).toContain("phone-transfer-export");

    // The dialog also renders a screen-reader-only "Close" affordance, so scope
    // the visible footer Close button to avoid a strict-mode match on both.
    await dialog
      .locator('[data-slot="dialog-footer"]')
      .getByRole("button", { name: "Close", exact: true })
      .tap();
    await expect(dialog).toBeHidden();
    await expectNoHorizontalOverflow(testPage);
  });

  test("import from a phone creates the prompt and refreshes the list", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(60_000);
    await testPage.setViewportSize(PHONE_VIEWPORT);
    await apiClient.createPrompt("phone-transfer-existing", "Already saved.");

    await testPage.goto("/settings/prompts");
    await expect(promptRow(testPage, "phone-transfer-existing")).toBeVisible();

    await testPage.getByTestId("prompt-import-button").tap();
    const dialog = testPage.getByRole("dialog", { name: "Import prompts" });
    await expect(dialog).toBeVisible();
    // The dialog zooms in on open; measure only after the entrance animation
    // settles so the bounding box reflects the resting touch-target size.
    await waitForFiniteAnimations(dialog);

    const importFooter = dialog.getByRole("button", { name: "Import", exact: true });
    await expect(importFooter).toBeDisabled();
    const footerBox = await importFooter.boundingBox();
    expect(footerBox).not.toBeNull();
    expect(footerBox!.height).toBeGreaterThanOrEqual(44);

    await dialog
      .getByLabel("Or paste YAML")
      .fill(
        [
          "version: 1",
          "type: kandev_prompts",
          "prompts:",
          "  - name: phone-transfer-new",
          "    content: Imported from a phone.",
          "  - name: phone-transfer-existing",
          "    content: Ignored duplicate.",
          "",
        ].join("\n"),
      );
    const importResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" && response.url().includes("/api/v1/prompts/import"),
    );
    await importFooter.tap();
    await importResponse;

    const toast = testPage
      .getByTestId("toast-message")
      .filter({ hasText: /Created: phone-transfer-new/ });
    await expect(toast).toBeVisible();
    await expect(toast).toContainText(/Skipped \(already exist\): phone-transfer-existing/);
    await expect(dialog).toBeHidden();

    await expect(promptRow(testPage, "phone-transfer-new")).toBeVisible();
    const { prompts } = await apiClient.listPrompts();
    expect(prompts.some((prompt) => prompt.name === "phone-transfer-new")).toBe(true);
    await expectNoHorizontalOverflow(testPage);
  });
});
