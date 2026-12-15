import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { WorkflowMoveEntryOptions, WorkflowMovePreviewResponse } from "@/lib/api";
import { useWorkflowMovePreview } from "./use-workflow-move-preview";

const { previewWorkflowMoveMock } = vi.hoisted(() => ({ previewWorkflowMoveMock: vi.fn() }));

vi.mock("@/lib/api", () => ({ previewWorkflowMove: previewWorkflowMoveMock }));

function preview(): WorkflowMovePreviewResponse {
  return {
    task_id: "task-overrides",
    workflow_step_id: "step-impl",
    evaluated_at: "2026-12-14T00:00:00Z",
    outcome: "create_new",
    model: { before: { known: false }, after: { known: true, label: "gpt-5.6-luna" } },
    context_reset: false,
    context_reset_state: "unchanged",
    source_disposition: "park",
    dispatch: "prompt",
  };
}

beforeEach(() => {
  vi.useFakeTimers();
  previewWorkflowMoveMock.mockReset();
});

afterEach(() => {
  cleanup();
  vi.runOnlyPendingTimers();
  vi.useRealTimers();
});

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3
describe("useWorkflowMovePreview session overrides", () => {
  it("refreshes the preview when a step setting override changes", async () => {
    previewWorkflowMoveMock.mockResolvedValue(preview());
    const { rerender } = renderHook(
      ({ entryOptions }: { entryOptions?: WorkflowMoveEntryOptions }) =>
        useWorkflowMovePreview({
          taskId: "task-overrides",
          workflowId: "workflow-overrides",
          workflowStepId: "step-impl",
          entryOptions,
          enabled: true,
        }),
      { initialProps: { entryOptions: undefined as WorkflowMoveEntryOptions | undefined } },
    );
    await act(async () => {
      vi.advanceTimersByTime(150);
      await Promise.resolve();
    });

    rerender({ entryOptions: { agent_profile_id: "profile-qa", model: "gpt-5.6-terra" } });
    await act(async () => {
      vi.advanceTimersByTime(150);
      await Promise.resolve();
    });

    expect(previewWorkflowMoveMock).toHaveBeenCalledTimes(2);
    expect(previewWorkflowMoveMock.mock.calls[1]?.[1]).toMatchObject({
      entry_options: { agent_profile_id: "profile-qa", model: "gpt-5.6-terra" },
    });
  });
});
