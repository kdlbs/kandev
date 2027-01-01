import { expect, test } from "../../fixtures/test-base";
import { promptEditorText, replacePromptEditor } from "../../helpers/settings-prompt-editor";

test.describe("Settings dialogs", () => {
  test("opens the utility form in the shared scrolling dialog shell", async ({
    testPage,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 1440, height: 640 });
    await testPage.goto("/settings/utility-agents");
    await expect(
      testPage.getByRole("heading", { name: "Utility Agents", exact: true }),
    ).toBeVisible({ timeout: 15_000 });

    const add = testPage.getByRole("button", { name: "Add", exact: true });
    await add.click();
    const dialog = testPage.getByTestId("settings-dialog-content");
    await expect(dialog).toBeVisible();
    await expect(testPage.getByLabel("Name")).toBeFocused();
    await testPage.keyboard.press("Tab");
    await expect(testPage.getByLabel("Description")).toBeFocused();

    const dialogBounds = await dialog.boundingBox();
    const nameBounds = await testPage.getByLabel("Name").boundingBox();
    const profileBounds = await dialog.getByTestId("utility-profile-picker-custom").boundingBox();
    expect(dialogBounds).not.toBeNull();
    expect(nameBounds).not.toBeNull();
    expect(profileBounds).not.toBeNull();
    expect(dialogBounds!.width).toBeCloseTo(512, 0);
    expect(Math.abs(nameBounds!.height - profileBounds!.height)).toBeLessThanOrEqual(1);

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
    await prCapture.screenshot("settings-dialog-shell-desktop", {
      caption: "Utility agent fields scroll inside the dialog while its footer remains fixed.",
    });

    await testPage.keyboard.press("Escape");
    await expect(dialog).not.toBeVisible();
    await expect(add).toBeFocused();

    await add.click();
    await expect(dialog).toBeVisible();
    await expect(dialog.getByLabel("Name")).toBeFocused();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).not.toBeVisible();
    await expect(add).toBeFocused();
  });

  test("retains form values through field and operation failures before creating", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { agents } = await apiClient.listAgents();
    const profile = agents
      .flatMap((agent) => agent.profiles ?? [])
      .find((candidate) => candidate.id === seedData.agentProfileId);
    if (!profile) throw new Error(`seed profile ${seedData.agentProfileId} was not found`);

    let requestCount = 0;
    let submittedBody: Record<string, unknown> | undefined;
    await testPage.route("**/api/v1/utility/agents", async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      requestCount += 1;
      submittedBody = route.request().postDataJSON() as Record<string, unknown>;
      const responses = [
        { status: 409, body: { error: "conflict" } },
        { status: 500, body: { error: "The create service is unavailable." } },
        { status: 201, body: { id: "utility-e2e" } },
      ];
      const response = responses[requestCount - 1];
      await route.fulfill({
        status: response.status,
        contentType: "application/json",
        body: JSON.stringify(response.body),
      });
    });

    await testPage.goto("/settings/utility-agents");
    await expect(
      testPage.getByRole("heading", { name: "Utility Agents", exact: true }),
    ).toBeVisible({ timeout: 15_000 });
    const add = testPage.getByRole("button", { name: "Add", exact: true });
    await add.click();
    const dialog = testPage.getByTestId("settings-dialog-content");
    await expect(dialog).toBeVisible();
    await dialog.getByLabel("Name").fill("review helper");
    await dialog.getByLabel("Description").fill("Reviews changes");
    await dialog.getByTestId("utility-profile-picker-custom").click();
    const listbox = testPage.getByRole("listbox");
    await testPage.getByPlaceholder("Search agent profiles...").fill(profile.agentDisplayName);
    await listbox
      .getByRole("option")
      .filter({ hasText: `${profile.agentDisplayName} • ${profile.name}` })
      .click();
    const promptEditor = dialog.getByTestId("utility-agent-prompt-editor");
    await replacePromptEditor(testPage, promptEditor, "Review the changes.");

    const submit = dialog.getByRole("button", { name: "Create Agent" });
    await submit.click();
    await expect(dialog.getByText("A utility agent with this name already exists.")).toBeVisible();
    await expect(dialog.getByLabel("Name")).toHaveAttribute("aria-invalid", "true");
    await expect(dialog.getByLabel("Name")).toHaveValue("review helper");
    expect(requestCount).toBe(1);

    await dialog.getByLabel("Name").fill("review helper v2");
    await expect(dialog.getByText("A utility agent with this name already exists.")).toHaveCount(0);
    await submit.click();
    await expect(dialog.getByText("The create service is unavailable.")).toBeVisible();
    await expect(dialog.getByLabel("Name")).toHaveValue("review helper v2");
    await expect(dialog.getByLabel("Description")).toHaveValue("Reviews changes");
    await expect(promptEditorText(promptEditor)).toContainText("Review the changes.");
    expect(requestCount).toBe(2);

    await submit.click();
    await expect(dialog).not.toBeVisible();
    await expect(add).toBeFocused();
    expect(requestCount).toBe(3);
    expect(submittedBody).toMatchObject({
      name: "review helper v2",
      description: "Reviews changes",
      prompt: "Review the changes.",
      agent_profile_id: seedData.agentProfileId,
      profile_binding_state: "explicit",
    });
  });
});
