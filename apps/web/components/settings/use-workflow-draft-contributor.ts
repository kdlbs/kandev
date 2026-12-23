"use client";

import { useEffect, useRef, useState } from "react";
import type { Dispatch, SetStateAction } from "react";
import { deleteWorkflowAction } from "@/app/actions/workspaces";
import { t } from "@/lib/i18n";
import type { Workflow, WorkflowStep } from "@/lib/types/http";
import { useToast } from "@/components/toast-provider";
import { SettingsSaveCancelledError, useSettingsSaveContributor } from "./settings-save-provider";
import {
  areStepDraftsEqual,
  createWorkflowDraftSaveProgress,
  persistWorkflowDraft,
  remapWorkflowDraftSteps,
} from "./workflow-card-actions";
import type { useWorkflowMutationGuard } from "./workflow-mutation-guard";
import { hasInvalidWorkflowSessionTargets } from "./workflow-session-target-validation";

const TEMP_WORKFLOW_PREFIX = "temp-workflow-";

function workflowSaveInvalidReason(
  workflowName: string,
  modelConfigResolutionPending: boolean,
  invalidSessionTargets: boolean,
  translate: (key: string) => string,
): string | undefined {
  if (!workflowName.trim()) return translate("workflows:workflowNameIsRequired");
  if (modelConfigResolutionPending) return translate("agents:resolvingModelOptions");
  if (invalidSessionTargets) return translate("workflows:workflowSessionTargetMustBeRepaired");
  return undefined;
}

type WorkflowSavedParams = {
  clientWorkflow: Workflow;
  submittedWorkflow: Workflow;
  savedWorkflow: Workflow;
  currentSteps: WorkflowStep[];
  savedSteps: WorkflowStep[];
  finalizeIdentity: boolean;
};

type WorkflowDraftContributorArgs = {
  workflow: Workflow;
  savedWorkflow?: Workflow;
  isWorkflowDirty: boolean;
  workflowSteps: WorkflowStep[];
  savedWorkflowSteps: WorkflowStep[];
  setWorkflowSteps: Dispatch<SetStateAction<WorkflowStep[]>>;
  setSavedWorkflowSteps: Dispatch<SetStateAction<WorkflowStep[]>>;
  mutationGuard: ReturnType<typeof useWorkflowMutationGuard>;
  toast: ReturnType<typeof useToast>["toast"];
  onWorkflowSaved: (params: WorkflowSavedParams) => void;
  onDiscardWorkflow: (savedWorkflow?: Workflow) => void;
  onDeleteWorkflow: () => Promise<unknown>;
  isSessionConfigResolutionPending?: boolean;
};

// A newly loaded baseline takes effect in the same render that compares the draft.
function usePersistedBaseline<T>(saved: T | undefined, initial: T) {
  const lastInput = useRef(saved);
  const baseline = useRef(saved ?? initial);
  if (saved !== lastInput.current) {
    lastInput.current = saved;
    if (saved !== undefined) baseline.current = saved;
  }
  return baseline;
}

