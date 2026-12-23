import { expect, type Locator, type Page } from "@playwright/test";
import type { ApiClient } from "./api-client";
import { WorkflowSettingsPage } from "../pages/workflow-settings-page";

export type CaptureLayout = "desktop" | "phone";
export type CaptureShot = (name: string, caption: string) => Promise<void>;

type SeedIds = {
  reference: string;
  referenceBacklog: string;
  referenceProgress: string;
  referenceReview: string;
  referenceDone: string;
  untouched: string;
  rules: string;
  rulesDraft: string;
  closedConflict: string;
  closedConflictDraft: string;
  triggerConflict: string;
  triggerConflictDraft: string;
  mutable: string;
  mutableWork: string;
  mutableReview: string;
  mutableDone: string;
  readonlyName: string;
};

function stepBody(stepId: string, fields: Record<string, unknown>): Record<string, unknown> {
  return { id: stepId, ...fields };
}

async function putStep(apiClient: ApiClient, stepId: string, fields: Record<string, unknown>) {
  const response = await apiClient.rawRequest(
    "PUT",
    `/api/v1/workflow/steps/${stepId}`,
    stepBody(stepId, fields),
  );
  if (!response.ok) {
    throw new Error(
      `PUT workflow step ${stepId} failed (${response.status}): ${await response.text()}`,
    );
  }
}

async function activate(locator: Locator, touch: boolean) {
  if (touch) await locator.tap();
  else await locator.click();
}

async function seedApprovalWorkflow(
  apiClient: ApiClient,
  workspaceId: string,
  name: string,
  options: {
    policy?: Record<string, unknown> | null;
    extraEvents?: Record<string, unknown>;
    signal?: boolean;
  } = {},
) {
  const workflow = await apiClient.createWorkflow(workspaceId, name);
  const draft = await apiClient.createWorkflowStep(workflow.id, "Draft", 0, {
    is_start_step: true,
    allow_manual_move: true,
    auto_advance_requires_signal: options.signal === true,
    events: { on_turn_complete: [{ type: "move_to_next" }] },
  });
  const review = await apiClient.createWorkflowStep(workflow.id, "Review", 1, {
    allow_manual_move: true,
  });
  const done = await apiClient.createWorkflowStep(workflow.id, "Done", 2, {
    allow_manual_move: true,
  });
  await putStep(apiClient, draft.id, {
    events: {
      on_turn_complete: [{ type: "move_to_next" }],
      ...options.extraEvents,
    },
    completion_conditions: options.policy ?? null,
    auto_advance_requires_signal: options.signal === true,
    allow_manual_move: true,
    show_in_command_panel: true,
  });
  await putStep(apiClient, review.id, { color: "bg-yellow-500" });
  await putStep(apiClient, done.id, { color: "bg-green-500" });
  return { workflow, draft, review, done };
}

