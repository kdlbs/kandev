import { useCallback, useEffect, useRef, useState } from "react";
import type { WorkflowStep } from "@/lib/types/http";

export function useWorkflowPipelineSelection(steps: WorkflowStep[], isNarrow: boolean) {
  const [selectedStepId, setSelectedStepId] = useState<string | null>(null);
  const [mobileEditorOpen, setMobileEditorOpen] = useState(false);
  const [focusStepId, setFocusStepId] = useState<string | null>(null);
  const previousStepCount = useRef(steps.length);
  const previousSteps = useRef(steps);
  const previousNarrow = useRef(isNarrow);
  const selectionButtons = useRef(new Map<string, HTMLButtonElement>());
  const addStepButton = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (steps.length > previousStepCount.current) {
      const lastStep = steps[steps.length - 1];
      if (lastStep) {
        setSelectedStepId(lastStep.id);
        setMobileEditorOpen(isNarrow);
      }
    }
    previousStepCount.current = steps.length;
  }, [steps, isNarrow]);

  useEffect(() => {
    if (selectedStepId && !steps.some((step) => step.id === selectedStepId)) {
      const previousIndex = previousSteps.current.findIndex((step) => step.id === selectedStepId);
      const fallbackIndex = Math.min(Math.max(previousIndex, 0), steps.length - 1);
      const fallbackStep = steps[fallbackIndex];
      setSelectedStepId(fallbackStep?.id ?? null);
      setMobileEditorOpen(false);
      setFocusStepId(fallbackStep?.id ?? "add");
    }
    previousSteps.current = steps;
  }, [steps, selectedStepId]);

  useEffect(() => {
    if (previousNarrow.current === isNarrow) return;
    previousNarrow.current = isNarrow;
    const shouldOpen = isNarrow && selectedStepId !== null;
    setMobileEditorOpen(shouldOpen);
    if (!isNarrow && selectedStepId) setFocusStepId(selectedStepId);
  }, [isNarrow, selectedStepId]);

  useEffect(() => {
    if (!focusStepId) return;
    const target =
      focusStepId === "add" ? addStepButton.current : selectionButtons.current.get(focusStepId);
    target?.focus();
    setFocusStepId(null);
  }, [focusStepId, steps]);

  const setSelectionButtonRef = useCallback((stepId: string, node: HTMLButtonElement | null) => {
    if (node) selectionButtons.current.set(stepId, node);
    else selectionButtons.current.delete(stepId);
  }, []);

  const selectStep = useCallback(
    (stepId: string) => {
      setSelectedStepId(stepId);
      if (isNarrow) setMobileEditorOpen(true);
    },
    [isNarrow],
  );

  const removeStep = useCallback(
    (stepId: string, onRemoveStep: (id: string) => void) => {
      onRemoveStep(stepId);
      if (selectedStepId === stepId) {
        setSelectedStepId(null);
        setMobileEditorOpen(false);
      }
    },
    [selectedStepId],
  );

  const focusSelectedStep = useCallback(() => {
    if (selectedStepId) selectionButtons.current.get(selectedStepId)?.focus();
  }, [selectedStepId]);

  return {
    selectedStepId,
    setSelectedStepId,
    mobileEditorOpen,
    setMobileEditorOpen,
    addStepButton,
    setSelectionButtonRef,
    selectStep,
    removeStep,
    focusSelectedStep,
  };
}
