import { type Locator, type Page, expect } from "@playwright/test";

type StepProfileSessionLifecycle = {
  startPolicy: "reuse" | "new";
  endPolicy: "complete" | "park";
};

export type WorkflowListViewPreference = "compact" | "detailed";

export const WORKFLOW_LIST_VIEW_STORAGE_KEY = "kandev:workflows:settingsListView:v1";

/** Seeds the Workflows list view for this page unless a choice is already stored. */
export async function seedWorkflowListView(
  page: Page,
  view: WorkflowListViewPreference,
): Promise<void> {
  await page.addInitScript(
    ([key, value]) => {
      if (window.localStorage.getItem(key) === null) window.localStorage.setItem(key, value);
    },
    [WORKFLOW_LIST_VIEW_STORAGE_KEY, view] as const,
  );
}

export class WorkflowSettingsPage {
  readonly page: Page;
  readonly addWorkflowButton: Locator;
  readonly workflowActionsMenu: Locator;
  readonly createDialog: Locator;
  readonly workflowNameInput: Locator;
  readonly confirmCreateButton: Locator;
  readonly floatingSave: Locator;
  readonly cycleGuardDialog: Locator;

  constructor(page: Page) {
    this.page = page;
    this.addWorkflowButton = page.getByTestId("add-workflow-button");
    this.workflowActionsMenu = page.getByTestId("workflow-actions-menu-trigger");
    this.createDialog = page.getByTestId("create-workflow-dialog");
    this.workflowNameInput = page.getByTestId("workflow-name-input");
    this.confirmCreateButton = page.getByTestId("confirm-create-workflow");
    this.floatingSave = page.getByTestId("settings-floating-save");
    this.cycleGuardDialog = page.getByTestId("workflow-cycle-guard-dialog");
  }

  /**
   * Opens the workflows settings route. Legacy specs edit card fields directly,
   * so the Detailed list view is seeded unless the browser already stored a
   * view choice; pass `listView: null` to exercise the product default.
   */
  async goto(
    workspaceId: string,
    { listView = "detailed" }: { listView?: WorkflowListViewPreference | null } = {},
  ) {
    if (listView) await seedWorkflowListView(this.page, listView);
    await this.page.goto(`/settings/workspaces/${workspaceId}/workflows`);
    // Wait for a client-rendered element to confirm hydration is complete
    // (networkidle is unreliable with persistent WebSocket connections)
    await expect(this.addWorkflowButton).toBeVisible();
  }

  /** Returns the card container for a workflow by matching text in the card's name input. */
  workflowCard(workflowId: string): Locator {
    return this.page.getByTestId(`workflow-card-${workflowId}`);
  }

  /** Find a workflow card by the name shown in its input field using its current value. */
  async findWorkflowCard(
    name: string,
    { waitForName = false }: { waitForName?: boolean } = {},
  ): Promise<Locator> {
    const cards = this.page.locator('[data-testid^="workflow-card-"]');
    let matchingTestId: string | null = null;
    const findMatchingTestId = async (): Promise<string | null> => {
      try {
        const testIds = await cards.evaluateAll((elements) =>
          elements
            .map((element) => element.getAttribute("data-testid"))
            .filter((testId): testId is string => Boolean(testId)),
        );
        for (const testId of testIds) {
          const input = this.page.getByTestId(testId).locator("input").first();
          if ((await input.inputValue({ timeout: 500 }).catch(() => null)) === name) {
            return testId;
          }
        }
      } catch {
        // The import handler refreshes this route. A navigation can destroy
        // the evaluation context between the card query and input read; the
        // next poll observes the freshly hydrated page.
      }
      return null;
    };
    if (waitForName) {
      await expect
        .poll(
          async () => {
            matchingTestId = await findMatchingTestId();
            return matchingTestId !== null;
          },
          { timeout: 5_000 },
        )
        .toBe(true);
    } else {
      await expect(cards.first()).toBeVisible();
      matchingTestId = await findMatchingTestId();
    }

    return matchingTestId
      ? this.page.getByTestId(matchingTestId)
      : this.page.getByTestId(`workflow-card-not-found-${name}`);
  }

  /** The pipeline step nodes within a specific workflow card. */
  stepNodes(card: Locator): Locator {
    return card.locator('[data-slot="alert-dialog-trigger"], .group.relative').filter({
      has: this.page.locator(".rounded-full"),
    });
  }

  /** Find a step node by its name text within a card. */
  stepNodeByName(card: Locator, stepName: string): Locator {
    return card.locator(".group.relative").filter({ hasText: stepName });
  }

  completeTaskOnEnterCheckbox(card: Locator, stepId: string): Locator {
    return card.getByTestId(`${stepId}-complete-task-on-enter-checkbox`);
  }

