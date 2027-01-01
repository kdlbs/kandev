import type { Page } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import { closeModelConfigSheetIfOpen } from "../../helpers/model-config-sheet";
import type { ApiClient } from "../../helpers/api-client";
import { waitForLatestSessionDone } from "../../helpers/session";
import { waitForWorkflowMoveLifecycle } from "../task/task-workflow-agent-overrides-helpers";

export const EDITED_RESTORE_MODEL = "mock-smart";
export const EDITED_RESTORE_OPTIONS = { effort: "high" };

export type RestorePreviewConfig = {
  model?: string;
  config_options?: Record<string, string>;
};

export type RestoreSessionMetadata = {
  original_effective_config?: RestorePreviewConfig;
  user_session_settings?: RestorePreviewConfig;
  runtime_config_overrides?: RestorePreviewConfig;
};

export type RestorePreviewFixture = {
  workflowId: string;
  workflowName: string;
  taskId: string;
  taskTitle: string;
  primarySessionId: string;
  overrideStepId: string;
  overrideAgainStepId: string;
  restoreOriginalStepId: string;
  restoreUserStepId: string;
  originalModel: string;
  originalConfigOptions: Record<string, string>;
};

export type RestorePreviewResult = {
  outcome: string;
  recipient?: { session_id?: string };
  model: {
    after: {
      id?: string;
      label?: string;
      config_options?: Record<string, string>;
    };
    after_source?: string;
  };
};

export function expectRestorePreview(
  preview: RestorePreviewResult,
  fixture: RestorePreviewFixture,
  expectedModel: string,
  expectedSource: string,
  expectedOptions: Record<string, string> = fixture.originalConfigOptions,
): string {
  expect(preview.outcome).toBe("reuse_current");
  expect(preview.recipient?.session_id).toBe(fixture.primarySessionId);
  expect(preview.model.after.id).toBe(expectedModel);
  expect(preview.model.after.config_options ?? {}).toEqual(expectedOptions);
  expect(preview.model.after_source).toBe(expectedSource);
  return preview.model.after.label ?? expectedModel;
}

export function expectRestoredSession(
  metadata: RestoreSessionMetadata,
  fixture: RestorePreviewFixture,
  expectedModel: string,
  expectedOptions: Record<string, string> = fixture.originalConfigOptions,
): void {
  expect(metadata.runtime_config_overrides?.model).toBe(expectedModel);
  expect(metadata.runtime_config_overrides?.config_options ?? {}).toEqual(expectedOptions);
  expect(metadata.original_effective_config?.model).toBe(fixture.originalModel);
}

export async function readRestoreSessionMetadata(
  apiClient: ApiClient,
  sessionId: string,
): Promise<RestoreSessionMetadata> {
  const response = (await apiClient.getTaskSession(sessionId)) as {
    session?: { metadata?: Record<string, unknown> | null };
  };
  return (response.session?.metadata ?? {}) as RestoreSessionMetadata;
}

