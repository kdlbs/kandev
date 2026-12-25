import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useWorkflowMoveSubmit } from "./use-workflow-move-submit";

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4
describe("useWorkflowMoveSubmit readiness", () => {
  it("holds a submit until the form is ready, then sends the latest payload once", async () => {
    const sent: string[] = [];
    const { result, rerender } = renderHook(
      ({ payload, ready }) =>
        useWorkflowMoveSubmit(false, async () => void sent.push(payload), ready),
      { initialProps: { payload: "stale", ready: false } },
    );

    await act(() => result.current.submit());
    expect(sent).toEqual([]);
    expect(result.current.busy).toBe(true);

    rerender({ payload: "reconciled", ready: false });
    expect(sent).toEqual([]);
    await act(async () => rerender({ payload: "reconciled", ready: true }));
    expect(sent).toEqual(["reconciled"]);
    expect(result.current.busy).toBe(false);
  });

  it("submits at once when ready", async () => {
    const onSubmit = vi.fn(async () => undefined);
    const { result } = renderHook(() => useWorkflowMoveSubmit(false, onSubmit));
    await act(() => result.current.submit());
    expect(onSubmit).toHaveBeenCalledTimes(1);
  });
});