function useWorkflowDraftPersistence(args: WorkflowDraftContributorArgs) {
  const { workflow, savedWorkflow, workflowSteps, savedWorkflowSteps } = args;
  const latestWorkflowRef = useRef(workflow);
  latestWorkflowRef.current = workflow;
  const latestStepsRef = useRef(workflowSteps);
  latestStepsRef.current = workflowSteps;
  const latestSavedStepsRef = usePersistedBaseline(savedWorkflowSteps, savedWorkflowSteps);
  const latestSavedWorkflowRef = usePersistedBaseline(savedWorkflow, workflow);
  const saveProgressRef = useRef(createWorkflowDraftSaveProgress());
  const saveFailedRef = useRef(false);
  const saveQueueRef = useRef<Promise<void>>(Promise.resolve());
  const revision = JSON.stringify({
    workflow: [
      workflow.name,
      workflow.description ?? "",
      workflow.prompt ?? "",
      workflow.agent_profile_id ?? "",
      Boolean(workflow.auto_approve_fork_ci),
    ],
    steps: workflowSteps,
  });
  const latestRevisionRef = useRef(revision);
  latestRevisionRef.current = revision;

  const enqueue = <T>(operation: () => Promise<T>): Promise<T> => {
    const run = saveQueueRef.current.then(operation, operation);
    saveQueueRef.current = run.then(
      () => undefined,
      () => undefined,
    );
    return run;
  };

  const persistSnapshot = (
    input: { workflow: Workflow; draftSteps: WorkflowStep[]; savedSteps: WorkflowStep[] },
    submittedRevision: string | number,
    explicit: boolean,
  ) =>
    persistWorkflowSnapshot(input, submittedRevision, explicit, {
      latestRevisionRef,
      latestStepsRef,
      latestSavedStepsRef,
      latestSavedWorkflowRef,
      saveFailedRef,
      saveProgressRef,
      applyLocal: args,
    });

  const persistSubmittedDraft = (submittedRevision: string | number) =>
    enqueue(() =>
      persistSnapshot(
        {
          workflow,
          draftSteps: workflowSteps,
          savedSteps: latestSavedStepsRef.current,
        },
        submittedRevision,
        true,
      ),
    );

  const persistBackgroundDraft = (submittedRevision: string | number): Promise<boolean> => {
    if (submittedRevision !== latestRevisionRef.current) return Promise.resolve(false);
    return enqueue(async () => {
      if (submittedRevision !== latestRevisionRef.current) return false;
      const currentWorkflow = latestWorkflowRef.current;
      if (currentWorkflow.id.startsWith(TEMP_WORKFLOW_PREFIX)) return false;
      await persistSnapshot(
        {
          workflow: currentWorkflow,
          draftSteps: latestStepsRef.current,
          savedSteps: latestSavedStepsRef.current,
        },
        submittedRevision,
        false,
      );
      return true;
    });
  };

  return {
    revision,
    latestRevisionRef,
    latestStepsRef,
    latestSavedStepsRef,
    latestSavedWorkflowRef,
    saveQueueRef,
    persistSubmittedDraft,
    persistBackgroundDraft,
    saveProgressRef,
    saveFailedRef,
  };
}

type WorkflowDraftPersistContext = {
  latestRevisionRef: { current: string };
  latestStepsRef: { current: WorkflowStep[] };
  latestSavedStepsRef: { current: WorkflowStep[] };
  latestSavedWorkflowRef: { current: Workflow };
  saveFailedRef: { current: boolean };
  saveProgressRef: { current: ReturnType<typeof createWorkflowDraftSaveProgress> };
  applyLocal: WorkflowDraftContributorArgs;
};

async function persistWorkflowSnapshot(
  input: { workflow: Workflow; draftSteps: WorkflowStep[]; savedSteps: WorkflowStep[] },
  submittedRevision: string | number,
  explicit: boolean,
  context: WorkflowDraftPersistContext,
) {
  let result: Awaited<ReturnType<typeof persistWorkflowDraft>>;
  try {
    result = await persistWorkflowDraft({
      workflow: input.workflow,
      draftSteps: input.draftSteps,
      savedSteps: input.savedSteps,
      progress: context.saveProgressRef.current,
    });
    context.saveFailedRef.current = false;
  } catch (error) {
    if (explicit) context.saveFailedRef.current = true;
    throw error;
  }
  // Every acknowledged write advances the persisted baseline so reverting to an
  // earlier value is still a change. Background saves leave the explicit-save
  // baseline and draft UI intact until the user confirms Save or resets.
  context.latestSavedStepsRef.current = result.steps;
  context.latestSavedWorkflowRef.current = result.workflow;
  if (!explicit) return;
  const unchanged = submittedRevision === context.latestRevisionRef.current;
  const currentSteps = unchanged
    ? result.steps
    : remapWorkflowDraftSteps(
        context.latestStepsRef.current,
        result.workflow.id,
        context.saveProgressRef.current.stepIds,
      );
  context.latestStepsRef.current = currentSteps;
  context.applyLocal.setSavedWorkflowSteps(result.steps);
  context.applyLocal.setWorkflowSteps(currentSteps);
  context.applyLocal.onWorkflowSaved({
    clientWorkflow: input.workflow,
    submittedWorkflow: input.workflow,
    savedWorkflow: result.workflow,
    currentSteps,
    savedSteps: result.steps,
    finalizeIdentity: unchanged,
  });
}

