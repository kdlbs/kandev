"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { fetchTaskTransferCompatibility } from "@/lib/api";
import type { WorkflowSnapshot, WorkflowStepDTO } from "@/lib/types/http";
import { useChangeWorkflowCatalog, useChangeWorkflowDestination } from "./use-change-workflow-data";

const NO_STEPS: WorkflowStepDTO[] = [];
const NO_IDS: ReadonlySet<string> = new Set();

function orderedSteps(snapshot: WorkflowSnapshot | null): WorkflowStepDTO[] {
  if (!snapshot) return NO_STEPS;
  return [...snapshot.steps].sort(
    (left, right) => left.position - right.position || left.id.localeCompare(right.id),
  );
}

/** The only option when exactly one is offered and none is chosen yet. */
export function soleChoice(selected: string, optionIds: readonly string[]): string | null {
  return !selected && optionIds.length === 1 ? optionIds[0] : null;
}

type ChoiceLevel = {
  selected: string;
  /** Selectable option IDs, or null while the level's options are not settled. */
  optionIds: readonly string[] | null;
  choose: (id: string) => void;
};

function useSoleChoice(enabled: boolean, { selected, optionIds, choose }: ChoiceLevel) {
  useEffect(() => {
    if (!enabled || !optionIds) return;
    const choice = soleChoice(selected, optionIds);
    if (choice) choose(choice);
  }, [enabled, selected, optionIds, choose]);
}

/** The destination workspace choice; changing it clears the dependent workflow and step. */
function useWorkspaceChoice(open: boolean, changeWorkflow: (workflowId: string) => void) {
  const [selectedWorkspaceId, setSelectedWorkspaceId] = useState("");
  useEffect(() => {
    if (open) setSelectedWorkspaceId("");
  }, [open]);
  const changeWorkspace = useCallback(
    (nextWorkspaceId: string) => {
      setSelectedWorkspaceId(nextWorkspaceId);
      changeWorkflow("");
    },
    [changeWorkflow],
  );
  return { selectedWorkspaceId, setSelectedWorkspaceId, changeWorkspace };
}

type CompatibilityResult = {
  key: string;
  /** Null when the read failed: nothing is marked incompatible and the server decides. */
  byWorkflow: Record<string, string[]> | null;
};

/**
 * Advisory per-workflow list of destination steps whose saved settings match
 * the task's current step, re-read when the destination or the task changes.
 */
function useTransferCompatibility(
  open: boolean,
  taskId: string | null,
  taskGeneration: string | undefined,
  workspaceId: string,
) {
  const [result, setResult] = useState<CompatibilityResult | null>(null);
  const key = `${taskId ?? ""}|${taskGeneration ?? ""}|${workspaceId}`;
  useEffect(() => {
    if (!open || !taskId || !taskGeneration || !workspaceId) return;
    let active = true;
    void fetchTaskTransferCompatibility(taskId, workspaceId).then(
      (response) =>
        active && setResult({ key, byWorkflow: response.compatible_step_ids_by_workflow }),
      () => active && setResult({ key, byWorkflow: null }),
    );
    return () => {
      active = false;
    };
  }, [open, taskId, taskGeneration, workspaceId, key]);
  const current = result?.key === key ? result : null;
  return { settled: current !== null, byWorkflow: current?.byWorkflow ?? null };
}

function incompatibleIds(
  byWorkflow: Record<string, string[]> | null,
  workflows: readonly { id: string }[],
  selectedWorkflowId: string,
  steps: readonly WorkflowStepDTO[],
) {
  if (!byWorkflow) return { workflows: NO_IDS, steps: NO_IDS };
  const compatibleSteps = new Set(byWorkflow[selectedWorkflowId] ?? []);
  return {
    workflows: new Set(
      workflows.filter((item) => !byWorkflow[item.id]?.length).map((item) => item.id),
    ),
    steps: new Set(steps.filter((step) => !compatibleSteps.has(step.id)).map((step) => step.id)),
  };
}

type Args = {
  open: boolean;
  /** False while the task is loading or an unresolved operation holds its recorded choices. */
  defaultsEnabled: boolean;
  taskId: string | null;
  taskGeneration: string | undefined;
  workspaces: readonly { id: string }[];
};

/**
 * Workspace -> workflow -> step choice. Workflows without a compatible step
 * and incompatible steps are reported for greying out; a level whose
 * selectable options settle to exactly one is pre-selected, starting with the
 * workspace when the form opens.
 */
export function useWorkspaceMoveChoices({
  open,
  defaultsEnabled,
  taskId,
  taskGeneration,
  workspaces,
}: Args) {
  const destination = useChangeWorkflowDestination(open);
  const { selectedWorkspaceId, setSelectedWorkspaceId, changeWorkspace } = useWorkspaceChoice(
    open,
    destination.changeWorkflow,
  );
  const catalog = useChangeWorkflowCatalog(open, selectedWorkspaceId || null);
  const compatibility = useTransferCompatibility(open, taskId, taskGeneration, selectedWorkspaceId);
  const steps = useMemo(() => orderedSteps(destination.snapshot), [destination.snapshot]);
  const incompatible = useMemo(
    () =>
      incompatibleIds(
        compatibility.byWorkflow,
        catalog.workflows,
        destination.selectedWorkflowId,
        steps,
      ),
    [compatibility.byWorkflow, catalog.workflows, destination.selectedWorkflowId, steps],
  );
  // A catalog that has not reloaded yet still lists the previous workspace.
  const catalogCurrent =
    catalog.status === "success" &&
    catalog.workflows.every((workflow) => workflow.workspace_id === selectedWorkspaceId);
  const snapshotCurrent = destination.snapshot?.workflow.id === destination.selectedWorkflowId;

  useSoleChoice(defaultsEnabled, {
    selected: selectedWorkspaceId,
    optionIds: workspaces.map((item) => item.id),
    choose: changeWorkspace,
  });
  useSoleChoice(defaultsEnabled && Boolean(selectedWorkspaceId), {
    selected: destination.selectedWorkflowId,
    optionIds:
      catalogCurrent && compatibility.settled
        ? catalog.workflows
            .filter((item) => !incompatible.workflows.has(item.id))
            .map((item) => item.id)
        : null,
    choose: destination.changeWorkflow,
  });
  useSoleChoice(defaultsEnabled, {
    selected: destination.selectedStepId,
    optionIds:
      snapshotCurrent && compatibility.settled
        ? steps.filter((step) => !incompatible.steps.has(step.id)).map((step) => step.id)
        : null,
    choose: destination.chooseStep,
  });

  return {
    destination,
    catalog,
    selectedWorkspaceId,
    setSelectedWorkspaceId,
    changeWorkspace,
    steps,
    incompatibleWorkflowIds: incompatible.workflows,
    incompatibleStepIds: incompatible.steps,
    /** Every listed workflow lacks a step with the current step's settings. */
    noCompatibleWorkflow:
      catalogCurrent &&
      catalog.workflows.length > 0 &&
      catalog.workflows.every((item) => incompatible.workflows.has(item.id)),
  };
}
