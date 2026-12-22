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
  isWorkflowDirty: boolean;
  workflowSteps: WorkflowStep[];
  savedWorkflowSteps: WorkflowStep[];
  setWorkflowSteps: Dispatch<SetStateAction<WorkflowStep[]>>;
  setSavedWorkflowSteps: Dispatch<SetStateAction<WorkflowStep[]>>;
  mutationGuard: ReturnType<typeof useWorkflowMutationGuard>;
  toast: ReturnType<typeof useToast>["toast"];
  onWorkflowSaved: (params: WorkflowSavedParams) => void;
  onDiscardWorkflow: () => void;
  onDeleteWorkflow: () => Promise<unknown>;
  isSessionConfigResolutionPending?: boolean;
};

function useWorkflowDraftPersistence(args: WorkflowDraftContributorArgs) {
  const { workflow, workflowSteps, savedWorkflowSteps } = args;
  const latestWorkflowRef = useRef(workflow);
  latestWorkflowRef.current = workflow;
  const latestStepsRef = useRef(workflowSteps);
  latestStepsRef.current = workflowSteps;
  const latestSavedStepsRef = useRef(savedWorkflowSteps);
  latestSavedStepsRef.current = savedWorkflowSteps;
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
    applyLocalState: boolean,
  ) =>
    persistWorkflowSnapshot(input, submittedRevision, applyLocalState, {
      latestRevisionRef,
      latestStepsRef,
      saveFailedRef,
      saveProgressRef,
      applyLocal: args,
    });

  const persistSubmittedDraft = (submittedRevision: string | number) =>
    enqueue(() =>
      persistSnapshot(
        { workflow, draftSteps: workflowSteps, savedSteps: savedWorkflowSteps },
        submittedRevision,
        true,
      ),
    );

  const persistBackgroundDraft = (submittedRevision: string | number) => {
    if (submittedRevision !== latestRevisionRef.current) return Promise.resolve();
    return enqueue(async () => {
      if (submittedRevision !== latestRevisionRef.current) return;
      const currentWorkflow = latestWorkflowRef.current;
      if (currentWorkflow.id.startsWith(TEMP_WORKFLOW_PREFIX)) return;
      await persistSnapshot(
        {
          workflow: currentWorkflow,
          draftSteps: latestStepsRef.current,
          savedSteps: latestSavedStepsRef.current,
        },
        submittedRevision,
        false,
      );
    });
  };

  return {
    revision,
    latestRevisionRef,
    persistSubmittedDraft,
    persistBackgroundDraft,
    saveProgressRef,
    saveFailedRef,
  };
}

type WorkflowDraftPersistContext = {
  latestRevisionRef: { current: string };
  latestStepsRef: { current: WorkflowStep[] };
  saveFailedRef: { current: boolean };
  saveProgressRef: { current: ReturnType<typeof createWorkflowDraftSaveProgress> };
  applyLocal: WorkflowDraftContributorArgs;
};

async function persistWorkflowSnapshot(
  input: { workflow: Workflow; draftSteps: WorkflowStep[]; savedSteps: WorkflowStep[] },
  submittedRevision: string | number,
  applyLocalState: boolean,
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
    if (applyLocalState) context.saveFailedRef.current = true;
    throw error;
  }
  if (!applyLocalState) return;
  const unchanged = submittedRevision === context.latestRevisionRef.current;
  const currentSteps = unchanged
    ? result.steps
    : remapWorkflowDraftSteps(
        context.latestStepsRef.current,
        result.workflow.id,
        context.saveProgressRef.current.stepIds,
      );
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

function useWorkflowDraftAutoSave({
  workflowID,
  isDirty,
  canSave,
  revision,
  persistBackgroundDraft,
}: {
  workflowID: string;
  isDirty: boolean;
  canSave: boolean;
  revision: string;
  persistBackgroundDraft: (revision: string | number) => Promise<void>;
}) {
  const backgroundPersistRef = useRef(persistBackgroundDraft);
  backgroundPersistRef.current = persistBackgroundDraft;
  const autoSavedRevisionRef = useRef<string | number | null>(null);
  const [autoSavedRevision, setAutoSavedRevision] = useState<string | number | null>(null);
  const mountedRef = useRef(true);
  useEffect(
    () => () => {
      mountedRef.current = false;
    },
    [],
  );
  useEffect(() => {
    if (!isDirty || !canSave || workflowID.startsWith(TEMP_WORKFLOW_PREFIX)) return;
    if (autoSavedRevisionRef.current === revision) return;
    const timeout = window.setTimeout(() => {
      void backgroundPersistRef
        .current(revision)
        .then(() => {
          autoSavedRevisionRef.current = revision;
          if (mountedRef.current) setAutoSavedRevision(revision);
        })
        .catch(() => undefined);
    }, 600);
    return () => window.clearTimeout(timeout);
  }, [canSave, isDirty, revision, workflowID]);
  return isDirty && autoSavedRevision === revision;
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
  const invalidSessionTargets = hasInvalidWorkflowSessionTargets(workflowSteps);
  const isDirty = args.isWorkflowDirty || stepsDirty;
  const canSave =
    workflow.name.trim().length > 0 && !isSessionConfigResolutionPending && !invalidSessionTargets;
  const autoSaved = useWorkflowDraftAutoSave({
    workflowID: workflow.id,
    isDirty,
    canSave,
    revision: persistence.revision,
    persistBackgroundDraft: persistence.persistBackgroundDraft,
  });

  useSettingsSaveContributor({
    id: `workflow:${workflow.id}`,
    order: 100,
    revision: persistence.revision,
    isDirty,
    autoSaved,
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
    discard: async (submittedRevision) => {
      const persistedDraft = persistence.saveProgressRef.current.workflow;
      if (workflow.id.startsWith(TEMP_WORKFLOW_PREFIX) && persistedDraft) {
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
      args.setWorkflowSteps(savedWorkflowSteps);
      args.onDiscardWorkflow();
    },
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