function workflowMetadataMatchesPersisted(current: Workflow, persisted: Workflow): boolean {
  return (
    current.name === persisted.name &&
    (current.description ?? "") === (persisted.description ?? "") &&
    (current.prompt ?? "") === (persisted.prompt ?? "") &&
    (current.agent_profile_id ?? "") === (persisted.agent_profile_id ?? "") &&
    Boolean(current.auto_approve_fork_ci) === Boolean(persisted.auto_approve_fork_ci)
  );
}

type WorkflowAutoSaveState = {
  inFlight: number;
  baselineVersion: number;
  acknowledgedRevision: string | number | null;
};

function useWorkflowDraftAutoSave({
  workflowID,
  isDirty,
  canSave,
  isBaselineCurrent,
  revision,
  persistBackgroundDraft,
}: {
  workflowID: string;
  isDirty: boolean;
  canSave: boolean;
  isBaselineCurrent: boolean;
  revision: string;
  persistBackgroundDraft: (revision: string | number) => Promise<boolean>;
}) {
  const backgroundPersistRef = useRef(persistBackgroundDraft);
  backgroundPersistRef.current = persistBackgroundDraft;
  const inFlightRef = useRef(0);
  const acknowledgedRevisionRef = useRef<string | number | null>(null);
  const failedRevisionRef = useRef<string | number | null>(null);
  const [autoSaveState, setAutoSaveState] = useState<WorkflowAutoSaveState>({
    inFlight: 0,
    baselineVersion: 0,
    acknowledgedRevision: null,
  });
  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);
  useEffect(() => {
    if (
      !isDirty ||
      !canSave ||
      workflowID.startsWith(TEMP_WORKFLOW_PREFIX) ||
      inFlightRef.current > 0 ||
      acknowledgedRevisionRef.current === revision ||
      failedRevisionRef.current === revision
    ) {
      return;
    }
    const timeout = window.setTimeout(() => {
      inFlightRef.current += 1;
      if (mountedRef.current) {
        setAutoSaveState((previous) => ({
          ...previous,
          inFlight: inFlightRef.current,
        }));
      }
      void backgroundPersistRef
        .current(revision)
        .then((saved) => {
          if (!saved) return;
          failedRevisionRef.current = null;
          acknowledgedRevisionRef.current = revision;
        })
        .catch(() => {
          failedRevisionRef.current = revision;
        })
        .finally(() => {
          inFlightRef.current = Math.max(0, inFlightRef.current - 1);
          if (!mountedRef.current) return;
          setAutoSaveState((previous) => ({
            inFlight: inFlightRef.current,
            baselineVersion: previous.baselineVersion + 1,
            acknowledgedRevision: acknowledgedRevisionRef.current,
          }));
        });
    }, 600);
    return () => window.clearTimeout(timeout);
  }, [autoSaveState.baselineVersion, canSave, isDirty, revision, workflowID]);
  const isPersisting = autoSaveState.inFlight > 0 || inFlightRef.current > 0;
  return {
    autoSaved:
      isDirty &&
      !isPersisting &&
      autoSaveState.acknowledgedRevision === revision &&
      isBaselineCurrent,
    isPersisting,
  };
}

function useWorkflowDraftRemoval(
  workflowID: string,
  saveProgressRef: { current: ReturnType<typeof createWorkflowDraftSaveProgress> },
  onDeleteWorkflow: () => Promise<unknown>,
) {
  const removingDraftRef = useRef(false);
  const [isRemovingDraft, setIsRemovingDraft] = useState(false);
  const removeDraftWorkflow = async () => {
    if (removingDraftRef.current) return;
    removingDraftRef.current = true;
    setIsRemovingDraft(true);
    try {
      const persistedDraft = saveProgressRef.current.workflow;
      if (workflowID.startsWith(TEMP_WORKFLOW_PREFIX) && persistedDraft) {
        await deleteWorkflowAction(persistedDraft.id);
      }
      await onDeleteWorkflow();
    } finally {
      removingDraftRef.current = false;
      setIsRemovingDraft(false);
    }
  };
  return { removeDraftWorkflow, isRemovingDraft };
}

type WorkflowDraftPersistence = ReturnType<typeof useWorkflowDraftPersistence>;