async function seedCaptureFixtures(
  apiClient: ApiClient,
  workspaceId: string,
  suffix: string,
): Promise<SeedIds> {
  const reference = await apiClient.createWorkflow(workspaceId, `Reference ${suffix}`);
  const referenceBacklog = await apiClient.createWorkflowStep(reference.id, "Backlog", 0, {
    allow_manual_move: true,
  });
  const referenceProgress = await apiClient.createWorkflowStep(reference.id, "In Progress", 1, {
    is_start_step: true,
    allow_manual_move: true,
  });
  const referenceReview = await apiClient.createWorkflowStep(reference.id, "Review", 2, {
    allow_manual_move: true,
  });
  const referenceDone = await apiClient.createWorkflowStep(reference.id, "Done", 3, {
    allow_manual_move: true,
  });
  await putStep(apiClient, referenceBacklog.id, { color: "bg-slate-500", pull_from_step_id: null });
  await putStep(apiClient, referenceProgress.id, {
    color: "bg-blue-500",
    prompt: "Implement the requested changes and run the relevant tests.",
    events: {
      on_enter: [{ type: "auto_start_agent" }],
      on_turn_complete: [{ type: "move_to_step", config: { step_id: referenceReview.id } }],
    },
    is_start_step: true,
    allow_manual_move: true,
    show_in_command_panel: true,
    wip_limit: 3,
    pull_from_step_id: referenceBacklog.id,
    completion_conditions: {
      version: 1,
      state: "ready",
      required_ci: true,
      resolved_threads: false,
      human_approval: false,
    },
    auto_advance_requires_signal: false,
    cancel_triggers_turn_complete: false,
  });
  await putStep(apiClient, referenceReview.id, { color: "bg-yellow-500" });
  await putStep(apiClient, referenceDone.id, { color: "bg-green-500" });

  const untouched = await apiClient.createWorkflow(workspaceId, `Untouched Default ${suffix}`);
  const untouchedManual = await apiClient.createWorkflowStep(untouched.id, "Manual Start", 0, {
    is_start_step: true,
    allow_manual_move: true,
  });
  await apiClient.createWorkflowStep(untouched.id, "Done", 1, { allow_manual_move: true });
  await putStep(apiClient, untouchedManual.id, {
    is_start_step: true,
    allow_manual_move: true,
    show_in_command_panel: true,
    completion_conditions: null,
    auto_advance_requires_signal: false,
  });

  const rules = await apiClient.createWorkflow(workspaceId, `Three Moves ${suffix}`);
  const rulesDraft = await apiClient.createWorkflowStep(rules.id, "Draft", 0, {
    is_start_step: true,
    allow_manual_move: true,
    auto_advance_requires_signal: true,
  });
  const rulesReview = await apiClient.createWorkflowStep(rules.id, "Review", 1, {
    allow_manual_move: true,
  });
  const rulesDone = await apiClient.createWorkflowStep(rules.id, "Done", 2, {
    allow_manual_move: true,
  });
  await putStep(apiClient, rulesDraft.id, {
    events: {
      on_turn_complete: [{ type: "move_to_step", config: { step_id: rulesReview.id } }],
      on_children_completed: [{ type: "move_to_step", config: { step_id: rulesReview.id } }],
      on_pr_merged: [{ type: "move_to_step", config: { step_id: rulesDone.id } }],
    },
    auto_advance_requires_signal: true,
    allow_manual_move: true,
    completion_conditions: null,
  });

  const closed = await seedApprovalWorkflow(apiClient, workspaceId, `Closed Conflict ${suffix}`, {
    policy: {
      version: 1,
      state: "ready",
      required_ci: true,
      resolved_threads: false,
      human_approval: false,
    },
  });
  const triggered = await seedApprovalWorkflow(
    apiClient,
    workspaceId,
    `Trigger Conflict ${suffix}`,
    {
      policy: {
        version: 1,
        state: "ready",
        required_ci: true,
        resolved_threads: false,
        human_approval: false,
      },
    },
  );
  const mutable = await seedApprovalWorkflow(apiClient, workspaceId, `Mutable ${suffix}`, {
    policy: null,
    signal: false,
  });

  const readonlyName = `Synced Reference ${suffix}`;
  const readonlyYaml = `version: 1
type: kandev_workflow
workflows:
  - name: ${JSON.stringify(readonlyName)}
    description: "synced from GitLab"
    steps:
      - name: Open
        position: 0
        color: bg-blue-500
        is_start_step: true
        allow_manual_move: true
        prompt: "Inspect the synced step without editing it."
      - name: Done
        position: 1
        color: bg-green-500
        allow_manual_move: true`;
  await apiClient.configureGitLab(workspaceId);
  await apiClient.rawRequest(
    "DELETE",
    `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(workspaceId)}`,
  );
  await apiClient.mockGitLabAddRepoFiles(workspaceId, "platform/kandev", "main", [
    { path: `.kandev/workflows/${suffix}.yaml`, content: readonlyYaml },
  ]);
  const configured = await apiClient.rawRequest(
    "POST",
    `/api/v1/workflow-sync/config?workspace_id=${encodeURIComponent(workspaceId)}`,
    {
      provider: "gitlab",
      project_path: "platform/kandev",
      branch: "main",
      path: ".kandev/workflows",
      interval_seconds: 300,
      poll_enabled: false,
    },
  );
  if (!configured.ok) {
    throw new Error(`configure workflow sync failed: ${await configured.text()}`);
  }
  const synced = await apiClient.rawRequest(
    "POST",
    `/api/v1/workflow-sync/sync?workspace_id=${encodeURIComponent(workspaceId)}`,
  );
  if (!synced.ok) {
    throw new Error(`sync read-only workflow failed: ${await synced.text()}`);
  }
  await expect
    .poll(
      async () => {
        const { workflows } = await apiClient.listWorkflows(workspaceId);
        return workflows.find((workflow) => workflow.name === readonlyName)?.id ?? "";
      },
      { timeout: 15_000, message: "waiting for synced read-only workflow" },
    )
    .not.toBe("");

  return {
    reference: reference.id,
    referenceBacklog: referenceBacklog.id,
    referenceProgress: referenceProgress.id,
    referenceReview: referenceReview.id,
    referenceDone: referenceDone.id,
    untouched: untouched.id,
    rules: rules.id,
    rulesDraft: rulesDraft.id,
    closedConflict: closed.workflow.id,
    closedConflictDraft: closed.draft.id,
    triggerConflict: triggered.workflow.id,
    triggerConflictDraft: triggered.draft.id,
    mutable: mutable.workflow.id,
    mutableWork: mutable.draft.id,
    mutableReview: mutable.review.id,
    mutableDone: mutable.done.id,
    readonlyName,
  };
}