  completeTaskOnEnterHelp(card: Locator, stepId: string): Locator {
    return card.getByTestId(`${stepId}-complete-task-on-enter-help`);
  }

  async reorderStep(card: Locator, fromName: string, toName: string): Promise<void> {
    const source = this.stepNodeByName(card, fromName).locator("button").first();
    const target = this.stepNodeByName(card, toName);
    const sourceBox = await source.boundingBox();
    const targetBox = await target.boundingBox();
    if (!sourceBox || !targetBox) throw new Error(`Cannot drag ${fromName} to ${toName}`);
    const sourcePoint = {
      x: sourceBox.x + sourceBox.width / 2,
      y: sourceBox.y + sourceBox.height / 2,
    };
    const targetPoint = {
      x: targetBox.x + targetBox.width / 2,
      y: targetBox.y + targetBox.height / 2,
    };
    await this.page.mouse.move(sourcePoint.x, sourcePoint.y);
    await this.page.mouse.down();
    await this.page.mouse.move(sourcePoint.x + 12, sourcePoint.y, { steps: 2 });
    await this.page.mouse.move(targetPoint.x, targetPoint.y, { steps: 8 });
    await this.page.mouse.up();
  }

  /** A replay-cycle diagnostic rendered inside a workflow card or guard dialog. */
  cycleDiagnostic(container: Locator, autoStartStepId: string): Locator {
    return container.getByTestId(`workflow-cycle-diagnostic-${autoStartStepId}`);
  }

  /** Select a step and return its configuration panel. */
  async selectStep(card: Locator, stepName: string, touch = false): Promise<Locator> {
    const node = this.stepNodeByName(card, stepName);
    const nodeTestId = await node.getAttribute("data-testid");
    if (!nodeTestId?.startsWith("workflow-step-node-")) {
      throw new Error(`Cannot identify workflow step ${stepName}`);
    }
    const panel = card.getByTestId(
      `workflow-step-panel-${nodeTestId.slice("workflow-step-node-".length)}`,
    );
    if (!(await panel.isVisible().catch(() => false))) await this.activate(node, touch);
    await expect(panel).toBeVisible();
    return panel;
  }

  workflowTasksLink(workflowId: string): Locator {
    return this.page.getByTestId(`workflow-view-tasks-${workflowId}`);
  }

  async openWorkflowActions(touch = false): Promise<void> {
    await this.activate(this.workflowActionsMenu, touch);
    await expect(this.page.getByRole("menuitem", { name: "Import", exact: true })).toBeVisible();
  }

  async openImportAction(touch = false): Promise<void> {
    await this.openWorkflowActions(touch);
    await this.activate(this.page.getByRole("menuitem", { name: "Import", exact: true }), touch);
  }

  async openExportAllAction(touch = false): Promise<void> {
    await this.openWorkflowActions(touch);
    await this.activate(
      this.page.getByRole("menuitem", { name: "Export All", exact: true }),
      touch,
    );
  }

  /** Rename the selected step through its inline title editor. */
  async renameStep(card: Locator, stepName: string, nextName: string, touch = false) {
    const panel = await this.selectStep(card, stepName, touch);
    await this.activate(panel.getByTestId("workflow-step-rename"), touch);
    const input = panel.getByPlaceholder("Step name");
    await expect(input).toBeFocused();
    await input.fill(nextName);
    await input.press("Enter");
    await expect(panel.getByText(nextName, { exact: true })).toBeVisible();
    await expect(panel.getByTestId("workflow-step-rename")).toBeFocused();
  }

  /** Expand the requested Step settings section while preserving the other collapsed sections. */
  async openStepSettingsGroup(
    card: Locator,
    stepName: string,
    groupName: string,
    touch = false,
  ): Promise<Locator> {
    const panel = await this.selectStep(card, stepName, touch);
    const settings = panel.getByTestId("workflow-step-settings");
    const settingsToggle = settings.getByRole("button", { name: /^Step settings/ });
    await settingsToggle.evaluate((element) =>
      element.scrollIntoView({ block: "center", inline: "nearest" }),
    );
    if ((await settingsToggle.getAttribute("aria-expanded")) !== "true") {
      await this.activate(settingsToggle, touch);
      if ((await settingsToggle.getAttribute("aria-expanded")) !== "true") {
        await settingsToggle.click();
      }
    }
    await expect(settingsToggle).toHaveAttribute("aria-expanded", "true");
    const groupToggle = settings.getByRole("button", { name: groupName, exact: false });
    await expect(groupToggle).toBeVisible();
    await groupToggle.evaluate((element) =>
      element.scrollIntoView({ block: "center", inline: "nearest" }),
    );
    if ((await groupToggle.getAttribute("aria-expanded")) !== "true") {
      await this.activate(groupToggle, touch);
      if ((await groupToggle.getAttribute("aria-expanded")) !== "true") {
        await groupToggle.click();
      }
    }
    await expect(groupToggle).toHaveAttribute("aria-expanded", "true");
    return panel;
  }

