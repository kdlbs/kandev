import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { WorkflowMovePreviewDefaults, WorkflowMovePreviewResponse } from "@/lib/api";
import {
  useWorkflowMoveDraftReconciliation,
  useWorkflowMoveOptionsForm,
  workflowMoveDraftReady,
} from "./workflow-move-options";
import { EMPTY_STEP_SETTINGS } from "./workflow-move-step-settings-model";

vi.mock("@/hooks/use-compact-task-chrome", () => ({ useTouchDrawer: () => false }));
vi.mock("@/hooks/domains/settings/use-custom-prompts", () => ({
  useCustomPrompts: () => ({ prompts: [], loaded: true, loading: false }),
}));

type PreviewState = { status: "loading" | "success"; preview: WorkflowMovePreviewResponse | null };
const LOADING: PreviewState = { status: "loading", preview: null };

const DEFAULTS: WorkflowMovePreviewDefaults = {
  profile_id: "p-claude",
  model: { known: true, id: "opus" },
  plan_mode: { known: true, enabled: false },
  auto_start: { known: true, enabled: true },
};

function previewState(sourceSessionId?: string): PreviewState {
  return {
    status: "success",
    preview: {
      task_id: "task-1",
      workflow_step_id: "step-2",
      evaluated_at: "2026-12-17T00:00:00Z",
      outcome: "reuse_current",
      model: { before: { known: false }, after: { known: true, label: "opus" } },
      context_reset: false,
      context_reset_state: "unchanged",
      source_disposition: "park",
      dispatch: "prompt",
      source_session_id: sourceSessionId,
      defaults: DEFAULTS,
    } as WorkflowMovePreviewResponse,
  };
}

function renderOwner(initial: PreviewState) {
  return renderHook(
    ({ state }: { state: PreviewState }) => {
      const form = useWorkflowMoveOptionsForm();
      useWorkflowMoveDraftReconciliation(form.draft, form.patchDraft, state);
      return form;
    },
    { initialProps: { state: initial } },
  );
}

describe("useWorkflowMoveDraftReconciliation", () => {
  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4: the draft's owner settles
  // changed step settings once the preview loads, with no section mounted.
  it("settles drafted settings after the preview loads without the section", async () => {
    const hook = renderOwner(LOADING);
    hook.result.current.patchDraft({
      stepSettings: { ...EMPTY_STEP_SETTINGS, autoStart: true, planMode: true },
    });
    await waitFor(() => expect(hook.result.current.draft.stepSettings?.autoStart).toBe(true));
    expect(workflowMoveDraftReady(hook.result.current.draft, LOADING)).toBe(false);

    const loaded = previewState("session-1");
    hook.rerender({ state: loaded });

    await waitFor(() => expect(hook.result.current.draft.stepSettings?.autoStart).toBeUndefined());
    expect(hook.result.current.draft.stepSettings?.planMode).toBe(true);
    expect(workflowMoveDraftReady(hook.result.current.draft, loaded)).toBe(true);
  });

  // AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5
  it("drops a drafted mode for a first start", async () => {
    const hook = renderOwner(previewState());
    hook.result.current.patchDraft({
      stepSettings: { ...EMPTY_STEP_SETTINGS, sessionMode: "plan" },
    });
    await waitFor(() => expect(hook.result.current.draft.stepSettings?.sessionMode).toBe(""));
  });
});
