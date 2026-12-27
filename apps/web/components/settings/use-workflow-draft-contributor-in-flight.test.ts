import { act, renderHook } from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Workflow, WorkflowStep } from "@/lib/types/http";
import type { SettingsSaveContributor } from "./settings-save-provider";
import { persistWorkflowDraft } from "./workflow-card-actions";
import { useWorkflowDraftContributor } from "./use-workflow-draft-contributor";

const captured = vi.hoisted(() => ({ contributor: null as SettingsSaveContributor | null }));

vi.mock("./settings-save-provider", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./settings-save-provider")>();
  return {
    ...actual,
    useSettingsSaveContributor: (contributor: SettingsSaveContributor) => {
      captured.contributor = contributor;
    },
  };
});

vi.mock("./workflow-card-actions", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./workflow-card-actions")>();
  return { ...actual, persistWorkflowDraft: vi.fn() };
});

const savedWorkflow = {
  id: "workflow-1",
  workspace_id: "workspace-1",
  name: "Workflow",
  created_at: "",
  updated_at: "",
} as Workflow;

function signalingStep(required: boolean): WorkflowStep {
  return {
    id: "step-1",
    workflow_id: savedWorkflow.id,
    name: "Working",
    position: 0,
    color: "bg-slate-500",
    allow_manual_move: true,
    is_start_step: true,
    created_at: "",
    updated_at: "",
    auto_advance_requires_signal: required,
  } as WorkflowStep;
}

async function flushBackgroundSave() {
  await act(async () => {
    vi.advanceTimersByTime(650);
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
  });
}

function renderSignalingDraft(initialRequired: boolean) {
  const initial = [signalingStep(initialRequired)];
  return renderHook(() => {
    const [workflowSteps, setWorkflowSteps] = useState(initial);
    const [savedWorkflowSteps, setSavedWorkflowSteps] = useState(initial);
    useWorkflowDraftContributor({
      workflow: savedWorkflow,
      isWorkflowDirty: false,
      workflowSteps,
      savedWorkflowSteps,
      setWorkflowSteps,
      setSavedWorkflowSteps,
      mutationGuard: {
        guardMutation: async ({ operation }: { operation: () => Promise<void> }) => operation(),
      } as never,
      toast: vi.fn(),
      onWorkflowSaved: vi.fn(),
      onDiscardWorkflow: vi.fn(),
      onDeleteWorkflow: vi.fn(async () => undefined),
    });
    return { workflowSteps, setWorkflowSteps, savedWorkflowSteps };
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  captured.contributor = null;
});

afterEach(() => {
  vi.useRealTimers();
});

const cases = [
  { name: "true to false while a true write is in flight", initial: true, first: false },
  { name: "false to true while a false write is in flight", initial: false, first: true },
] as const;

for (const scenario of cases) {
  it(`reconciles reverting to an earlier acknowledged value: ${scenario.name}`, async () => {
    vi.useFakeTimers();
    const { result } = renderSignalingDraft(scenario.initial);
    vi.mocked(persistWorkflowDraft).mockImplementation(async (input) => {
      input.progress.workflow = savedWorkflow;
      return { workflow: savedWorkflow, steps: input.draftSteps };
    });

    act(() => {
      result.current.setWorkflowSteps([signalingStep(scenario.first)]);
    });
    await flushBackgroundSave();
    expect(persistWorkflowDraft).toHaveBeenCalledTimes(1);
    expect(captured.contributor?.autoSaved).toBe(true);

    const secondWrite = scenario.initial;
    let releaseSave: (() => void) | undefined;
    const secondWriteStarted = new Promise<void>((resolveStarted) => {
      vi.mocked(persistWorkflowDraft).mockImplementationOnce(async (input) => {
        resolveStarted();
        await new Promise<void>((resolve) => {
          releaseSave = resolve;
        });
        input.progress.workflow = savedWorkflow;
        return { workflow: savedWorkflow, steps: input.draftSteps };
      });
    });
    act(() => {
      result.current.setWorkflowSteps([signalingStep(secondWrite)]);
    });
    await act(async () => {
      vi.advanceTimersByTime(650);
      await secondWriteStarted;
    });
    expect(persistWorkflowDraft).toHaveBeenCalledTimes(2);
    expect(captured.contributor?.autoSaved).toBe(false);

    act(() => {
      result.current.setWorkflowSteps([signalingStep(scenario.first)]);
    });
    expect(captured.contributor?.autoSaved).toBe(false);
    await act(async () => {
      releaseSave?.();
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    await flushBackgroundSave();
    await flushBackgroundSave();

    expect(
      vi
        .mocked(persistWorkflowDraft)
        .mock.calls.map(([input]) => input.draftSteps[0].auto_advance_requires_signal),
    ).toEqual([scenario.first, secondWrite, scenario.first]);
    expect(result.current.workflowSteps[0].auto_advance_requires_signal).toBe(scenario.first);
    expect(result.current.savedWorkflowSteps[0].auto_advance_requires_signal).toBe(
      scenario.initial,
    );
    expect(captured.contributor?.isDirty).toBe(true);
    expect(captured.contributor?.autoSaved).toBe(true);
  });
}

for (const scenario of cases) {
  it(`guards and repairs a reversion during the first PUT: ${scenario.name}`, async () => {
    vi.useFakeTimers();
    const { result } = renderSignalingDraft(scenario.initial);
    const writes: boolean[] = [];
    let releaseFirst!: () => void;
    let firstStarted!: () => void;
    const firstWriteStarted = new Promise<void>((resolve) => {
      firstStarted = resolve;
    });
    vi.mocked(persistWorkflowDraft).mockImplementation(async (input) => {
      writes.push(Boolean(input.draftSteps[0].auto_advance_requires_signal));
      if (writes.length === 1) {
        firstStarted();
        await new Promise<void>((resolve) => {
          releaseFirst = resolve;
        });
      }
      input.progress.workflow = savedWorkflow;
      return { workflow: savedWorkflow, steps: input.draftSteps };
    });

    act(() => {
      result.current.setWorkflowSteps([signalingStep(scenario.first)]);
    });
    await act(async () => {
      vi.advanceTimersByTime(650);
      await firstWriteStarted;
    });
    expect(writes).toEqual([scenario.first]);

    act(() => {
      result.current.setWorkflowSteps([signalingStep(scenario.initial)]);
    });
    expect(captured.contributor?.isDirty).toBe(true);
    expect(captured.contributor?.autoSaved).toBe(false);
    expect(writes).toEqual([scenario.first]);

    await act(async () => {
      releaseFirst();
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });
    await flushBackgroundSave();
    await flushBackgroundSave();

    expect(writes).toEqual([scenario.first, scenario.initial]);
    expect(result.current.workflowSteps[0].auto_advance_requires_signal).toBe(scenario.initial);
    expect(captured.contributor?.isDirty).toBe(false);
    expect(captured.contributor?.autoSaved).toBe(false);
  });
}