  /** Toggle auto-start for a step through the visible configuration panel. */
  async setAutoStart(card: Locator, stepName: string, enabled: boolean, touch = false) {
    const panel = await this.selectStep(card, stepName, touch);
    const control = panel.getByRole("combobox", { name: "Start mode" });
    const expected = enabled ? "automatically" : "manually";
    if ((await control.textContent())?.trim() !== expected) {
      await this.activate(control, touch);
      await this.activate(this.page.getByRole("option", { name: expected, exact: true }), touch);
    }
    await expect(control).toContainText(expected);
  }

  async addEventRule(panel: Locator, event: string, touch = false) {
    await this.activate(panel.getByTestId("workflow-step-add-rule"), touch);
    await this.activate(this.page.getByRole("option", { name: event, exact: true }), touch);
    return panel.getByRole("combobox", { name: `Destination for ${event}` });
  }

  /** Set the On Turn Complete transition in a step's configuration panel. */
  async setTurnCompleteTransition(
    card: Locator,
    stepName: string,
    destination: "next step" | "previous step",
    touch = false,
  ) {
    const panel = await this.selectStep(card, stepName, touch);
    await this.activate(panel.getByRole("combobox", { name: "Turn-complete destination" }), touch);
    await this.activate(this.page.getByRole("option", { name: destination, exact: true }), touch);
  }

  /** Toggle the cancellation policy beneath a configured turn-complete transition. */
  async setCancelCompletionPolicy(
    card: Locator,
    stepName: string,
    enabled: boolean,
    touch = false,
  ) {
    const panel = await this.openStepSettingsGroup(card, stepName, "Step behavior", touch);
    const checkbox = panel.getByRole("checkbox", {
      name: "Run completion actions when a turn is cancelled",
    });
    if ((await checkbox.isChecked()) !== enabled) {
      const target = touch ? panel.getByTestId(/-cancel-completion-label$/) : checkbox;
      await this.activate(target, touch);
    }
    if (enabled) await expect(checkbox).toBeChecked();
    else await expect(checkbox).not.toBeChecked();
    return checkbox;
  }

  /** The add-step (+) button within a workflow card. */
  addStepButton(card: Locator): Locator {
    return card.getByTestId("add-step-button");
  }

  /** Submit the route-level action without waiting for a possible guard dialog. */
  async submitSaveChanges(touch = false): Promise<void> {
    await expect(this.floatingSave).toBeVisible();
    await this.activate(this.floatingSave.getByRole("button", { name: /save changes/i }), touch);
  }

  /** Save every dirty workflow contributor through the route-level action. */
  async saveChanges(touch = false): Promise<void> {
    await this.submitSaveChanges(touch);
    // The coordinator reports `saved` only after every contributor's save
    // promise has settled. Waiting for that state avoids treating the
    // contributor-id diagnostic attribute as a completion signal while a
    // slow save is still in flight.
    await expect(this.floatingSave).toHaveAttribute("data-status", "saved", { timeout: 30_000 });
  }

  /** The delete workflow button within a card. */
  deleteWorkflowButton(card: Locator): Locator {
    return card.getByTestId("delete-workflow-button");
  }

  /** The duplicate workflow button within a card. */
  duplicateWorkflowButton(card: Locator): Locator {
    return card.getByTestId("duplicate-workflow-button");
  }

  /** Duplicate a saved workflow through its visible card action. */
  async duplicateWorkflow(card: Locator, touch = false): Promise<void> {
    await this.activate(this.duplicateWorkflowButton(card), touch);
  }

  /** The step delete confirmation dialog. */
  get stepDeleteDialog(): Locator {
    return this.page.getByRole("dialog").filter({
      has: this.page.getByRole("heading", { name: "Delete step", exact: true }),
    });
  }

  /** Returns the ordered names of all workflow cards on the page. */
  async getWorkflowOrder(): Promise<string[]> {
    const cards = this.page.locator('[data-testid^="workflow-card-"]');
    const count = await cards.count();
    const names: string[] = [];
    for (let i = 0; i < count; i++) {
      const input = cards.nth(i).locator("input").first();
      names.push(await input.inputValue());
    }
    return names;
  }

  /** The collapsed summary row (compact list view) for a workflow. */
  compactRow(workflowId: string): Locator {
    return this.page.getByTestId(`workflow-compact-row-${workflowId}`);
  }

  /** The Compact/Detailed list view control. */
  listViewOption(view: WorkflowListViewPreference): Locator {
    return this.page.getByTestId(`workflow-list-view-${view}`);
  }

