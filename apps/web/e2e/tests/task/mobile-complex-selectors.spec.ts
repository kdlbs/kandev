import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { expandDisplaySettingsGroup } from "../../helpers/display-settings";
import { openPhoneList } from "./mobile-list-helpers";
import { seedAndOpenChat } from "../chat/session-configuration-feedback-helpers";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";

useRegularMode();

/*
 * Selector route inventory:
 * - WorkflowSelectorRow, mobile task creation: workflow selector popover below.
 * - MobileMixedRepositoryChips: repository management sheet below.
 * - TouchExecutorProfileSelector: creation form; TaskCreatePrioritySelect: Options drawer.
 * - MobileListResultFiltersDrawer and GroupPicker: List filters and view editor below.
 * - MobileDisplaySelects: board sort below.
 * - EmbeddedModeOptions: session mode inside the model picker below.
 * - Model and agent pickers: mobile-model-selector.spec.ts and
 *   mobile-create-task-agent-compatibility.spec.ts.
 * - Sidebar grouping drag and adjacent task actions:
 *   mobile-sidebar-views.spec.ts (task row settings and trailing actions).
 */

const TOUCH_FRACTIONS = [0.08, 0.34, 0.66, 0.94];
const MOUSE_FRACTIONS = [0.18, 0.9];

async function clickAt(trigger: Locator, fraction: number, pointer: "touch" | "mouse") {
  const bounds = await trigger.boundingBox();
  if (!bounds) throw new Error("Selector trigger is not positioned");
  const position = { x: bounds.width * fraction, y: bounds.height / 2 };
  if (pointer === "touch") await trigger.tap({ position });
  else await trigger.click({ position });
}

async function exerciseSelectorMatrix(
  page: Page,
  trigger: Locator,
  surface: Locator,
  close: () => Promise<void> = () => page.keyboard.press("Escape"),
) {
  await expect(trigger).toBeVisible();
  await trigger.scrollIntoViewIfNeeded();
  const initialText = (await trigger.innerText()).trim();
  const initialLabel = await trigger.getAttribute("aria-label");
  for (const [pointer, fractions] of [
    ["touch", TOUCH_FRACTIONS],
    ["mouse", MOUSE_FRACTIONS],
  ] as const) {
    for (const fraction of fractions) {
      await clickAt(trigger, fraction, pointer);
      await expect(trigger).toHaveAttribute("aria-expanded", "true");
      await expect(surface).toBeVisible();
      await expect(surface).toHaveCount(1);
      await close();
      await expect(surface).toBeHidden();
      await expect(trigger).toHaveAttribute("aria-expanded", "false");
      if (initialLabel !== null) await expect(trigger).toHaveAttribute("aria-label", initialLabel);
      else expect((await trigger.innerText()).trim()).toBe(initialText);
    }
  }
}

async function exerciseSelectMatrix(page: Page, trigger: Locator) {
  await exerciseSelectorMatrix(page, trigger, page.getByRole("listbox"));
}