async function openWorkflowStep(
  settings: WorkflowSettingsPage,
  workspaceId: string,
  workflowName: string,
  stepName: string,
  touch: boolean,
): Promise<{ card: Locator; panel: Locator; condition: Locator }> {
  await settings.goto(workspaceId);
  const card = await settings.findWorkflowCard(workflowName, { waitForName: true });
  await expect(card).toBeVisible();
  const panel = await settings.selectStep(card, stepName, touch);
  await expect(panel).toBeVisible();
  await expect(panel.locator(".monaco-editor").first()).toBeVisible();
  const condition = panel.getByTestId("workflow-step-completion-condition");
  await condition.scrollIntoViewIfNeeded();
  return { card, panel, condition };
}

async function openCompletionMenu(page: Page, condition: Locator, touch: boolean) {
  await activate(condition, touch);
  await expect(
    page.getByRole("menuitemradio", { name: "a PR is ready and checks pass" }),
  ).toBeVisible();
}

async function frameSetting(target: Locator) {
  await target.evaluate((element) =>
    element.scrollIntoView({ block: "center", inline: "nearest" }),
  );
  await expect(target).toBeInViewport({ ratio: 1 });
}

async function dismissMenu(page: Page) {
  await page.keyboard.press("Escape");
}

type CaptureGroupInput = {
  settings: WorkflowSettingsPage;
  workspaceId: string;
  workflowName: string;
  group: string;
  touch: boolean;
  shot: CaptureShot;
  name: string;
  caption: string;
  stepName?: string;
};

async function captureGroup(input: CaptureGroupInput) {
  const { settings, workspaceId, workflowName, group, touch, shot, name, caption } = input;
  const stepName = input.stepName ?? "In Progress";
  await settings.goto(workspaceId);
  const card = await settings.findWorkflowCard(workflowName, { waitForName: true });
  const panel = await settings.openStepSettingsGroup(card, stepName, group, touch);
  const toggle = panel.getByRole("button", { name: group, exact: false });
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await frameSetting(toggle);
  await shot(name, caption);
}