async function discardWorkflowDraft(
  args: WorkflowDraftContributorArgs,
  persistence: WorkflowDraftPersistence,
  submittedRevision?: string | number,
): Promise<void> {
  // Wait for any acknowledged background save so reset restores the latest
  // persisted baseline rather than a stale prop snapshot.
  await persistence.saveQueueRef.current;
  const persistedDraft = persistence.saveProgressRef.current.workflow;
  if (args.workflow.id.startsWith(TEMP_WORKFLOW_PREFIX) && persistedDraft) {
    await deleteWorkflowAction(persistedDraft.id);
  } else if (persistence.saveFailedRef.current) {
    throw new Error(t("workflows:retryPartialSaveBeforeLeaving"));
  }
  if (
    submittedRevision !== undefined &&
    !Object.is(submittedRevision, persistence.latestRevisionRef.current)
  ) {
    return;
  }
  const isTemp = args.workflow.id.startsWith(TEMP_WORKFLOW_PREFIX);
  const baselineSteps = isTemp ? args.savedWorkflowSteps : persistence.latestSavedStepsRef.current;
  const baselineWorkflow = isTemp ? undefined : persistence.latestSavedWorkflowRef.current;
  persistence.latestStepsRef.current = baselineSteps;
  if (!isTemp) persistence.latestSavedStepsRef.current = baselineSteps;
  args.setSavedWorkflowSteps(baselineSteps);
  args.setWorkflowSteps(baselineSteps);
  args.onDiscardWorkflow(baselineWorkflow);
}

export function useWorkflowDraftContributor(args: WorkflowDraftContributorArgs) {
  const {
    workflow,
    workflowSteps,
    savedWorkflowSteps,
    mutationGuard,
    toast,
    isSessionConfigResolutionPending = false,
  } = args;
  const persistence = useWorkflowDraftPersistence(args);
  const stepsDirty = !areStepDraftsEqual(workflowSteps, savedWorkflowSteps);
  const persistedStepsDirty = !areStepDraftsEqual(
    workflowSteps,
    persistence.latestSavedStepsRef.current,
  );
  const persistedWorkflowDirty = !workflowMetadataMatchesPersisted(
    workflow,
    persistence.latestSavedWorkflowRef.current,
  );
  const isBaselineCurrent = !persistedStepsDirty && !persistedWorkflowDirty;
  const invalidSessionTargets = hasInvalidWorkflowSessionTargets(workflowSteps);
  const draftDirty =
    args.isWorkflowDirty || stepsDirty || persistedStepsDirty || persistedWorkflowDirty;
  const canSave =
    workflow.name.trim().length > 0 && !isSessionConfigResolutionPending && !invalidSessionTargets;
  const autoSave = useWorkflowDraftAutoSave({
    workflowID: workflow.id,
    isDirty: draftDirty,
    canSave,
    isBaselineCurrent,
    revision: persistence.revision,
    persistBackgroundDraft: persistence.persistBackgroundDraft,
  });
  const isDirty = draftDirty || autoSave.isPersisting;

  useSettingsSaveContributor({
    id: `workflow:${workflow.id}`,
    order: 100,
    revision: persistence.revision,
    isDirty,
    autoSaved: autoSave.autoSaved,
    canSave,
    invalidReason: workflowSaveInvalidReason(
      workflow.name,
      isSessionConfigResolutionPending,
      invalidSessionTargets,
      t,
    ),
    save: async (submittedRevision) => {
      if (!workflow.id.startsWith(TEMP_WORKFLOW_PREFIX)) {
        await persistence.persistSubmittedDraft(submittedRevision);
        return;
      }
      let guardReturned = false;
      let operationStarted = false;
      await mutationGuard.guardMutation({
        baselineSteps: [],
        proposedSteps: workflowSteps,
        intent: "create",
        operation: async () => {
          operationStarted = true;
          try {
            await persistence.persistSubmittedDraft(submittedRevision);
          } catch (error) {
            if (!guardReturned) throw error;
            toast({
              title: t("workflows:failedToSaveWorkflowChanges"),
              description: error instanceof Error ? error.message : t("common:requestFailed"),
              variant: "error",
            });
          }
        },
      });
      guardReturned = true;
      if (!operationStarted) throw new SettingsSaveCancelledError();
    },
    discard: (submittedRevision) => discardWorkflowDraft(args, persistence, submittedRevision),
  });

  const { removeDraftWorkflow, isRemovingDraft } = useWorkflowDraftRemoval(
    workflow.id,
    persistence.saveProgressRef,
    args.onDeleteWorkflow,
  );

  return {
    hasUnsavedChanges: isDirty,
    removeDraftWorkflow,
    isRemovingDraft,
  };
}