test.describe("Mobile complex selector activation", () => {
  test.describe.configure({ timeout: 90_000 });

  test("task creation selectors open once from the full trigger and preserve the draft", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await apiClient.createWorkflow(seedData.workspaceId, "Selector audit workflow", "simple");
    await testPage.setViewportSize({ width: 390, height: 844 });
    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await mobile.mobileFab.tap();

    const dialog = testPage.getByTestId("create-task-dialog");
    await expect(dialog).toBeVisible();
    const title = dialog.getByTestId("task-title-input");
    const description = dialog.getByTestId("task-description-input");
    await title.fill("Keep selector draft stable");
    await description.fill("Exercise each compound mobile creation selector.");

    const workflow = dialog.getByTestId("workflow-selector-trigger");
    await workflow.tap();
    const workflowPicker = testPage.getByTestId("workflow-selector-popover");
    await expect(workflowPicker).toBeVisible();
    await prCapture.screenshot("phone-workflow-picker", {
      caption: "Workflow choices open from the full-width phone task control.",
    });
    await testPage.keyboard.press("Escape");
    await exerciseSelectorMatrix(testPage, workflow, workflowPicker);

    const repositories = dialog.getByTestId("mobile-repository-manager");
    await repositories.tap();
    await expect(testPage.getByTestId("mobile-repository-management")).toBeVisible();
    await prCapture.screenshot("phone-repository-picker", {
      caption: "Repository choices open in the phone management sheet.",
    });
    await testPage.getByTestId("mobile-repository-done").tap();
    await exerciseSelectorMatrix(
      testPage,
      repositories,
      testPage.getByTestId("mobile-repository-management"),
      async () => {
        await testPage.getByTestId("mobile-repository-done").tap();
      },
    );

    await dialog.getByRole("button", { name: "Options", exact: true }).tap();
    const options = testPage.getByTestId("task-create-mobile-options");
    await expect(options).toBeVisible();
    await prCapture.screenshot("phone-create-options", {
      caption: "Phone task creation keeps its options in a full-height drawer.",
    });

    const priority = options.getByTestId("task-create-priority-select");
    await priority.tap();
    await expect(testPage.getByRole("listbox")).toBeVisible();
    await prCapture.screenshot("phone-create-priority", {
      caption: "Priority options stay in one picker inside task creation Options.",
    });
    await testPage.keyboard.press("Escape");
    await exerciseSelectMatrix(testPage, priority);
    await priority.tap();
    await testPage.getByTestId("task-create-priority-option-high").tap();
    await expect(priority).toContainText("High");
    await options.getByRole("button", { name: "Done", exact: true }).tap();

    const executor = dialog.getByTestId("executor-profile-selector");
    await executor.tap();
    await expect(testPage.getByTestId("executor-profile-selector-dropdown")).toBeVisible();
    await prCapture.screenshot("phone-executor-picker", {
      caption: "Executor profiles open in their dedicated phone drawer.",
    });
    await testPage.keyboard.press("Escape");
    await exerciseSelectorMatrix(
      testPage,
      executor,
      testPage.getByTestId("executor-profile-selector-dropdown"),
    );

    await expect(dialog).toBeVisible();
    await expect(title).toHaveValue("Keep selector draft stable");
    await expect(description).toContainText("Exercise each compound mobile creation selector.");
  });

  test("List filters, saved-view grouping, and board sort keep one open picker", async ({
    testPage,
    prCapture,
  }) => {
    const mobile = new MobileKanbanPage(testPage);
    await mobile.goto();
    await mobile.viewOptionsButton.tap();
    const card = testPage.getByTestId("mobile-home-menu-card");
    await expandDisplaySettingsGroup(testPage, "sort", "mobile");
    const boardSort = card.getByTestId("mobile-board-sort");
    await boardSort.tap();
    await expect(testPage.getByRole("listbox")).toBeVisible();
    await prCapture.screenshot("phone-board-sort", {
      caption: "Board sorting opens from its full-width phone control.",
    });
    await testPage.keyboard.press("Escape");
    await exerciseSelectMatrix(testPage, boardSort);

    await openPhoneList(testPage);
    await testPage.getByTestId("mobile-list-search-toggle").tap();
    await testPage.getByTestId("mobile-list-result-filters").tap();
    const resultFilters = testPage.getByTestId("mobile-list-result-filters-drawer");
    await expect(resultFilters).toBeVisible();
    await prCapture.screenshot("phone-list-filters", {
      caption: "List filters keep workflow, repository and state choices inside the drawer.",
    });
    for (const testId of [
      "mobile-list-filter-state",
      "mobile-list-filter-workflow",
      "mobile-list-filter-repository",
    ]) {
      await exerciseSelectMatrix(testPage, resultFilters.getByTestId(testId));
    }
    await resultFilters.getByTestId("mobile-list-filters-apply").tap();
    await expect(resultFilters).toBeHidden();

    await testPage.getByTestId("mobile-topbar-page-context").tap();
    const editor = testPage.getByTestId("mobile-list-view-editor");
    await editor.getByTestId("sidebar-group-settings-toggle").tap();
    const group = editor.getByTestId("group-key-select");
    await group.tap();
    await expect(testPage.getByRole("listbox")).toBeVisible();
    await prCapture.screenshot("phone-view-group", {
      caption: "Saved-view grouping stays inside the phone view editor.",
    });
    await testPage.keyboard.press("Escape");
    await exerciseSelectMatrix(testPage, group);
    await group.tap();
    await testPage.getByRole("option", { name: "Workflow step", exact: true }).tap();
    await editor.getByTestId("view-discard-button").tap();
    await expect(editor.getByTestId("mobile-list-view-draft-footer")).toHaveCount(0);
  });

  test("session setup mode picker responds across its trigger with a narrow mouse", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    await seedAndOpenChat(testPage, apiClient, seedData, "Mobile selector inventory session");
    const toolbar = testPage.getByTestId("mobile-chat-toolbar-left-actions");
    await expect(toolbar.getByTestId("session-mode-selector")).toHaveCount(0);
    const model = toolbar.getByTestId("model-config-trigger");
    await model.tap();

    const sheet = testPage.getByTestId("model-config-sheet-scroll");
    const mode = sheet.getByTestId("session-mode-selector");
    const planOption = sheet.getByTestId("session-mode-option-plan-mock");
    await expect(mode).toBeVisible();
    await mode.tap();
    await expect(planOption).toBeVisible();
    await prCapture.screenshot("phone-session-mode", {
      caption: "The session mode picker appears within the phone model configuration.",
    });
    await mode.tap();
    for (const [pointer, fractions] of [
      ["touch", TOUCH_FRACTIONS],
      ["mouse", MOUSE_FRACTIONS],
    ] as const) {
      for (const fraction of fractions) {
        await clickAt(mode, fraction, pointer);
        await expect(mode).toHaveAttribute("aria-expanded", "true");
        await expect(planOption).toBeVisible();
        await expect(planOption).toHaveCount(1);
        await clickAt(mode, 0.5, pointer);
        await expect(mode).toHaveAttribute("aria-expanded", "false");
        await expect(planOption).toBeHidden();
      }
    }
  });
});