export async function captureWorkflowEditorAndSettingsSurfaces(input: {
  page: Page;
  apiClient: ApiClient;
  workspaceId: string;
  layout: CaptureLayout;
  shot: CaptureShot;
}) {
  const { page, apiClient, workspaceId, layout } = input;
  const touch = layout === "phone";
  const shot = input.shot;
  const settings = new WorkflowSettingsPage(page);
  const suffix = `${layout}-${Date.now()}`;
  const ids = await seedCaptureFixtures(apiClient, workspaceId, suffix);
  const names = {
    reference: `Reference ${suffix}`,
    untouched: `Untouched Default ${suffix}`,
    rules: `Three Moves ${suffix}`,
    closed: `Closed Conflict ${suffix}`,
    triggered: `Trigger Conflict ${suffix}`,
    mutable: `Mutable ${suffix}`,
    readonly: ids.readonlyName,
  };

  // Untouched default workflow with manual start and no policy.
  {
    const { condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.untouched,
      "Manual Start",
      touch,
    );
    await expect(condition).toContainText("the turn ends");
    await expect(settings.floatingSave).toBeHidden();
    await shot(
      `${layout}-default`,
      "Untouched default workflow selected step in its default state.",
    );
  }

  // Reference workflow overview (UI-01a) and completion presets (UI-01c).
  {
    const { panel, condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.reference,
      "In Progress",
      touch,
    );
    await expect(condition).toContainText("required checks pass");
    await panel.scrollIntoViewIfNeeded();
    await shot(`${layout}-overview`, "Reference workflow with the selected In Progress step.");
    await openCompletionMenu(page, condition, touch);
    await shot(`${layout}-completion`, "Completion phrase choices opened from the selected step.");
    await dismissMenu(page);
  }

  // Custom conditions (UI-01d), local draft only; reload discards it.
  {
    const { condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.reference,
      "In Progress",
      touch,
    );
    await openCompletionMenu(page, condition, touch);
    await activate(page.getByRole("menuitem", { name: "Custom conditions…" }), touch);
    const custom = page.getByTestId("workflow-completion-custom-conditions");
    await expect(custom).toBeVisible();
    await activate(custom.getByRole("combobox", { name: "PR state" }), touch);
    await activate(page.getByRole("option", { name: "PR is a draft" }), touch);
    await custom.getByRole("checkbox", { name: "review threads are resolved" }).click();
    await expect(custom).toContainText("PR is a draft");
    await shot(
      `${layout}-custom`,
      "Custom conditions mid-edit with draft PR and resolved threads.",
    );
  }

  // Expanded Step settings with all five groups visible.
  {
    const { panel } = await openWorkflowStep(
      settings,
      workspaceId,
      names.reference,
      "In Progress",
      touch,
    );
    const toggle = panel.getByTestId("workflow-step-settings").getByRole("button", {
      name: /^Step settings/,
    });
    await activate(toggle, touch);
    await expect(toggle).toHaveAttribute("aria-expanded", "true");
    await expect(panel.getByRole("button", { name: "Agent & conversation" })).toBeVisible();
    await expect(panel.getByRole("button", { name: "Completion & cancellation" })).toBeVisible();
    await expect(panel.getByRole("button", { name: "Capacity & queue" })).toBeVisible();
    await expect(panel.getByRole("button", { name: "Board & access" })).toBeVisible();
    await expect(panel.getByRole("button", { name: "Hold & archive" })).toBeVisible();
    await frameSetting(panel.getByTestId("workflow-step-settings"));
    await shot(`${layout}-expanded`, "Expanded Step settings showing the five settings groups.");
  }

  // Unrelated manual step with no PR policy.
  {
    const { condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.untouched,
      "Manual Start",
      touch,
    );
    await expect(condition).toContainText("the turn ends");
    await expect(condition).toBeDisabled();
    await shot(`${layout}-unrelated`, "Unrelated manual step with no PR completion policy.");
  }

  // Saved completion rule with independent reload readback.
  {
    const { condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.mutable,
      "Draft",
      touch,
    );
    await expect(condition).toContainText("the turn ends");
    await openCompletionMenu(page, condition, touch);
    await activate(
      page.getByRole("menuitemradio", { name: "a PR is ready and checks pass" }),
      touch,
    );
    await expect(condition).toContainText("required checks pass");
    await settings.saveChanges(touch);
    await settings.goto(workspaceId);
    const reloadedCard = await settings.findWorkflowCard(names.mutable, { waitForName: true });
    const reloadedPanel = await settings.selectStep(reloadedCard, "Draft", touch);
    await expect(reloadedPanel.getByTestId("workflow-step-completion-condition")).toContainText(
      "required checks pass",
    );
    const steps = (await apiClient.listWorkflowSteps(ids.mutable)).steps;
    expect(steps.find((step) => step.id === ids.mutableWork)?.completion_conditions).toMatchObject({
      state: "ready",
      required_ci: true,
    });
    await expect(reloadedPanel.locator(".monaco-editor").first()).toBeVisible();
    await frameSetting(reloadedPanel.getByTestId("workflow-step-completion-condition"));
    await shot(`${layout}-saved`, "Saved completion rule after reload and API readback.");
  }

  // Reset clears the PR policy while keeping the local sentence.
  {
    const { condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.mutable,
      "Draft",
      touch,
    );
    await openCompletionMenu(page, condition, touch);
    await activate(page.getByRole("menuitem", { name: "Custom conditions…" }), touch);
    const custom = page.getByTestId("workflow-completion-custom-conditions");
    await expect(custom).toBeVisible();
    await activate(custom.getByRole("button", { name: "Reset", exact: true }), touch);
    await expect(condition).toContainText("the turn ends");
    await shot(`${layout}-reset`, "Reset removes only the PR policy and restores the local label.");
    await captureSetting(
      condition,
      "reset",
      "Workflow settings card after resetting the PR policy locally.",
    );
  }

  // Conflict from an incompatible closed-PR move (UI-01k), local unsaved draft.
  {
    const { panel, condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.closed,
      "Draft",
      touch,
    );
    await expect(condition).toContainText("required checks pass");
    await activate(page.getByTestId("workflow-step-add-rule"), touch);
    await activate(page.getByRole("option", { name: "A PR is closed" }), touch);
    const conflict = panel.getByTestId("workflow-step-rule-conflict");
    await expect(conflict).toBeVisible();
    await expect(conflict).toContainText("These rules conflict. PR checks need an open PR.");
    await conflict.scrollIntoViewIfNeeded();
    await shot(
      `${layout}-conflict`,
      "Incompatible PR closed move remains visible as an unsaved conflict.",
    );
  }

  // Invalid local draft created through Add rule, never persisted.
  {
    const { condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.reference,
      "In Progress",
      touch,
    );
    await expect(condition).toContainText("required checks pass");
    const addRule = page.getByTestId("workflow-step-add-rule");
    await activate(addRule, touch);
    await activate(page.getByRole("option", { name: "A PR is closed" }), touch);
    await frameSetting(page.getByTestId("workflow-step-rule-conflict"));
    await shot(
      `${layout}-invalid`,
      "Invalid local draft stays visible and unsaved until repaired.",
    );
  }

  // Named conflicting trigger on a persisted PR policy, local unsaved draft.
  {
    const { panel, condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.triggered,
      "Draft",
      touch,
    );
    await expect(condition).toContainText("required checks pass");
    await activate(page.getByTestId("workflow-step-add-rule"), touch);
    await activate(page.getByRole("option", { name: "A turn starts" }), touch);
    const conflict = panel.getByTestId("workflow-step-rule-conflict");
    await expect(conflict).toContainText("A turn starts");
    await conflict.scrollIntoViewIfNeeded();
    await shot(
      `${layout}-conflicting-trigger`,
      "PR policy conflicts with a named turn-start trigger and remains blocked from saving.",
    );
  }

  // Rule editor (UI-01e) on a valid three-move step with Add rule open.
  {
    const { panel } = await openWorkflowStep(settings, workspaceId, names.rules, "Draft", touch);
    await expect(panel.getByTestId("workflow-step-event-rules")).toContainText("A PR is merged");
    const addRule = page.getByTestId("workflow-step-add-rule");
    await addRule.scrollIntoViewIfNeeded();
    await activate(addRule, touch);
    await expect(page.getByRole("option", { name: "A PR is closed" })).toBeVisible();
    await shot(`${layout}-rules`, "Add rule menu on a valid step with three configured moves.");
    await dismissMenu(page);
  }

  // Settings group views (UI-01b, UI-01f–j).
  await captureGroup({
    settings,
    workspaceId,
    workflowName: names.reference,
    group: "Agent & conversation",
    touch,
    shot,
    name: `${layout}-session`,
    caption: "Agent and conversation settings.",
  });
  {
    const { panel } = await openWorkflowStep(
      settings,
      workspaceId,
      names.reference,
      "In Progress",
      touch,
    );
    await activate(panel.getByTestId("step-agent-profile-select"), touch);
    await expect(page.getByTestId(`${ids.referenceProgress}-profile-option-none`)).toBeVisible({
      timeout: 10_000,
    });
    await shot(
      `${layout}-agent`,
      "Agent phrase choices with the default agent and session targets.",
    );
    await dismissMenu(page);
  }
  await captureGroup({
    settings,
    workspaceId,
    workflowName: names.reference,
    group: "Completion & cancellation",
    touch,
    shot,
    name: `${layout}-exit`,
    caption: "Completion and cancellation settings.",
  });
  await captureGroup({
    settings,
    workspaceId,
    workflowName: names.reference,
    group: "Capacity & queue",
    touch,
    shot,
    name: `${layout}-advanced`,
    caption: "Capacity and queue settings.",
  });
  await captureGroup({
    settings,
    workspaceId,
    workflowName: names.reference,
    group: "Board & access",
    touch,
    shot,
    name: `${layout}-board`,
    caption: "Board and access settings.",
  });
  await captureGroup({
    settings,
    workspaceId,
    workflowName: names.reference,
    group: "Hold & archive",
    touch,
    shot,
    name: `${layout}-archive`,
    caption: "Hold and archive settings.",
  });

  // Read-only synced workflow state.
  {
    const { panel } = await openWorkflowStep(settings, workspaceId, names.readonly, "Open", touch);
    await expect(panel.getByTestId("workflow-step-rename")).toBeDisabled();
    await expect(panel.getByTestId("workflow-step-completion-condition")).toBeDisabled();
    await panel.scrollIntoViewIfNeeded();
    await shot(
      `${layout}-readonly`,
      "Synced workflow opens read-only with inspection controls only.",
    );
  }

  // Localized state (pseudo locale) with long labels.
  {
    const origin = await (async () => {
      await settings.goto(workspaceId);
      return page.evaluate(() => location.origin);
    })();
    await page.context().addCookies([{ name: "kandev_locale", value: "pseudo", url: origin }]);
    try {
      const { panel, condition } = await openWorkflowStep(
        settings,
        workspaceId,
        names.reference,
        "In Progress",
        touch,
      );
      await expect(condition).toBeVisible();
      await panel.scrollIntoViewIfNeeded();
      await shot(`${layout}-localized`, "Pseudo-localized labels in the selected step editor.");
    } finally {
      await page
        .context()
        .addCookies([{ name: "kandev_locale", value: "en", url: origin }])
        .catch(() => undefined);
    }
  }

  // Zoom equivalent and short viewport with the completion surface open.
  const originalViewport = page.viewportSize() ?? { width: 1250, height: 910 };
  try {
    if (layout === "desktop") {
      await page.setViewportSize({ width: 625, height: 455 });
      const { condition } = await openWorkflowStep(
        settings,
        workspaceId,
        names.reference,
        "In Progress",
        touch,
      );
      await openCompletionMenu(page, condition, false);
      const dialog = page.getByRole("dialog", { name: "Completion rule" });
      await expect(dialog).toBeVisible();
      await shot(
        "desktop-zoom",
        "Desktop completion menu contained at the 625×455 zoom equivalent.",
      );
      await dismissMenu(page);
      await page.setViewportSize(originalViewport);
      await page.setViewportSize({ width: 1250, height: 500 });
      const shortOpen = await openWorkflowStep(
        settings,
        workspaceId,
        names.reference,
        "In Progress",
        touch,
      );
      await openCompletionMenu(page, shortOpen.condition, false);
      await expect(page.getByRole("menu")).toBeVisible();
      await shot(
        "desktop-short-viewport",
        "Desktop completion menu stays reachable in a short 1250×500 viewport.",
      );
      await dismissMenu(page);
      await page.setViewportSize(originalViewport);
    } else {
      await page.setViewportSize({ width: 320, height: 640 });
      const { condition } = await openWorkflowStep(
        settings,
        workspaceId,
        names.reference,
        "In Progress",
        true,
      );
      await openCompletionMenu(page, condition, true);
      await expect(page.getByRole("dialog", { name: "Completion rule" })).toBeVisible();
      await shot("phone-zoom", "Phone completion sheet contained at the 320×640 narrow viewport.");
      await dismissMenu(page);
      await page.setViewportSize({ width: 568, height: 320 });
      const shortOpen = await openWorkflowStep(
        settings,
        workspaceId,
        names.reference,
        "In Progress",
        true,
      );
      await openCompletionMenu(page, shortOpen.condition, true);
      const drawer = page.getByRole("dialog", { name: "Completion rule" });
      await expect(drawer).toBeVisible();
      const custom = drawer.getByRole("menuitem", { name: "Custom conditions…", exact: true });
      await custom.scrollIntoViewIfNeeded();
      await expect(custom).toBeVisible();
      await shot(
        "phone-short-viewport",
        "Short 568×320 phone sheet scrolls to the final custom completion choice.",
      );
      await dismissMenu(page);
      await page.setViewportSize(originalViewport);
    }
  } finally {
    await page.setViewportSize(originalViewport);
  }

  // Frame the selected setting itself, even when the workflow card is taller than the viewport.
  async function captureSetting(target: Locator, name: string, caption: string) {
    await frameSetting(target);
    await shot(`${layout}-settings-${name}`, caption);
  }
  {
    const { condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.untouched,
      "Manual Start",
      touch,
    );
    await expect(condition).toBeDisabled();
    await captureSetting(
      condition,
      "default",
      "Workflow settings card for an untouched default workflow.",
    );
  }
  {
    const { condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.reference,
      "In Progress",
      touch,
    );
    await expect(condition).toContainText("required checks pass");
    await captureSetting(
      condition,
      "configured",
      "Workflow settings card with a configured completion rule.",
    );
  }
  {
    const { panel } = await openWorkflowStep(settings, workspaceId, names.closed, "Draft", touch);
    await activate(page.getByTestId("workflow-step-add-rule"), touch);
    await activate(page.getByRole("option", { name: "A PR is closed" }), touch);
    await captureSetting(
      panel.getByTestId("workflow-step-rule-conflict"),
      "validation",
      "Workflow settings card keeps validation conflict visible.",
    );
  }
  {
    const { condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.readonly,
      "Open",
      touch,
    );
    await expect(condition).toBeDisabled();
    await captureSetting(
      condition,
      "readonly",
      "Workflow settings card for a synced read-only workflow.",
    );
  }
  {
    await settings.goto(workspaceId);
    const card = await settings.findWorkflowCard(names.untouched, { waitForName: true });
    const panel = await settings.openStepSettingsGroup(
      card,
      "Manual Start",
      "Board & access",
      touch,
    );
    await captureSetting(
      panel.getByRole("button", { name: /Board & access/ }),
      "unrelated",
      "Workflow settings card for a manual step with unrelated access settings.",
    );
  }
  {
    const { panel, condition } = await openWorkflowStep(
      settings,
      workspaceId,
      names.triggered,
      "Draft",
      touch,
    );
    await expect(condition).toContainText("required checks pass");
    await activate(page.getByTestId("workflow-step-add-rule"), touch);
    await activate(page.getByRole("option", { name: "A turn starts" }), touch);
    await captureSetting(
      panel.getByTestId("workflow-step-rule-conflict"),
      "conflicting-trigger",
      "Workflow settings card showing a named conflicting trigger.",
    );
  }

  return names;
}

