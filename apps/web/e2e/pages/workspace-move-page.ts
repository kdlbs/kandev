import { expect, type Locator, type Page } from "@playwright/test";
import { waitForFiniteAnimations } from "../helpers/animations";

/** The app-level form that moves one task to another workspace. */
export class WorkspaceMovePage {
  readonly form: Locator;
  readonly desktopDialog: Locator;
  readonly phoneDrawer: Locator;
  readonly outcome: Locator;
  readonly submitButton: Locator;

  constructor(
    readonly page: Page,
    readonly mobile = false,
  ) {
    this.form = page.getByTestId("workspace-move-form");
    this.desktopDialog = page.getByTestId("workspace-move-dialog");
    this.phoneDrawer = page.getByTestId("workspace-move-drawer");
    this.outcome = page.getByTestId("workspace-move-outcome");
    this.submitButton = page.getByTestId("workspace-move-submit");
  }

  async choose(workspaceId: string, workflowId: string, stepId: string) {
    await this.select("workspace-move-workspace", workspaceId);
    await this.select("workspace-move-workflow", workflowId);
    await this.select("workspace-move-step", stepId);
  }

  async chooseWorkspace(workspaceId: string) {
    await this.select("workspace-move-workspace", workspaceId);
  }

  async chooseStep(stepId: string) {
    await this.select("workspace-move-step", stepId);
  }

  /** Asserts that a step whose saved settings differ is offered but not selectable. */
  async expectStepDisabled(stepId: string) {
    const trigger = this.form.getByTestId("workspace-move-step");
    await this.open(trigger);
    await expect(this.option(stepId)).toHaveAttribute("aria-disabled", "true");
    await this.page.keyboard.press("Escape");
    await expect(trigger).toHaveAttribute("aria-expanded", "false");
  }

  async submit() {
    await expect(this.submitButton).toBeEnabled();
    await this.press(this.submitButton);
  }

  async press(target: Locator) {
    if (this.mobile) await target.tap();
    else await target.click();
  }

  private option(value: string): Locator {
    return this.page.locator(`[role="option"][data-value="${value}"]`);
  }

  private async open(trigger: Locator) {
    await expect(trigger).toBeEnabled();
    if (this.mobile) {
      // The portal is outside the drawer. Wait for the previous selector's
      // exit animation and focus cleanup before tapping the next trigger.
      await expect(
        this.page.locator('[data-slot="popover-content"][data-state="closed"]'),
      ).toHaveCount(0);
      await waitForFiniteAnimations(this.phoneDrawer);
    }
    if ((await trigger.getAttribute("aria-expanded")) !== "true") await this.press(trigger);
    await expect(trigger).toHaveAttribute("aria-expanded", "true");
  }

  private async select(testId: string, value: string) {
    const trigger = this.form.getByTestId(testId);
    // A selector that settles to one selectable option pre-selects it, possibly
    // while this choice is in flight, and the shared Combobox clears a value when
    // its selected option is chosen again. Confirm the final selection and retry.
    for (let attempt = 0; attempt < 3; attempt++) {
      await this.open(trigger);
      const option = this.option(value);
      const optionText = (await option.innerText()).trim();
      if (optionText === (await trigger.innerText()).trim()) {
        await this.page.keyboard.press("Escape");
        await expect(trigger).toHaveAttribute("aria-expanded", "false");
        return;
      }
      await this.press(option);
      await expect(option).toBeHidden();
      if ((await trigger.innerText()).trim() === optionText) return;
    }
    throw new Error(`could not select ${value} in ${testId}`);
  }
}
