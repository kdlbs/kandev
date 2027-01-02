"use client";

import { useTriggerTypeMetadata } from "@/hooks/use-automation-trigger-types";

import { findTriggerInfo } from "./plugin-condition";

import { useState, useEffect, useCallback, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { t } from "@/lib/i18n";
import { useRouter } from "@/lib/routing/client-router";
import { runWithNavigationBlockerBypassed } from "@/lib/routing/navigation-guard";
import { toast } from "@/lib/toast/sonner";
import { Separator } from "@kandev/ui/separator";
import { useAppStore } from "@/components/state-provider";
import { getMultiRepoExecutorDisabledReason } from "@/components/task-create-dialog-multi-repo-guard";
import { useAutomations } from "@/hooks/domains/settings/use-automations";
import { getAutomation } from "@/lib/api/domains/automation-api";
import type {
  Automation,
  TriggerType,
  AutomationTrigger,
  TriggerTypeInfo,
} from "@/lib/types/automation";
import { RunsSection } from "./runs-section";
import {
  type CreatedWebhookDetails,
  type FormState,
  DEFAULT_RETRY_POLICY,
  normalizeRetryPolicyForTaskMode,
  automationDraftRevision,
} from "./automation-payload";
import { resolveExecutorType } from "./automation-repository-selection";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { useAutomationTriggerDrafts } from "./automation-trigger-drafts";
import { useSaveHandler, type SaveHandlerOpts } from "./automation-editor-save";
import type { AutomationCredentialError } from "./automation-credential-error";
import { AutomationDeleteConfirmDialog } from "./automation-delete-confirm-dialog";
import { useAutomationMCPReconciliation } from "@/hooks/domains/settings/use-automation-mcp-reconciliation";
import { useAutomationPluginTools } from "@/hooks/domains/settings/use-automation-plugin-tools";
import {
  CreatedWebhookDialogHost,
  EditorFooter,
  isAutomationFieldDirty,
  NameField,
  WhenSection,
} from "./automation-editor-sections";
import {
  AgentSection,
  DestinationSection,
  FailureSection,
  InstructionsSection,
  RepeatRunsSection,
} from "./automation-editor-groups";

type AutomationEditorProps = {
  workspaceId: string;
  automationId: string | null; // null = create mode
};

// The seeded prompt is persisted on the automation and sent to the agent
// verbatim, and it is compared with `===` in useAutoPromptUpdate to decide
// whether the user has edited it. Both make it protocol, not copy — the same
// call the Jira (#2177), Linear (#2179) and Sentry (#2182) migrations made.
// i18n-exempt: persisted prompt, sent to the agent and compared with ===. See the comment above.
const DEFAULT_PROMPT = "Run scheduled automation.\n\nTrigger: {{trigger.type}}";

const defaultForm: FormState = {
  name: "",
  description: "",
  workflowId: "",
  workflowStepId: "",
  agentProfileId: "",
  executorProfileId: "",
  repositorySelections: [],
  prompt: DEFAULT_PROMPT,
  taskTitleTemplate: "",
  enabled: true,
  maxConcurrentRuns: 1,
  continuationPolicy: "new_task",
  followUpPrompt: "",
  prContinuationStepId: "",
  prMergedAction: "keep",
  prClosedAction: "keep",
  taskMode: "automation_run",
  managedDestination: undefined,
  repositoryMode: "none",
  retryPolicy: DEFAULT_RETRY_POLICY,
  pluginTools: [],
  personalCredentialBindings: [],
};
/**
 * Initialize an editor draft from persisted settings, including the current MCP selection revision.
 */
function formFromAutomation(a: Automation): FormState {
  return {
    name: a.name,
    description: a.description,
    workflowId: a.workflow_id,
    workflowStepId: "",
    agentProfileId: a.agent_profile_id,
    executorProfileId: a.executor_profile_id,
    taskMode: a.task_mode ?? "automation_run",
    managedDestination: a.managed_destination,
    repositoryMode: (a.repositories?.length ?? a.repository_ids.length) > 0 ? "selected" : "none",
    repositorySelections: (
      a.repositories ?? a.repository_ids.map((id) => ({ repository_id: id, base_branch: "" }))
    ).map((repository, index) => ({
      kind: "registered" as const,
      id: repository.repository_id,
      branch: repository.base_branch,
      key: `automation-repository-${index}`,
    })),
    prompt: a.prompt || DEFAULT_PROMPT,
    taskTitleTemplate: a.task_title_template ?? "",
    enabled: a.enabled,
    maxConcurrentRuns: a.max_concurrent_runs,
    continuationPolicy: a.continuation_policy ?? "new_task",
    ...prContinuationFormFields(a),
    retryPolicy: a.retry_policy ?? DEFAULT_RETRY_POLICY,
    pluginTools: a.plugin_tools ?? [],
    personalCredentialBindings: (a.credential_choices ?? []).flatMap((choice) =>
      choice.kind === "personal" && choice.profile_id && choice.secret_id
        ? [{ profile_id: choice.profile_id, key: choice.key, secret_id: choice.secret_id }]
        : [],
    ),
    mcpSelection: a.mcp_selection,
    mcpSelectionRevision: a.mcp_selection_revision ?? 0,
  };
}

/** Initialize per-PR options, defaulting fields an older server omits. */
function prContinuationFormFields(
  a: Automation,
): Pick<
  FormState,
  "followUpPrompt" | "prContinuationStepId" | "prMergedAction" | "prClosedAction"
> {
  return {
    followUpPrompt: a.follow_up_prompt ?? "",
    prContinuationStepId: a.pr_continuation_step_id ?? "",
    prMergedAction: a.pr_merged_action ?? "keep",
    prClosedAction: a.pr_closed_action ?? "keep",
  };
}

/** Returns the condition type from the current triggers (the non-scheduled, non-webhook trigger). */
function getConditionType(triggers: AutomationTrigger[]): TriggerType | null {
  const condition = triggers.find((t) => t.type !== "scheduled" && t.type !== "webhook");
  return condition?.type ?? null;
}

/** Checks if the prompt matches any known default prompt from the trigger types. */
function isDefaultPrompt(prompt: string, triggerTypes: TriggerTypeInfo[]): boolean {
  return triggerTypes.some((t) => t.default_prompt === prompt);
}

/** Loads an existing automation on mount and populates form + trigger state. */
type LoadAutomationOpts = {
  automationId: string | null;
  workspaceId: string;
  setForm: React.Dispatch<React.SetStateAction<FormState>>;
  loadTriggers: (triggers: AutomationTrigger[]) => void;
  onLoaded: (form: FormState, triggers: AutomationTrigger[], automation: Automation) => void;
  router: ReturnType<typeof useRouter>;
};

function useLoadAutomation(opts: LoadAutomationOpts) {
  const { automationId, workspaceId, setForm, loadTriggers, onLoaded, router } = opts;
  useEffect(() => {
    if (!automationId) return;
    getAutomation(automationId)
      .then((a) => {
        const loadedForm = formFromAutomation(a);
        const loadedTriggers = a.triggers ?? [];
        setForm({
          ...loadedForm,
          retryPolicy: normalizeRetryPolicyForTaskMode(loadedForm.taskMode, loadedForm.retryPolicy),
        });
        loadTriggers(loadedTriggers);
        onLoaded(loadedForm, loadedTriggers, a);
      })
      .catch(() => {
        router.push(`/settings/workspaces/${workspaceId}/automations`);
      });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [automationId]);
}

function useConditionMetadata(triggers: AutomationTrigger[], triggerTypes: TriggerTypeInfo[]) {
  const conditionType = getConditionType(triggers);
  const activeTriggerInfo = useMemo(
    () =>
      findTriggerInfo(
        triggers.find((trigger) => trigger.type === conditionType),
        triggerTypes,
      ),
    [triggerTypes, conditionType, triggers],
  );
  return {
    conditionType,
    placeholders: activeTriggerInfo?.placeholders ?? [],
    defaultTaskTitle: activeTriggerInfo?.default_task_title ?? "",
    activeTriggerInfo,
  };
}

// useSupportsMultiRepo mirrors ConfigSection's own capability check (see
// resolveExecutorType) so the save handler can enforce the same
// single-repository invariant the picker renders — see
// normalizeRepositorySelections for why this can't be skipped.
function useSupportsMultiRepo(executorProfileId: string): boolean {
  const executors = useAppStore((state) => state.executors.items);
  return (
    getMultiRepoExecutorDisabledReason(resolveExecutorType(executors, executorProfileId)) === null
  );
}

function useAutoPromptUpdate(
  activeTriggerInfo: TriggerTypeInfo | undefined,
  conditionType: TriggerType | null,
  triggerTypes: TriggerTypeInfo[],
  setForm: React.Dispatch<React.SetStateAction<FormState>>,
) {
  useEffect(() => {
    if (!activeTriggerInfo) return;
    setForm((prev) => {
      if (isDefaultPrompt(prev.prompt, triggerTypes) || prev.prompt === DEFAULT_PROMPT) {
        return { ...prev, prompt: activeTriggerInfo.default_prompt };
      }
      return prev;
    });
  }, [conditionType, activeTriggerInfo, triggerTypes, setForm]);
}

function useAutomationSaveContributor(options: {
  isNew: boolean;
  currentId: string | null;
  revision: string;
  savedRevision: string;
  canSave: boolean;
  invalidFields: Array<{ elementId: string; message: string }>;
  save: () => Promise<void>;
  discard: () => void;
}) {
  const { isNew, currentId, revision, savedRevision, canSave, invalidFields, save, discard } =
    options;
  useSettingsSaveContributor({
    id: `automation:${currentId ?? "new"}`,
    revision,
    isDirty: isNew || revision !== savedRevision,
    canSave,
    invalidFields,
    save,
    discard,
  });
}

function useRemoveAutomation(
  currentId: string | null,
  workspaceId: string,
  remove: (id: string) => Promise<unknown>,
  router: ReturnType<typeof useRouter>,
  onError: (error: unknown) => void,
) {
  return async () => {
    if (!currentId) return;
    try {
      await remove(currentId);
      runWithNavigationBlockerBypassed(() =>
        router.push(`/settings/workspaces/${workspaceId}/automations`),
      );
    } catch (error) {
      onError(error);
      throw error;
    }
  };
}

type AutomationPersistenceOptions = SaveHandlerOpts & {
  savedRevision: string;
  discard: () => void;
  remove: (id: string) => Promise<unknown>;
};

function automationCanSave(form: FormState) {
  return (
    form.name.trim().length > 0 &&
    (form.taskMode !== "normal_task" || form.workflowId.trim().length > 0) &&
    (form.taskMode !== "managed_conversation" ||
      Boolean(form.managedDestination?.plugin_id && form.managedDestination?.instance_key)) &&
    (form.taskMode === "managed_conversation" ||
      form.repositorySelections.every(
        (selection) => selection.kind !== "none" && Boolean(selection.branch?.trim()),
      ))
  );
}

function automationInvalidFields(
  form: FormState,
  translate: (key: string) => string,
): Array<{ elementId: string; message: string }> {
  const message = translate("automations:completeRequiredFields");
  const fields: Array<{ elementId: string; message: string }> = [];
  if (!form.name.trim()) fields.push({ elementId: "automation-name", message });
  if (form.taskMode === "normal_task" && !form.workflowId.trim()) {
    fields.push({ elementId: "automation-workflow", message });
  }
  if (
    form.taskMode === "managed_conversation" &&
    !(form.managedDestination?.plugin_id && form.managedDestination?.instance_key)
  ) {
    fields.push({ elementId: "managed-conversation-destination", message });
  }
  if (
    form.taskMode !== "managed_conversation" &&
    form.repositorySelections.length > 0 &&
    !form.repositorySelections.every(
      (selection) => selection.kind !== "none" && Boolean(selection.branch?.trim()),
    )
  ) {
    fields.push({ elementId: "automation-repositories", message });
  }
  return fields;
}

function useAutomationPersistence(options: AutomationPersistenceOptions) {
  const handleSave = useSaveHandler(options);
  const handleRemove = useRemoveAutomation(
    options.currentId,
    options.workspaceId,
    options.remove,
    options.router,
    (error) =>
      toast.error(t("automations:failedToDeleteAutomation"), {
        // An Error message here is an API diagnostic and stays English; the
        // fallback for a missing payload is copy.
        description: error instanceof Error ? error.message : t("common:requestFailed"),
      }),
  );
  const { t: translate } = useTranslation();
  const invalidFields = automationInvalidFields(options.form, translate);
  const canSave = invalidFields.length === 0 && automationCanSave(options.form);
  useAutomationSaveContributor({
    isNew: options.isNew,
    currentId: options.currentId,
    revision: automationRevision(options.form, options.triggerActions.allTriggers),
    savedRevision: options.savedRevision,
    canSave,
    invalidFields,
    save: handleSave,
    discard: options.discard,
  });
  return { handleRemove };
}

function useEditorDirtyState(
  isNew: boolean,
  savedForm: FormState,
  triggerActions: ReturnType<typeof useAutomationTriggerDrafts>,
) {
  const dirtyBaseline = isNew ? defaultForm : savedForm;
  const triggersDirty =
    triggerRevision(triggerActions.allTriggers) !==
    triggerRevision(triggerActions.baselineTriggers);
  return { dirtyBaseline, triggersDirty };
}

function AutomationDeleteControls({
  saving,
  isNew,
  automationName,
  onDelete,
}: {
  saving: boolean;
  isNew: boolean;
  automationName: string;
  onDelete: () => Promise<void>;
}) {
  const [confirmationOpen, setConfirmationOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const handleConfirm = useCallback(async () => {
    if (deleting) return;
    setDeleting(true);
    try {
      await onDelete();
    } catch {
      // onDelete already reports the deletion error to the user.
      return false;
    } finally {
      setDeleting(false);
    }
  }, [deleting, onDelete]);

  return (
    <>
      <EditorFooter
        saving={saving || deleting}
        isNew={isNew}
        onDelete={() => setConfirmationOpen(true)}
      />
      <AutomationDeleteConfirmDialog
        open={confirmationOpen}
        automationName={automationName}
        isDeleting={deleting}
        onOpenChange={(open) => {
          if (!deleting) setConfirmationOpen(open);
        }}
        onConfirm={handleConfirm}
      />
    </>
  );
}

/**
 * Keep MCP choices and their saved revision with the automation draft throughout save and
 * conflict recovery.
 */
// eslint-disable-next-line max-lines-per-function -- The editor coordinates its form, trigger, settings-save, and deletion lifecycles.
export function AutomationEditor({ workspaceId, automationId }: AutomationEditorProps) {
  const router = useRouter();
  const { create, update, remove } = useAutomations(workspaceId);
  const [form, setForm] = useState<FormState>(defaultForm);
  const [saving, setSaving] = useState(false);
  const [credentialError, setCredentialError] = useState<AutomationCredentialError | null>(null);
  const [currentId, setCurrentId] = useState<string | null>(automationId);
  const [createdWebhook, setCreatedWebhook] = useState<CreatedWebhookDetails | null>(null);
  const isNew = currentId === null;
  const triggerActions = useAutomationTriggerDrafts(currentId);
  const [savedForm, setSavedForm] = useState(defaultForm);
  const [savedAutomation, setSavedAutomation] = useState<Automation | null>(null);
  const mcpReconciliation = useAutomationMCPReconciliation(
    workspaceId,
    currentId,
    setForm,
    setSavedForm,
  );
  const triggerTypes = useTriggerTypeMetadata(workspaceId);
  const pluginToolOptions = useAutomationPluginTools(
    workspaceId,
    form.taskMode === "automation_run",
  );

  const { placeholders, defaultTaskTitle, activeTriggerInfo, conditionType } = useConditionMetadata(
    triggerActions.allTriggers,
    triggerTypes,
  );
  useAutoPromptUpdate(activeTriggerInfo, conditionType, triggerTypes, setForm);
  const supportsMultiRepo = useSupportsMultiRepo(form.executorProfileId);
  useLoadAutomation({
    automationId,
    workspaceId,
    setForm,
    loadTriggers: triggerActions.loadTriggers,
    onLoaded: (loadedForm, _loadedTriggers, automation) => {
      setSavedForm(loadedForm);
      setSavedAutomation(automation);
    },
    router,
  });

  const updateField = useCallback(<K extends keyof FormState>(key: K, value: FormState[K]) => {
    setCredentialError(null);
    setForm((prev) => {
      const next = { ...prev, [key]: value };
      if (key === "taskMode") {
        return {
          ...next,
          retryPolicy: normalizeRetryPolicyForTaskMode(next.taskMode, prev.retryPolicy),
        };
      }
      return next;
    });
  }, []);

  const handleCredentialValidationFailed = useCallback(
    (error: AutomationCredentialError | null) => {
      setCredentialError(error);
      if (!error || typeof document === "undefined") return;
      window.requestAnimationFrame(() => {
        const field = document.querySelector<HTMLElement>(
          `[data-credential-field="${error.target}"]`,
        );
        if (!field) return;
        field.scrollIntoView?.({ behavior: "smooth", block: "center" });
        field
          .querySelector<HTMLElement>("button, input, [tabindex]")
          ?.focus({ preventScroll: true });
      });
    },
    [],
  );

  const discard = useCallback(() => {
    setCredentialError(null);
    setForm(isNew ? defaultForm : savedForm);
    triggerActions.discardDrafts();
  }, [isNew, savedForm, triggerActions]);
  const savedRevision = automationRevision(savedForm, triggerActions.baselineTriggers);
  const { handleRemove } = useAutomationPersistence({
    isNew,
    workspaceId,
    form,
    savedForm,
    currentId,
    supportsMultiRepo,
    create,
    update,
    setSaving,
    setCurrentId,
    setForm,
    setCreatedWebhook,
    triggerActions,
    router,
    savedRevision,
    discard,
    remove,
    onSaved: (nextSavedForm, _triggers, automation) => {
      setSavedForm(nextSavedForm);
      if (automation) setSavedAutomation(automation);
      mcpReconciliation.saved();
    },
    onMCPSelectionSaveFailed: mcpReconciliation.failed,
    onCredentialValidationFailed: handleCredentialValidationFailed,
    onPluginToolsSaveFailed: pluginToolOptions.reload,
  });
  const { dirtyBaseline, triggersDirty } = useEditorDirtyState(isNew, savedForm, triggerActions);

  return (
    <div className="max-w-3xl space-y-6" data-testid="automation-editor">
      <NameField
        value={form.name}
        enabled={form.enabled}
        isDirty={isAutomationFieldDirty(form, dirtyBaseline, "name")}
        enabledIsDirty={isAutomationFieldDirty(form, dirtyBaseline, "enabled")}
        onChange={(v) => updateField("name", v)}
        onEnabledChange={(v) => updateField("enabled", v)}
      />
      <Separator />
      <WhenSection
        triggerActions={triggerActions}
        triggerTypes={triggerTypes}
        currentId={currentId}
        workspaceId={workspaceId}
        savedTriggers={triggerActions.baselineTriggers}
        isDirty={triggersDirty}
      />
      <Separator />
      <DestinationSection
        form={form}
        savedForm={dirtyBaseline}
        workspaceId={workspaceId}
        updateField={updateField}
      />
      <RepeatRunsSection
        form={form}
        savedForm={dirtyBaseline}
        updateField={updateField}
        hasPRTrigger={triggerActions.allTriggers.some((trigger) => trigger.type === "github_pr")}
      />
      <InstructionsSection
        form={form}
        savedForm={dirtyBaseline}
        updateField={updateField}
        placeholders={placeholders}
        defaultTaskTitle={defaultTaskTitle}
      />
      <AgentSection
        form={form}
        savedForm={dirtyBaseline}
        workspaceId={workspaceId}
        supportsMultiRepo={supportsMultiRepo}
        updateField={updateField}
        mcp={mcpReconciliation}
        pluginTools={pluginToolOptions}
        automation={savedAutomation}
        onAutomationChange={setSavedAutomation}
        triggers={triggerActions.allTriggers}
        credentialError={credentialError}
      />
      <FailureSection form={form} savedForm={dirtyBaseline} updateField={updateField} />
      <Separator />
      <RunsSection
        automationId={currentId}
        workspaceId={workspaceId}
        historyMode={form.retryPolicy.history_mode}
      />
      <AutomationDeleteControls
        saving={saving}
        isNew={isNew}
        automationName={savedForm.name}
        onDelete={handleRemove}
      />
      <CreatedWebhookDialogHost
        details={createdWebhook}
        onClose={() => {
          setCreatedWebhook(null);
          router.push(`/settings/workspaces/${workspaceId}/automations`);
        }}
      />
    </div>
  );
}

function automationRevision(form: FormState, triggers: AutomationTrigger[]): string {
  return JSON.stringify({
    form: automationDraftRevision(form),
    triggers: triggers.map(({ id, type, config, enabled }) => ({ id, type, config, enabled })),
  });
}

function triggerRevision(triggers: AutomationTrigger[]): string {
  return JSON.stringify(
    triggers.map(({ id, type, config, enabled }) => ({ id, type, config, enabled })),
  );
}