type StatusSummary = {
  revision: number;
  updated_at: string;
  workflow_completion: {
    kind: string;
    state: string;
    reason: string;
    expected: string;
    observed: string;
    version: string;
    action?: string;
    url?: string;
  };
};

const TASK_REVIEW_SUMMARY: StatusSummary = {
  revision: 911,
  updated_at: "2099-01-01T00:03:00Z",
  workflow_completion: {
    kind: "condition",
    state: "checking",
    reason: "checking",
    expected: "An independent reviewer approves the current candidate.",
    observed: "Review requested for the current head and open findings.",
    version: "review-v1",
    url: "https://github.com/kdlbs/kandev/pull/42",
  },
};

const TASK_WAIT_SUMMARY: StatusSummary = {
  revision: 912,
  updated_at: "2099-01-01T00:04:00Z",
  workflow_completion: {
    kind: "wait",
    state: "waiting",
    reason: "provided_check_pending",
    expected: "A ready PR with required checks passing.",
    observed: "Required checks are still running for the current head.",
    version: "wait-v1",
    url: "https://github.com/kdlbs/kandev/pull/42",
  },
};

const TASK_DONE_SUMMARY: StatusSummary = {
  revision: 913,
  updated_at: "2099-01-01T00:05:00Z",
  workflow_completion: {
    kind: "condition",
    state: "ready",
    reason: "checks_passed",
    expected: "A ready PR with required checks passing.",
    observed: "Required checks passed for the current head.",
    version: "done-v1",
    url: "https://github.com/kdlbs/kandev/pull/42",
  },
};