export async function seedRestorePreviewFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  name: string,
): Promise<RestorePreviewFixture> {
  const { agents } = await apiClient.listAvailableAgents();
  const agent = agents.find((candidate) => candidate.name === "mock-agent");
  if (!agent) throw new Error("mock-agent is unavailable for the restore preview fixture");
  const suffix = Date.now().toString(36);
  const workflowName = `${name} ${suffix}`;
  const taskTitle = `${name} Task ${suffix}`;
  const workflow = await apiClient.createWorkflow(seedData.workspaceId, workflowName);
  const sourceStep = await apiClient.createWorkflowStep(workflow.id, "Spec", 0, {
    is_start_step: true,
  });
  const overrideStep = await apiClient.createWorkflowStep(workflow.id, "Override", 1, {
    allow_manual_move: true,
    events: {
      on_enter: [
        {
          type: "configure_session",
          config: {
            rules: [{ agent_name: agent.name, operation: "set", model: "mock-smart" }],
          },
        },
      ],
    },
  });
  const restoreOriginalStep = await apiClient.createWorkflowStep(
    workflow.id,
    "Restore Original",
    2,
    {
      allow_manual_move: true,
      events: {
        on_enter: [
          {
            type: "configure_session",
            config: {
              rules: [{ agent_name: agent.name, operation: "restore_original" }],
            },
          },
        ],
      },
    },
  );
  const overrideAgainStep = await apiClient.createWorkflowStep(workflow.id, "Override Again", 3, {
    allow_manual_move: true,
    events: {
      on_enter: [
        {
          type: "configure_session",
          config: {
            rules: [{ agent_name: agent.name, operation: "set", model: "mock-fast" }],
          },
        },
      ],
    },
  });
  const restoreUserStep = await apiClient.createWorkflowStep(workflow.id, "Restore User", 4, {
    allow_manual_move: true,
    events: {
      on_enter: [
        {
          type: "configure_session",
          config: {
            rules: [{ agent_name: agent.name, operation: "restore_user_settings" }],
          },
        },
      ],
    },
  });
  await apiClient.updateWorkflowStep(sourceStep.id, {
    prompt: 'e2e:message("spec ready")\n{{task_prompt}}',
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    taskTitle,
    seedData.agentProfileId,
    {
      workflow_id: workflow.id,
      workflow_step_id: sourceStep.id,
      repository_ids: [seedData.repositoryId],
    },
  );
  await waitForLatestSessionDone(
    apiClient,
    task.id,
    1,
    "restore preview task did not finish",
    30_000,
  );
  const taskState = await apiClient.getTask(task.id);
  const primarySessionId = taskState.primary_session_id ?? "";
  if (!primarySessionId) throw new Error("restore preview task has no primary session");
  await expect
    .poll(
      async () =>
        (await readRestoreSessionMetadata(apiClient, primarySessionId)).original_effective_config
          ?.model,
      { timeout: 15_000 },
    )
    .toBeTruthy();
  const initial = await readRestoreSessionMetadata(apiClient, primarySessionId);
  const originalModel = initial.original_effective_config?.model;
  if (!originalModel) throw new Error("restore preview task has no starting model snapshot");
  const originalConfig: Required<RestorePreviewConfig> = {
    model: originalModel,
    config_options: initial.original_effective_config?.config_options ?? {},
  };
  await apiClient.setSessionModel(primarySessionId, "mock-slow");
  await expect
    .poll(
      async () =>
        (await readRestoreSessionMetadata(apiClient, primarySessionId)).user_session_settings
          ?.model,
      { timeout: 15_000 },
    )
    .toBe("mock-slow");
  await apiClient.moveTask(task.id, workflow.id, overrideStep.id);
  await waitForWorkflowMoveLifecycle(apiClient, task.id);
  await expect
    .poll(
      async () =>
        (await readRestoreSessionMetadata(apiClient, primarySessionId)).runtime_config_overrides
          ?.model,
      { timeout: 15_000 },
    )
    .toBe("mock-smart");
  return {
    workflowId: workflow.id,
    workflowName,
    taskId: task.id,
    taskTitle,
    primarySessionId,
    overrideStepId: overrideStep.id,
    overrideAgainStepId: overrideAgainStep.id,
    restoreOriginalStepId: restoreOriginalStep.id,
    restoreUserStepId: restoreUserStep.id,
    originalModel,
    originalConfigOptions: originalConfig.config_options,
  };
}

export async function setEditedRestorePreference(
  apiClient: ApiClient,
  fixture: RestorePreviewFixture,
): Promise<void> {
  await apiClient.setSessionModel(fixture.primarySessionId, EDITED_RESTORE_MODEL);
  await apiClient.setSessionConfigOption(fixture.primarySessionId, "effort", "high");
  await expect
    .poll(
      async () => {
        const metadata = await readRestoreSessionMetadata(apiClient, fixture.primarySessionId);
        return {
          model: metadata.user_session_settings?.model,
          effort: metadata.user_session_settings?.config_options?.effort,
          overrideModel: metadata.runtime_config_overrides?.model,
          overrideEffort: metadata.runtime_config_overrides?.config_options?.effort,
        };
      },
      { timeout: 15_000 },
    )
    .toEqual({
      model: EDITED_RESTORE_MODEL,
      effort: "high",
      overrideModel: EDITED_RESTORE_MODEL,
      overrideEffort: "high",
    });
}

export async function moveToOverrideAgain(
  apiClient: ApiClient,
  fixture: RestorePreviewFixture,
): Promise<void> {
  await apiClient.moveTask(fixture.taskId, fixture.workflowId, fixture.overrideAgainStepId);
  await waitForWorkflowMoveLifecycle(apiClient, fixture.taskId);
  await expect
    .poll(
      async () =>
        (await readRestoreSessionMetadata(apiClient, fixture.primarySessionId))
          .runtime_config_overrides?.model,
      { timeout: 15_000 },
    )
    .toBe("mock-fast");
}

export async function waitForRestoredModel(
  apiClient: ApiClient,
  fixture: RestorePreviewFixture,
  expectedModel: string,
): Promise<void> {
  await waitForWorkflowMoveLifecycle(apiClient, fixture.taskId);
  await expect
    .poll(
      async () =>
        (await readRestoreSessionMetadata(apiClient, fixture.primarySessionId))
          .runtime_config_overrides?.model,
      { timeout: 15_000 },
    )
    .toBe(expectedModel);
}

const RESTORE_MODEL_LABELS: Record<string, string> = {
  "mock-fast": "Mock Fast",
  "mock-smart": "Mock Smart",
  "mock-slow": "Mock Slow",
};

const RESTORE_OPTION_VALUE_LABELS: Record<string, string> = {
  low: "Low",
  medium: "Medium",
  high: "High",
  max: "Max",
};

/** Verifies the reloaded chat selector reflects the restored model and effort. */
export async function expectRestoredSessionUI(
  page: Page,
  expectedModel: string,
  expectedOptions: Record<string, string>,
  touch: boolean,
): Promise<void> {
  const trigger = page.locator('[data-testid="model-config-trigger"]:visible').first();
  await expect(trigger).toContainText(RESTORE_MODEL_LABELS[expectedModel] ?? expectedModel, {
    timeout: 15_000,
  });
  if (touch) await trigger.tap();
  else await trigger.click();
  const effortTrigger = page.locator('[data-testid="config-option-trigger-effort"]:visible');
  await expect(effortTrigger).toBeVisible({ timeout: 15_000 });
  const effort = expectedOptions.effort;
  if (effort) {
    await expect(effortTrigger).toContainText(RESTORE_OPTION_VALUE_LABELS[effort] ?? effort);
  }
  if (touch) {
    await closeModelConfigSheetIfOpen(page);
  } else {
    await page.keyboard.press("Escape");
    await expect(effortTrigger).toBeHidden();
  }
  await page.evaluate(() => {
    const active = document.activeElement;
    if (active instanceof HTMLElement) active.blur();
  });
  await page.mouse.move(0, 0);
  await expect(page.locator('[data-slot="tooltip-content"]')).toHaveCount(0);
}
