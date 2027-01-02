import { expect, test } from "../../fixtures/test-base";
import { promptEditorText, replacePromptEditor } from "../../helpers/settings-prompt-editor";
import { setComposerKeyboardOverlay } from "../../helpers/composer-visual-viewport";

test.describe("Mobile settings dialogs", () => {
  test("keeps the utility form in a scrollable sheet with fixed actions and operation error", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const { agents } = await apiClient.listAgents();
    const profile = agents
      .flatMap((agent) => agent.profiles ?? [])
      .find((candidate) => candidate.id === seedData.agentProfileId);
    if (!profile) throw new Error(`seed profile ${seedData.agentProfileId} was not found`);

    await testPage.setViewportSize({ width: 390, height: 640 });
    let requestCount = 0;
    await testPage.route("**/api/v1/utility/agents", (route) => {
      if (route.request().method() !== "POST") return route.continue();
      requestCount += 1;
      return route.fulfill({
        status: requestCount === 1 ? 500 : 201,
        contentType: "application/json",
        body: JSON.stringify(
          requestCount === 1
            ? { error: "The create service is unavailable." }
            : { id: "utility-mobile-e2e" },
        ),
      });
    });
    await testPage.goto("/settings/utility-agents");
    await expect(
      testPage.getByRole("heading", { name: "Utility Agents", exact: true }),
    ).toBeVisible({ timeout: 15_000 });
    const add = testPage.getByRole("button", { name: "Add", exact: true });
    await add.tap();

    const dialog = testPage.getByTestId("settings-dialog-content");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByLabel("Name")).toBeFocused();
    await dialog.evaluate(async (element) => {
      await Promise.all(element.getAnimations().map((animation) => animation.finished));
    });
    const [dialogBounds, footerBounds, viewportHeight] = await Promise.all([
      dialog.boundingBox(),
      dialog.getByTestId("settings-dialog-footer").boundingBox(),
      testPage.evaluate(() => window.innerHeight),
    ]);
    expect(dialogBounds).not.toBeNull();
    expect(footerBounds).not.toBeNull();
    expect(dialogBounds!.y).toBeGreaterThanOrEqual(0);
    expect(dialogBounds!.height).toBeLessThanOrEqual(viewportHeight);
    expect(dialogBounds!.y + dialogBounds!.height).toBeLessThanOrEqual(viewportHeight);
    expect(footerBounds!.y + footerBounds!.height).toBeLessThanOrEqual(viewportHeight);

    const body = dialog.getByTestId("settings-dialog-body");
    const footer = dialog.getByTestId("settings-dialog-footer");
    await expect
      .poll(() => body.evaluate((element) => element.scrollHeight > element.clientHeight))
      .toBe(true);
    const footerBefore = await footer.boundingBox();
    await body.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
    });
    await expect.poll(() => body.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
    expect(await footer.boundingBox()).toEqual(footerBefore);

    await setComposerKeyboardOverlay(testPage, 300);
    await expect
      .poll(async () => {
        const footerBox = await footer.boundingBox();
        return testPage.evaluate(
          ({ footerBottom }) => {
            const viewport = window.visualViewport!;
            return footerBottom <= viewport.offsetTop + viewport.height;
          },
          { footerBottom: footerBox ? footerBox.y + footerBox.height : Number.POSITIVE_INFINITY },
        );
      })
      .toBe(true);
    await setComposerKeyboardOverlay(testPage, 0);

    await dialog.getByLabel("Name").fill("mobile helper");
    await dialog.getByLabel("Description").fill("Reviews changes");
    await dialog.getByTestId("utility-profile-picker-custom").tap();
    const listbox = testPage.getByRole("listbox");
    await testPage.getByPlaceholder("Search agent profiles...").fill(profile.agentDisplayName);
    await listbox
      .getByRole("option")
      .filter({ hasText: `${profile.agentDisplayName} • ${profile.name}` })
      .tap();
    const promptEditor = dialog.getByTestId("utility-agent-prompt-editor");
    await replacePromptEditor(testPage, promptEditor, "Review the changes.", { touch: true });
    await dialog.getByRole("button", { name: "Create Agent" }).tap();

    const operationError = dialog.getByRole("alert");
    await expect(operationError).toContainText("Failed to create agent");
    await expect(operationError).toContainText("The create service is unavailable.");
    await expect(dialog.getByLabel("Name")).toHaveValue("mobile helper");
    await expect(dialog.getByLabel("Description")).toHaveValue("Reviews changes");
    await expect(promptEditorText(promptEditor)).toContainText("Review the changes.");
    const errorBounds = await operationError.boundingBox();
    const footerAfterError = await footer.boundingBox();
    expect(errorBounds).not.toBeNull();
    expect(footerAfterError).not.toBeNull();
    expect(errorBounds!.y + errorBounds!.height).toBeLessThanOrEqual(footerAfterError!.y);

    const [cancelBounds, submitBounds] = await Promise.all([
      footer.getByRole("button", { name: "Cancel" }).boundingBox(),
      footer.getByRole("button", { name: "Create Agent" }).boundingBox(),
    ]);
    expect(cancelBounds).not.toBeNull();
    expect(submitBounds).not.toBeNull();
    expect(cancelBounds!.height).toBeGreaterThanOrEqual(44);
    expect(submitBounds!.height).toBeGreaterThanOrEqual(44);
    expect(Math.abs(cancelBounds!.width - submitBounds!.width)).toBeLessThanOrEqual(1);

    await prCapture.screenshot("settings-dialog-error-phone", {
      caption:
        "The utility form keeps its draft while the operation error stays above fixed actions.",
    });

    await dialog.getByRole("button", { name: "Create Agent" }).tap();
    await expect(dialog).not.toBeVisible();
    await expect(add).toBeFocused();

    await add.tap();
    await expect(dialog.getByLabel("Name")).toBeFocused();
    await dialog.getByRole("button", { name: "Cancel" }).tap();
    await expect(dialog).not.toBeVisible();
    await expect(add).toBeFocused();

    await add.tap();
    await expect(dialog.getByLabel("Name")).toBeFocused();
    await testPage.keyboard.press("Escape");
    await expect(dialog).not.toBeVisible();
    await expect(add).toBeFocused();
  });
});