export async function captureWorkflowRecoveryAndTaskSurfaces(input: {
  page: Page;
  apiClient: ApiClient;
  workspaceId: string;
  layout: CaptureLayout;
  shot: CaptureShot;
  installFixture: typeof import("./workflow-completion-fixture").installWorkflowCompletionFixture;
}) {
  const { page, apiClient, workspaceId, layout } = input;
  const touch = layout === "phone";
  const shot = input.shot;
  const suffix = `${layout}-${Date.now()}`;
  const workflow = await apiClient.createWorkflow(workspaceId, `Journey ${suffix}`);
  const implement = await apiClient.createWorkflowStep(workflow.id, "Implement", 0, {
    is_start_step: true,
    allow_manual_move: true,
  });
  const review = await apiClient.createWorkflowStep(workflow.id, "Review", 1, {
    allow_manual_move: true,
  });
  const done = await apiClient.createWorkflowStep(workflow.id, "Done", 2, {
    allow_manual_move: true,
  });

  const createTaskAt = async (title: string, stepId: string) => {
    const task = await apiClient.createTask(workspaceId, title, {
      workflow_id: workflow.id,
      workflow_step_id: stepId,
    });
    await apiClient.seedTaskSession(task.id, { state: "WAITING_FOR_INPUT" });
    return task;
  };

  // Recovery states: blocked, checking, offline and recovered.
  {
    const task = await createTaskAt(`Recovery ${suffix}`, review.id);
    const recovery = await input.installFixture(page, task.id);
    await page.goto(`/t/${task.id}`);
    const status = page.getByTestId("task-workflow-completion-status");
    await expect(status).toBeVisible();
    await expect(status).toContainText("Cannot read checks. Ask a maintainer for access.");
    await shot(
      `${layout}-blocked`,
      "Task status shows blocked completion evidence, linked PR and safe recovery actions.",
    );

    await activate(page.getByRole("button", { name: "Check again" }), touch);
    await expect(status.getByTestId("task-workflow-completion-live-status")).toHaveText(
      "Checking workflow completion",
    );
    await shot(`${layout}-checking`, "Task status shows checking after a recovery action.");
    expect(recovery.calls.at(-1)?.action).toBe("retry");

    await page.reload();
    await expect(status).toBeVisible();
    await expect(status.getByRole("button", { name: "Check again" })).toBeVisible();
    recovery.setMode("fail");
    await page.evaluate(() => {
      Object.defineProperty(window.navigator, "onLine", {
        configurable: true,
        get: () => false,
      });
    });
    try {
      await activate(page.getByRole("button", { name: "Check again" }), touch);
      await expect(status.getByRole("alert")).toContainText("Offline");
      await shot(
        `${layout}-offline`,
        "Offline task status explains that reconnecting is required.",
      );
    } finally {
      await page.evaluate(() => {
        Object.defineProperty(window.navigator, "onLine", {
          configurable: true,
          get: () => true,
        });
      });
    }

    recovery.setMode("ready");
    await activate(page.getByRole("button", { name: "Check again" }), touch);
    await expect(status.getByTestId("task-workflow-completion-live-status")).toHaveText(
      "Checks passed",
    );
    await shot(`${layout}-recovered`, "Recovered task status shows checks passed after refresh.");
  }

  // Selected task and conversation surfaces for the routed journey.
  {
    const task = await createTaskAt(`Review ${suffix}`, review.id);
    await input.installFixture(page, task.id, {
      summary: TASK_REVIEW_SUMMARY as never,
      mode: "checking",
    });
    await page.goto(`/t/${task.id}`);
    await expect(page.getByTestId("task-workflow-completion-status")).toContainText(
      "Checking workflow completion",
    );
    await shot(`${layout}-review`, "Selected review-step conversation with the review status row.");
  }
  {
    const task = await createTaskAt(`Wait ${suffix}`, review.id);
    await input.installFixture(page, task.id, {
      summary: TASK_WAIT_SUMMARY as never,
      mode: "blocked",
    });
    await page.goto(`/t/${task.id}`);
    await expect(page.getByTestId("task-workflow-completion-status")).toContainText(
      "Waiting for required checks",
    );
    await shot(`${layout}-wait`, "Selected conversation waiting for required checks and recovery.");
  }
  {
    const task = await createTaskAt(`Done ${suffix}`, done.id);
    await input.installFixture(page, task.id, {
      summary: TASK_DONE_SUMMARY as never,
      mode: "ready",
    });
    await page.goto(`/t/${task.id}`);
    await expect(page.getByTestId("task-workflow-completion-status")).toContainText(
      "Checks passed",
    );
    await shot(`${layout}-done`, "Selected done-step conversation with checks passed.");
  }
  void touch;
  void implement;
}
