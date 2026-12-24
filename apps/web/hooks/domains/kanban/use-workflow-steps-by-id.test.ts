import { describe, it, expect, vi } from "vitest";
import { renderHook } from "@testing-library/react";

type StoreStep = {
  id: string;
  title: string;
  color: string;
  position: number;
  allow_manual_move?: boolean;
};
type MockState = {
  kanban: { workflowId: string | null; steps: StoreStep[] };
  kanbanMulti: {
    snapshots: Record<string, { workflowId: string; steps: StoreStep[]; isPlaceholder?: boolean }>;
  };
};

const OTHER_WORKFLOW_ID = "workflow-other";
const ACTIVE_WORKFLOW_ID = "workflow-active";

let mockState: MockState = {
  kanban: { workflowId: ACTIVE_WORKFLOW_ID, steps: [] },
  kanbanMulti: { snapshots: {} },
};

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (s: MockState) => unknown) => selector(mockState),
}));

vi.mock("./use-workflow-step-metadata", () => ({ useWorkflowStepMetadata: () => [] }));

import { useWorkflowStepsById } from "./use-workflow-steps-by-id";

describe("useWorkflowStepsById", () => {
  it("returns an empty list when no workflow id is given", () => {
    mockState = {
      kanban: { workflowId: ACTIVE_WORKFLOW_ID, steps: [] },
      kanbanMulti: { snapshots: {} },
    };
    const { result } = renderHook(() => useWorkflowStepsById(null));
    expect(result.current).toEqual([]);
  });

  it("resolves from kanban.steps when the workflow id matches the active workflow", () => {
    mockState = {
      kanban: {
        workflowId: ACTIVE_WORKFLOW_ID,
        steps: [
          { id: "b", title: "Work", color: "#222", position: 1 },
          { id: "a", title: "Spec", color: "#111", position: 0 },
        ],
      },
      kanbanMulti: { snapshots: {} },
    };
    const { result } = renderHook(() => useWorkflowStepsById(ACTIVE_WORKFLOW_ID));
    expect(result.current.map((s) => s.id)).toEqual(["a", "b"]);
    expect(result.current[0]).toMatchObject({ id: "a", name: "Spec", position: 0 });
  });

  it("falls back to the workflow snapshot when the id is not the active workflow", () => {
    mockState = {
      kanban: { workflowId: ACTIVE_WORKFLOW_ID, steps: [] },
      kanbanMulti: {
        snapshots: {
          [OTHER_WORKFLOW_ID]: {
            workflowId: OTHER_WORKFLOW_ID,
            steps: [{ id: "x", title: "Triage", color: "#333", position: 0 }],
          },
        },
      },
    };
    const { result } = renderHook(() => useWorkflowStepsById(OTHER_WORKFLOW_ID));
    expect(result.current).toHaveLength(1);
    expect(result.current[0]).toMatchObject({ id: "x", name: "Triage" });
  });

  it("updates ordered steps when a placeholder destination snapshot loads", () => {
    mockState = {
      kanban: {
        workflowId: ACTIVE_WORKFLOW_ID,
        steps: [{ id: "source", title: "Review", color: "#111", position: 0 }],
      },
      kanbanMulti: {
        snapshots: { [OTHER_WORKFLOW_ID]: { workflowId: OTHER_WORKFLOW_ID, steps: [] } },
      },
    };
    const { result, rerender } = renderHook(
      ({ workflowId }: { workflowId: string }) => useWorkflowStepsById(workflowId),
      { initialProps: { workflowId: OTHER_WORKFLOW_ID } },
    );
    expect(result.current).toEqual([]);

    mockState = {
      kanban: {
        workflowId: ACTIVE_WORKFLOW_ID,
        steps: [{ id: "source", title: "Review", color: "#111", position: 0 }],
      },
      kanbanMulti: {
        snapshots: {
          [OTHER_WORKFLOW_ID]: {
            workflowId: OTHER_WORKFLOW_ID,
            steps: [
              { id: "later", title: "Implement", color: "#222", position: 1 },
              { id: "current", title: "Analysis", color: "#333", position: 0 },
            ],
          },
        },
      },
    };
    rerender({ workflowId: OTHER_WORKFLOW_ID });

    expect(result.current.map((step) => step.id)).toEqual(["current", "later"]);
    expect(result.current.map((step) => step.name)).toEqual(["Analysis", "Implement"]);
  });

  it("returns an empty list when neither the active workflow nor a snapshot resolves it", () => {
    mockState = {
      kanban: { workflowId: ACTIVE_WORKFLOW_ID, steps: [] },
      kanbanMulti: { snapshots: {} },
    };
    const { result } = renderHook(() => useWorkflowStepsById("workflow-unknown"));
    expect(result.current).toEqual([]);
  });

  it("breaks a position tie by ascending id", () => {
    mockState = {
      kanban: {
        workflowId: ACTIVE_WORKFLOW_ID,
        steps: [
          { id: "b", title: "B", color: "#111", position: 0 },
          { id: "a", title: "A", color: "#222", position: 0 },
        ],
      },
      kanbanMulti: { snapshots: {} },
    };
    const { result } = renderHook(() => useWorkflowStepsById(ACTIVE_WORKFLOW_ID));
    expect(result.current.map((s) => s.id)).toEqual(["a", "b"]);
  });
});
