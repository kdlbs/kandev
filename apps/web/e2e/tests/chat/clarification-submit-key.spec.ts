import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { seedClarificationSession } from "../../helpers/clarification";
import { useRegularMode } from "../../helpers/regular-mode";

useRegularMode();

/** The key named in the custom answer row, such as "Ctrl+Enter" or "⌘+Enter". */
const submitHint = (answer: Locator) => answer.locator("xpath=..").locator("kbd");

test.describe("custom answer keys follow the chat submit setting", () => {
  test.describe.configure({ retries: 1, timeout: 120_000 });

  test("Cmd/Ctrl+Enter saves each answer and sends the form after the last one", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await apiClient.saveUserSettings({ chat_submit_key: "cmd_enter" });
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Submit key cmd_enter",
      { scenario: "clarification-multi" },
    );
    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });

    const database = session.clarificationInputForQuestion("db");
    await expect(submitHint(database)).toHaveText(/^(Ctrl|⌘)\+Enter$/);
    await database.click();
    await database.pressSequentially("CockroachDB");
    await database.press("Enter");
    await database.pressSequentially("three nodes");
    await expect(database).toHaveValue("CockroachDB\nthree nodes");
    await prCapture.screenshot("clarification-submit-key-cmd-enter", {
      caption: "Submit key Cmd/Ctrl+Enter: the hint names it and Enter adds a line",
    });

    await database.press("ControlOrMeta+Enter");
    await expect(session.clarificationGroupProgress()).toContainText("1 of 3 answered");
    const language = session.clarificationInputForQuestion("language");
    await language.fill("Elixir");
    await language.press("ControlOrMeta+Enter");
    const deploy = session.clarificationInputForQuestion("deploy");
    await deploy.fill("Nomad cluster");
    await deploy.press("ControlOrMeta+Enter");

    await expect(session.clarificationOverlay()).not.toBeVisible({ timeout: 30_000 });
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    for (const answer of ["CockroachDB", "three nodes", "Elixir", "Nomad cluster"]) {
      await expect(session.chat).toContainText(answer);
    }
  });

  test("a single question names Cmd/Ctrl+Enter on Send and keeps Enter as a newline", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await apiClient.saveUserSettings({ chat_submit_key: "cmd_enter" });
    const session = await seedClarificationSession(
      testPage,
      apiClient,
      seedData,
      "Submit key single question",
      { scenario: "clarification" },
    );
    await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });

    const input = session.clarificationInput();
    await input.click();
    await input.pressSequentially("first line");
    await input.press("Enter");
    await input.pressSequentially("second line");
    await expect(input).toHaveValue("first line\nsecond line");
    await expect(session.clarificationCustomSubmit()).toHaveText(/^Send(Ctrl|⌘)\+Enter$/);
    await prCapture.screenshot("clarification-submit-key-single", {
      caption: "A single question shows the same key inside Send",
    });

    await input.press("ControlOrMeta+Enter");
    await expect(session.idleInput()).toBeVisible({ timeout: 30_000 });
    await expect(session.chat).toContainText("second line");
  });

  test("Enter saves the answer and moves on when Enter is the submit key", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await apiClient.saveUserSettings({ chat_submit_key: "enter" });
    try {
      const session = await seedClarificationSession(
        testPage,
        apiClient,
        seedData,
        "Submit key enter",
        { scenario: "clarification-multi" },
      );
      await expect(session.clarificationOverlay()).toBeVisible({ timeout: 30_000 });

      const database = session.clarificationInputForQuestion("db");
      await expect(submitHint(database)).toHaveText("Enter");
      await database.click();
      await database.pressSequentially("CockroachDB");
      await database.press("Shift+Enter");
      await database.pressSequentially("three nodes");
      await expect(database).toHaveValue("CockroachDB\nthree nodes");
      await prCapture.screenshot("clarification-submit-key-enter", {
        caption: "Submit key Enter: the hint and the behavior stay as before",
      });

      await database.press("Enter");
      await expect(session.clarificationGroupProgress()).toContainText("1 of 3 answered");
      await expect(session.clarificationInputForQuestion("language")).toBeVisible();
      await expect(session.clarificationOverlay()).toBeVisible();
    } finally {
      await apiClient.saveUserSettings({ chat_submit_key: "cmd_enter" });
    }
  });
});
