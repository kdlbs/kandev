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

function step(id: string, workflowId: string): WorkflowStep {
  return {
    id,
    workflow_id: workflowId,
    name: "Backlog",
    position: 0,
    color: "bg-slate-500",
    allow_manual_move: true,
    is_start_step: true,
    created_at: "",
    updated_at: "",
  } as WorkflowStep;
}

function signalingStep(id: string, workflowId: string, required: boolean): WorkflowStep {
  return {
    ...step(id, workflowId),
    name: "Working",
    auto_advance_requires_signal: required,
  };
}

async function flushBackgroundSave() {
  await act(async () => {
    vi.advanceTimersByTime(650);
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  captured.contributor = null;
});

afterEach(() => {
  vi.useRealTimers();
});

it("keeps freshly loaded workflow settings clean and does not enqueue a background write", async () => {
  vi.useFakeTimers();
  const { rerender } = renderHook(
    ({ workflow, steps }: { workflow: Workflow; steps: WorkflowStep[] }) =>
      useWorkflowDraftContributor({
        workflow,
        savedWorkflow: workflow,
        isWorkflowDirty: false,
        workflowSteps: steps,
        savedWorkflowSteps: steps,
        setWorkflowSteps: vi.fn(),
        setSavedWorkflowSteps: vi.fn(),
        mutationGuard: {} as never,
        toast: vi.fn(),
        onWorkflowSaved: vi.fn(),
        onDiscardWorkflow: vi.fn(),
        onDeleteWorkflow: vi.fn(),
      }),
    { initialProps: { workflow: savedWorkflow, steps: [] as WorkflowStep[] } },
  );

  rerender({
    workflow: { ...savedWorkflow, name: "Loaded workflow" },
    steps: [signalingStep("step-1", savedWorkflow.id, true)],
  });
  expect(captured.contributor?.isDirty).toBe(false);
  await flushBackgroundSave();
  expect(persistWorkflowDraft).not.toHaveBeenCalled();
});

it("reconciles an acknowledged background save so reverting to the original value saves", async () => {
  vi.useFakeTimers();
  const initial = [signalingStep("step-1", savedWorkflow.id, true)];
  const { result } = renderHook(() => {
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
  vi.mocked(persistWorkflowDraft).mockImplementation(async (input) => {
    input.progress.workflow = savedWorkflow;
    return { workflow: savedWorkflow, steps: input.draftSteps };
  });

  act(() => {
    result.current.setWorkflowSteps([signalingStep("step-1", savedWorkflow.id, false)]);
  });
  expect(captured.contributor?.isDirty).toBe(true);
  await flushBackgroundSave();
  expect(persistWorkflowDraft).toHaveBeenCalledTimes(1);
  expect(captured.contributor?.isDirty).toBe(true);
  expect(result.current.savedWorkflowSteps[0].auto_advance_requires_signal).toBe(true);

  act(() => {
    result.current.setWorkflowSteps([signalingStep("step-1", savedWorkflow.id, true)]);
  });
  expect(captured.contributor?.isDirty).toBe(true);
  await flushBackgroundSave();
  expect(persistWorkflowDraft).toHaveBeenCalledTimes(2);
  expect(
    vi.mocked(persistWorkflowDraft).mock.calls[1][0].draftSteps[0].auto_advance_requires_signal,
  ).toBe(true);
  expect(
    vi.mocked(persistWorkflowDraft).mock.calls[1][0].savedSteps[0].auto_advance_requires_signal,
  ).toBe(false);
  expect(captured.contributor?.isDirty).toBe(false);
});

it("keeps newer in-flight edits while advancing the saved baseline", async () => {
  vi.useFakeTimers();
  const initial = [signalingStep("step-1", savedWorkflow.id, true)];
  let resolveSave: (() => void) | undefined;
  vi.mocked(persistWorkflowDraft).mockImplementationOnce(async (input) => {
    await new Promise<void>((resolve) => (resolveSave = resolve));
    input.progress.workflow = savedWorkflow;
    return { workflow: savedWorkflow, steps: input.draftSteps };
  });
  const { result } = renderHook(() => {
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
  vi.mocked(persistWorkflowDraft).mockImplementation(async (input) => {
    input.progress.workflow = savedWorkflow;
    return { workflow: savedWorkflow, steps: input.draftSteps };
  });

  act(() => {
    result.current.setWorkflowSteps([signalingStep("step-1", savedWorkflow.id, false)]);
  });
  await act(async () => {
    vi.advanceTimersByTime(650);
    await Promise.resolve();
  });
  expect(persistWorkflowDraft).toHaveBeenCalledTimes(1);
  act(() => {
    result.current.setWorkflowSteps([
      { ...signalingStep("step-1", savedWorkflow.id, false), name: "Renamed" },
    ]);
  });
  await act(async () => {
    resolveSave?.();
    await Promise.resolve();
    await Promise.resolve();
  });
  expect(result.current.savedWorkflowSteps[0].auto_advance_requires_signal).toBe(true);
  expect(result.current.workflowSteps[0].name).toBe("Renamed");
  expect(captured.contributor?.isDirty).toBe(true);
  await flushBackgroundSave();
  expect(persistWorkflowDraft).toHaveBeenCalledTimes(2);
  expect(vi.mocked(persistWorkflowDraft).mock.calls[1][0].draftSteps[0].name).toBe("Renamed");
  expect(
    vi.mocked(persistWorkflowDraft).mock.calls[1][0].savedSteps[0].auto_advance_requires_signal,
  ).toBe(false);
});

it("reconciles workflow metadata through a background save and revert", async () => {
  vi.useFakeTimers();
  const initialSteps = [signalingStep("step-1", savedWorkflow.id, true)];
  const { result } = renderHook(() => {
    const [workflow, setWorkflow] = useState(savedWorkflow);
    const [workflowSteps, setWorkflowSteps] = useState(initialSteps);
    const [savedWorkflowSteps, setSavedWorkflowSteps] = useState(initialSteps);
    useWorkflowDraftContributor({
      workflow,
      savedWorkflow,
      isWorkflowDirty: workflow.name !== savedWorkflow.name,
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
    return { workflow, setWorkflow, workflowSteps };
  });
  vi.mocked(persistWorkflowDraft).mockImplementation(async (input) => {
    input.progress.workflow = input.workflow;
    return { workflow: input.workflow, steps: input.draftSteps };
  });

  act(() => {
    result.current.setWorkflow({ ...savedWorkflow, name: "Renamed Workflow" });
  });
  expect(captured.contributor?.isDirty).toBe(true);
  await flushBackgroundSave();
  expect(persistWorkflowDraft).toHaveBeenCalledTimes(1);
  expect(captured.contributor?.isDirty).toBe(true);
  expect(captured.contributor?.autoSaved).toBe(true);

  act(() => {
    result.current.setWorkflow(savedWorkflow);
  });
  expect(captured.contributor?.isDirty).toBe(true);
  await flushBackgroundSave();
  expect(persistWorkflowDraft).toHaveBeenCalledTimes(2);
  expect(vi.mocked(persistWorkflowDraft).mock.calls[1][0].workflow.name).toBe("Workflow");
  expect(captured.contributor?.isDirty).toBe(false);
});

it("restores the latest acknowledged baseline on discard", async () => {
  vi.useFakeTimers();
  const initial = [signalingStep("step-1", savedWorkflow.id, true)];
  const onDiscardWorkflow = vi.fn();
  const { result } = renderHook(() => {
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
      onDiscardWorkflow,
      onDeleteWorkflow: vi.fn(async () => undefined),
    });
    return { workflowSteps, setWorkflowSteps, savedWorkflowSteps, onDiscardWorkflow };
  });
  vi.mocked(persistWorkflowDraft).mockImplementation(async (input) => {
    input.progress.workflow = savedWorkflow;
    return { workflow: savedWorkflow, steps: input.draftSteps };
  });

  act(() => {
    result.current.setWorkflowSteps([signalingStep("step-1", savedWorkflow.id, false)]);
  });
  await flushBackgroundSave();
  act(() => {
    result.current.setWorkflowSteps([
      { ...signalingStep("step-1", savedWorkflow.id, false), name: "Unsaved C" },
    ]);
  });
  await act(async () => {
    await captured.contributor?.discard(captured.contributor?.revision);
  });
  expect(result.current.workflowSteps[0].auto_advance_requires_signal).toBe(false);
  expect(result.current.workflowSteps[0].name).toBe("Working");
  expect(result.current.savedWorkflowSteps[0].auto_advance_requires_signal).toBe(false);
  expect(captured.contributor?.isDirty).toBe(false);
  expect(onDiscardWorkflow).toHaveBeenCalledWith(savedWorkflow);
});

it("preserves the draft and baseline after a failed background save", async () => {
  vi.useFakeTimers();
  const initial = [signalingStep("step-1", savedWorkflow.id, true)];
  const { result } = renderHook(() => {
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
  vi.mocked(persistWorkflowDraft).mockRejectedValueOnce(new Error("network down"));
  act(() => {
    result.current.setWorkflowSteps([signalingStep("step-1", savedWorkflow.id, false)]);
  });
  await flushBackgroundSave();
  expect(result.current.workflowSteps[0].auto_advance_requires_signal).toBe(false);
  expect(result.current.savedWorkflowSteps).toEqual(initial);
  expect(captured.contributor?.isDirty).toBe(true);
});