  /** Rendered edges of the sync status card, its separator, and the workflow list. */
  async syncSectionAndListEdges(): Promise<{
    card: { left: number; right: number; top: number };
    separator: { left: number; right: number; bottom: number };
    list: { left: number; right: number };
    dividerTop: number;
    toggleTop: number;
  }> {
    return this.page.getByTestId("workflow-sync-section").evaluate((sync) => {
      const card = sync.firstElementChild;
      const separator = sync.lastElementChild;
      const list = document.querySelector('[data-testid="workflow-order-list"]');
      const toggle = document.querySelector('[data-testid="workflow-list-view-toggle"]');
      const content = sync.closest('[data-settings-group-content="true"]');
      if (!card || !separator || !list || !toggle || !content) {
        throw new Error("workflows section layout not found");
      }
      const c = card.getBoundingClientRect();
      const sep = separator.getBoundingClientRect();
      const l = list.getBoundingClientRect();
      return {
        card: { left: c.left, right: c.right, top: c.top },
        separator: { left: sep.left, right: sep.right, bottom: sep.bottom },
        list: { left: l.left, right: l.right },
        dividerTop: content.getBoundingClientRect().top,
        toggleTop: toggle.getBoundingClientRect().top,
      };
    });
  }

  /** Vertical gap between the Workflows section divider and the list view control. */
  async listViewToggleGapBelowDivider(): Promise<number> {
    return this.page.getByTestId("workflow-list-view-toggle").evaluate((toggle) => {
      const content = toggle.closest('[data-settings-group-content="true"]');
      if (!content) throw new Error("workflows section content not found");
      return toggle.getBoundingClientRect().top - content.getBoundingClientRect().top;
    });
  }

  /** The drag handle for a specific workflow card. */
  dragHandle(workflowId: string): Locator {
    return this.page.getByTestId(`workflow-drag-handle-${workflowId}`);
  }

  /** Open the "Add Workflow" dialog and create a workflow. */
  async createWorkflow(name: string, templateName?: string, touch = false) {
    await this.activate(this.addWorkflowButton, touch);
    await expect(this.createDialog).toBeVisible();

    if (name) {
      if (touch) await this.workflowNameInput.tap();
      await this.workflowNameInput.fill(name);
    }

    if (templateName === "Custom") {
      await this.activate(this.createDialog.locator('label[for="custom"]'), touch);
    } else if (templateName) {
      await this.activate(
        this.createDialog.getByRole("radio", { name: templateName, exact: false }),
        touch,
      );
    }

    await this.activate(this.confirmCreateButton, touch);
    await expect(this.createDialog).not.toBeVisible();
  }

  /** The workflow-level agent profile select trigger within a workflow card. */
  workflowAgentProfileSelect(card: Locator): Locator {
    return card.getByTestId("workflow-agent-profile-select");
  }

  /** The step agent profile and session policy selector in a workflow card. */
  stepAgentProfileSelect(card: Locator): Locator {
    return card.getByTestId("step-agent-profile-select");
  }

  /** The nested session lifecycle entry in the selected step's profile selector. */
  stepProfileSessionLifecycleSelect(): Locator {
    // DrawerContent is portalled outside the workflow card on mobile. The
    // settings page has one open step selector at a time, so the suffix is
    // enough to address its nested navigation surface in either layout.
    return this.page.locator('[data-testid$="-profile-session-lifecycle-select"]');
  }

  /** Set a step's independent session start and end behavior through its selector. */
  async setStepProfileSessionLifecycle(
    card: Locator,
    stepName: string,
    stepId: string,
    lifecycle: StepProfileSessionLifecycle,
    touch = false,
  ) {
    await this.selectStep(card, stepName, touch);
    await this.activate(this.stepAgentProfileSelect(card), touch);
    await this.activate(this.stepProfileSessionLifecycleSelect(), touch);
    await this.activate(
      this.page.getByTestId(`${stepId}-profile-session-start-${lifecycle.startPolicy}`),
      touch,
    );
    await this.activate(
      this.page.getByTestId(`${stepId}-profile-session-end-${lifecycle.endPolicy}`),
      touch,
    );
    await this.page.keyboard.press("Escape");
    await expect(this.stepAgentProfileSelect(card)).toHaveAttribute("aria-expanded", "false");
  }

  /** Hover over a step node to reveal the trash button, then click it. */
  async clickDeleteStepButton(card: Locator, stepName: string) {
    const node = this.stepNodeByName(card, stepName);
    await node.hover();
    await node
      .locator("button")
      .filter({ has: this.page.locator(".tabler-icon-trash") })
      .click();
  }

  private async activate(locator: Locator, touch: boolean) {
    if (touch) await locator.tap();
    else await locator.click();
  }
}
