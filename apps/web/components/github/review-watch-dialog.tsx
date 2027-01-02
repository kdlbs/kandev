"use client";

import { useId, useState, useEffect, useCallback, useMemo } from "react";
import { Switch } from "@kandev/ui/switch";
import { Label } from "@kandev/ui/label";
import { Input } from "@kandev/ui/input";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { WatchDialogActions } from "@/components/settings/watch-dialog-actions";
import { SettingsFieldError, SettingsOperationError } from "@/components/settings/settings-error";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { AgentProfilePickerField } from "@/components/settings/agent-profile-picker";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useWorkflows } from "@/hooks/use-workflows";
import {
  useWorkflowSteps,
  stepPlaceholder,
  type WorkflowStepOption,
} from "@/hooks/use-workflow-steps";
import { DEFAULT_REVIEW_WATCH_PROMPT } from "@/components/github/review-watch-placeholders";
import { ReviewWatchPromptField } from "@/components/github/review-watch-prompt-field";
import {
  ReviewWatchHelpTip,
  ReviewWatchSectionHeader,
} from "@/components/github/review-watch-fields";
import {
  REVIEW_QUERY_TEMPLATES,
  ReviewWatchQueryField,
} from "@/components/github/review-watch-query-field";
import {
  reviewWatchErrors,
  reviewWatchInvalid,
  type ReviewWatchErrors,
} from "@/components/github/review-watch-validation";
import { RepoFilterSelector } from "@/components/github/repo-filter-selector";
import { STEP_DEFAULT, resolveProfileId } from "@/lib/watcher-profile-default";
import {
  isSelectableAgentProfile,
  type AgentProfileOption,
} from "@/lib/state/slices/settings/types";
import type {
  RepoFilter,
  ReviewWatch,
  CreateReviewWatchRequest,
  UpdateReviewWatchRequest,
  CleanupPolicy,
} from "@/lib/types/github";
import { useTranslation } from "react-i18next";
import {
  REVIEW_CLEANUP_POLICY_OPTIONS,
  cleanupPolicyDescription,
  cleanupPolicyItems,
} from "./watch-cleanup-policy";

type ReviewWatchDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  watch: ReviewWatch | null;
  // Pre-binds the dialog to one workspace; omit on the install-wide settings
  // page so the create flow shows a workspace picker.
  workspaceId?: string;
  onCreate: (req: CreateReviewWatchRequest) => Promise<void>;
  onUpdate: (id: string, req: UpdateReviewWatchRequest) => Promise<void>;
};

type FormState = {
  workspaceId: string;
  selectedRepos: RepoFilter[];
  allRepos: boolean;
  workflowId: string;
  workflowStepId: string;
  agentProfileId: string;
  executorProfileId: string;
  prompt: string;
  customQuery: string;
  enabled: boolean;
  pollInterval: number;
  cleanupPolicy: CleanupPolicy;
};

function makeDefaultForm(workspaceId: string): FormState {
  return {
    workspaceId,
    selectedRepos: [],
    allRepos: false,
    workflowId: "",
    workflowStepId: "",
    agentProfileId: "",
    executorProfileId: "",
    prompt: DEFAULT_REVIEW_WATCH_PROMPT,
    customQuery: REVIEW_QUERY_TEMPLATES.meAndTeams,
    enabled: true,
    pollInterval: 300,
    cleanupPolicy: "auto",
  };
}

function formStateFromWatch(watch: ReviewWatch): FormState {
  const hasRepos = watch.repos && watch.repos.length > 0;
  return {
    workspaceId: watch.workspace_id,
    selectedRepos: hasRepos ? watch.repos : [],
    allRepos: !hasRepos,
    workflowId: watch.workflow_id,
    workflowStepId: watch.workflow_step_id,
    agentProfileId: watch.agent_profile_id,
    executorProfileId: watch.executor_profile_id,
    prompt: watch.prompt || DEFAULT_REVIEW_WATCH_PROMPT,
    customQuery: watch.custom_query || REVIEW_QUERY_TEMPLATES.meAndTeams,
    enabled: watch.enabled,
    pollInterval: watch.poll_interval_seconds,
    cleanupPolicy: watch.cleanup_policy ?? "auto",
  };
}

// --- Generic select field with description ---

type SelectFieldItem = { id: string; label: string; icon?: React.ReactNode };

type SelectFieldProps = {
  label: string;
  description?: string;
  value: string;
  onChange: (value: string) => void;
  placeholder: string;
  items: SelectFieldItem[];
  disabled?: boolean;
  error?: string;
};

function SelectField({
  label,
  description,
  value,
  onChange,
  placeholder,
  items,
  disabled,
  error,
}: SelectFieldProps) {
  const id = useId();
  const errorId = `${id}-error`;
  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{label}</Label>
      {description && <p className="text-xs text-muted-foreground">{description}</p>}
      <Select value={value || undefined} onValueChange={onChange} disabled={disabled}>
        <SelectTrigger
          id={id}
          className="cursor-pointer"
          aria-invalid={Boolean(error)}
          aria-describedby={error ? errorId : undefined}
        >
          <SelectValue placeholder={placeholder} />
        </SelectTrigger>
        <SelectContent>
          {items.map((item) => (
            <SelectItem key={item.id} value={item.id}>
              {item.icon ? (
                <span className="flex items-center gap-1.5">
                  <span>{item.label}</span>
                  {item.icon}
                </span>
              ) : (
                item.label
              )}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {error && <SettingsFieldError id={errorId}>{error}</SettingsFieldError>}
    </div>
  );
}

function WorkspacePicker({
  value,
  onChange,
  disabled,
  error,
}: {
  value: string;
  onChange: (v: string) => void;
  disabled?: boolean;
  error?: string;
}) {
  const { t } = useTranslation();
  const workspaces = useAppStore((s) => s.workspaces.items);
  return (
    <SelectField
      label={t("common:workspace")}
      description={t("github:tasksCreatedByThisWatcherLand")}
      value={value}
      onChange={onChange}
      placeholder={t("github:selectWorkspace")}
      items={workspaces.map((w) => ({ id: w.id, label: w.name }))}
      disabled={disabled}
      error={error}
    />
  );
}

// --- Hooks ---

function useWatchFormData(workspaceId: string) {
  useSettingsData(true);
  useWorkflows(workspaceId, true);

  const allWorkflows = useAppStore((state) => state.workflows.items);
  const workflows = useMemo(() => allWorkflows.filter((w) => !w.hidden), [allWorkflows]);
  const agentProfiles = useAppStore((state) => state.agentProfiles.items);
  const dynamicRoutingEnabled = useFeature("dynamicAgentRouting");
  const executors = useAppStore((state) => state.executors.items);
  const allExecutorProfiles = useMemo(
    () =>
      executors
        .filter((e) => e.type !== "local" && e.type !== "local_pc")
        .flatMap((e) => e.profiles ?? []),
    [executors],
  );

  return { workflows, agentProfiles, dynamicRoutingEnabled, allExecutorProfiles };
}

// --- Section header ---

function WatchFormFields({
  form,
  setForm,
  workspaceLocked,
  onAllReposChange,
  onSelectedReposChange,
  errors,
}: {
  form: FormState;
  setForm: React.Dispatch<React.SetStateAction<FormState>>;
  workspaceLocked: boolean;
  onAllReposChange: (checked: boolean) => void;
  onSelectedReposChange: (repos: RepoFilter[]) => void;
  errors: ReviewWatchErrors;
}) {
  const { t } = useTranslation();
  const { workflows, agentProfiles, dynamicRoutingEnabled, allExecutorProfiles } = useWatchFormData(
    form.workspaceId,
  );
  const { steps: workflowSteps, loading: stepsLoading } = useWorkflowSteps(form.workflowId);

  const handleWorkflowChange = useCallback(
    (v: string) => {
      setForm((prev) => ({ ...prev, workflowId: v, workflowStepId: "" }));
    },
    [setForm],
  );

  return (
    <div className="space-y-5">
      <WorkspacePicker
        value={form.workspaceId}
        onChange={(v) =>
          setForm((prev) => ({
            ...prev,
            workspaceId: v,
            // Switching workspace invalidates workflow/step refs since those
            // are workspace-scoped IDs.
            workflowId: "",
            workflowStepId: "",
            // Repo selections are tied to the workspace's repository list too.
            selectedRepos: [],
            allRepos: false,
          }))
        }
        disabled={workspaceLocked}
        error={errors.workspace}
      />
      <ReviewWatchSectionHeader>{t("github:filter")}</ReviewWatchSectionHeader>
      <RepoFilterSelector
        allRepos={form.allRepos}
        selectedRepos={form.selectedRepos}
        onAllReposChange={onAllReposChange}
        onSelectedReposChange={onSelectedReposChange}
        workspaceId={form.workspaceId}
      />
      <ReviewWatchQueryField form={form} setForm={setForm} error={errors.query} />
      <ReviewWatchSectionHeader>{t("github:automation")}</ReviewWatchSectionHeader>
      <WorkflowFields
        form={form}
        setForm={setForm}
        workflows={workflows}
        workflowSteps={workflowSteps}
        stepsLoading={stepsLoading}
        onWorkflowChange={handleWorkflowChange}
        errors={errors}
      />
      <ProfileFields
        form={form}
        setForm={setForm}
        agentProfiles={agentProfiles}
        dynamicRoutingEnabled={dynamicRoutingEnabled}
        executorProfiles={allExecutorProfiles}
      />
      <ReviewWatchPromptField
        value={form.prompt}
        onChange={(v) => setForm((prev) => ({ ...prev, prompt: v }))}
        error={errors.prompt}
      />
      <ReviewWatchSectionHeader>{t("common:settings")}</ReviewWatchSectionHeader>
      <SettingsFields form={form} setForm={setForm} />
    </div>
  );
}

function WorkflowFields({
  form,
  setForm,
  workflows,
  workflowSteps,
  stepsLoading,
  onWorkflowChange,
  errors,
}: {
  form: FormState;
  setForm: React.Dispatch<React.SetStateAction<FormState>>;
  workflows: Array<{ id: string; name: string }>;
  workflowSteps: WorkflowStepOption[];
  stepsLoading: boolean;
  onWorkflowChange: (v: string) => void;
  errors: ReviewWatchErrors;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid grid-cols-2 gap-4">
      <SelectField
        label={t("github:workflow")}
        description={t("github:theWorkflowToCreateTasksIn")}
        value={form.workflowId}
        onChange={onWorkflowChange}
        placeholder={t("github:selectWorkflow")}
        items={workflows.map((w) => ({ id: w.id, label: w.name }))}
        error={errors.workflow}
      />
      <SelectField
        label={t("github:workflowStep")}
        description={t("github:initialStepForNewTasksAuto")}
        value={form.workflowStepId}
        onChange={(v) => setForm((prev) => ({ ...prev, workflowStepId: v }))}
        placeholder={stepPlaceholder(form.workflowId, stepsLoading, workflowSteps.length)}
        items={workflowSteps.map((s) => ({ id: s.id, label: s.name }))}
        disabled={!form.workflowId || stepsLoading || workflowSteps.length === 0}
        error={errors.workflowStep}
      />
    </div>
  );
}

function ProfileFields({
  form,
  setForm,
  agentProfiles,
  dynamicRoutingEnabled,
  executorProfiles,
}: {
  form: FormState;
  setForm: React.Dispatch<React.SetStateAction<FormState>>;
  agentProfiles: AgentProfileOption[];
  dynamicRoutingEnabled: boolean;
  executorProfiles: Array<{ id: string; name: string }>;
}) {
  const { t } = useTranslation();
  const stepDefaultLabel = t("common:useStepDefaultOption");
  return (
    <div className="grid grid-cols-2 gap-4">
      <AgentProfilePickerField
        label={t("github:agentProfile")}
        description={t("github:optionalFallsBackToStepDefault")}
        profiles={agentProfiles}
        value={form.agentProfileId || STEP_DEFAULT}
        onValueChange={(v) => setForm((prev) => ({ ...prev, agentProfileId: resolveProfileId(v) }))}
        profileFilter={(profile) => isSelectableAgentProfile(profile, dynamicRoutingEnabled)}
        fallback={{ value: STEP_DEFAULT, label: stepDefaultLabel }}
        placeholder={stepDefaultLabel}
        testId="github-review-watch-agent-profile"
      />
      <div className="space-y-1.5">
        <div className="flex items-center gap-1.5">
          <Label>{t("github:executorProfile")}</Label>
          <ReviewWatchHelpTip
            text={t("github:theRepositoryWillBeAutomaticallyCloned", {
              path: "~/.kandev/repos/<owner>/<repo>",
            })}
          />
        </div>
        <p className="text-xs text-muted-foreground">
          {t("github:optionalFallsBackToStepDefault2")}
        </p>
        <Select
          value={form.executorProfileId || STEP_DEFAULT}
          onValueChange={(v) =>
            setForm((prev) => ({ ...prev, executorProfileId: resolveProfileId(v) }))
          }
        >
          <SelectTrigger className="cursor-pointer">
            <SelectValue placeholder={stepDefaultLabel} />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={STEP_DEFAULT}>{stepDefaultLabel}</SelectItem>
            {executorProfiles.map((p) => (
              <SelectItem key={p.id} value={p.id}>
                {p.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
    </div>
  );
}

function SettingsFields({
  form,
  setForm,
}: {
  form: FormState;
  setForm: React.Dispatch<React.SetStateAction<FormState>>;
}) {
  const { t } = useTranslation();
  return (
    <>
      <div className="space-y-1.5">
        <Label>{t("github:pollIntervalSeconds")}</Label>
        <p className="text-xs text-muted-foreground">{t("github:howOftenToCheckForNew2")}</p>
        <Input
          type="number"
          value={form.pollInterval}
          onChange={(e) => setForm((prev) => ({ ...prev, pollInterval: Number(e.target.value) }))}
          min={60}
          max={3600}
        />
      </div>
      <div className="flex items-center justify-between">
        <div>
          <Label>{t("github:enabled")}</Label>
          <p className="text-xs text-muted-foreground">{t("github:pauseOrResumePolling")}</p>
        </div>
        <Switch
          checked={form.enabled}
          onCheckedChange={(v) => setForm((prev) => ({ ...prev, enabled: v }))}
          className="cursor-pointer"
        />
      </div>
      <SelectField
        label={t("github:cleanupBehavior")}
        description={cleanupPolicyDescription(t, REVIEW_CLEANUP_POLICY_OPTIONS, form.cleanupPolicy)}
        value={form.cleanupPolicy}
        onChange={(v) => setForm((prev) => ({ ...prev, cleanupPolicy: v as CleanupPolicy }))}
        placeholder={t("github:auto")}
        items={cleanupPolicyItems(t, REVIEW_CLEANUP_POLICY_OPTIONS)}
      />
    </>
  );
}

function reviewWatchPayload(form: FormState) {
  return {
    workflow_id: form.workflowId,
    workflow_step_id: form.workflowStepId,
    repos: form.allRepos ? [] : form.selectedRepos,
    agent_profile_id: form.agentProfileId,
    executor_profile_id: form.executorProfileId,
    prompt: form.prompt,
    custom_query: form.customQuery,
    enabled: form.enabled,
    poll_interval_seconds: form.pollInterval,
    cleanup_policy: form.cleanupPolicy,
  };
}

export function ReviewWatchDialog({
  open,
  onOpenChange,
  watch,
  workspaceId,
  onCreate,
  onUpdate,
}: ReviewWatchDialogProps) {
  const { t } = useTranslation();
  const activeWorkspaceId = useAppStore((s) => s.workspaces.activeId);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [attempted, setAttempted] = useState(false);
  const [form, setForm] = useState<FormState>(() => makeDefaultForm(workspaceId ?? ""));

  useEffect(() => {
    if (watch) {
      setForm(formStateFromWatch(watch));
    } else {
      setForm(makeDefaultForm(workspaceId ?? activeWorkspaceId ?? ""));
    }
    setError(null);
    setAttempted(false);
  }, [watch, open, workspaceId, activeWorkspaceId]);
  const updateForm = useCallback<React.Dispatch<React.SetStateAction<FormState>>>((action) => {
    setError(null);
    setForm(action);
  }, []);

  const workspaceLocked = !!watch || !!workspaceId;

  const handleSelectedReposChange = useCallback((repos: RepoFilter[]) => {
    setForm((prev) => ({ ...prev, selectedRepos: repos }));
  }, []);

  const handleAllReposChange = useCallback((checked: boolean) => {
    setForm((prev) => ({
      ...prev,
      allRepos: checked,
      selectedRepos: checked ? [] : prev.selectedRepos,
    }));
  }, []);

  const errors = reviewWatchErrors(form, attempted, t);

  const handleSave = useCallback(async () => {
    setSaving(true);
    setError(null);
    try {
      const payload = reviewWatchPayload(form);
      if (watch) {
        await onUpdate(watch.id, payload);
      } else {
        await onCreate({ ...payload, workspace_id: form.workspaceId });
      }
      onOpenChange(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("github:watchSaveFailed"));
    } finally {
      setSaving(false);
    }
  }, [form, watch, onCreate, onUpdate, onOpenChange, t]);
  const submit = () => {
    setAttempted(true);
    setError(null);
    if (reviewWatchInvalid(form)) return;
    void handleSave();
  };

  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      size="wide"
      title={watch ? t("github:editReviewWatch") : t("github:createReviewWatch")}
      description={t("github:automaticallyCreateTasksWhenNewPull")}
      contentTestId="github-review-watch-dialog"
      error={error ? <SettingsOperationError title={error} /> : undefined}
      footer={
        <WatchDialogActions
          onCancel={() => onOpenChange(false)}
          onSubmit={submit}
          saving={saving}
          submitLabel={watch ? t("github:update") : t("github:create")}
          savingLabel={t("github:saving")}
        />
      }
    >
      <WatchFormFields
        form={form}
        setForm={updateForm}
        workspaceLocked={workspaceLocked}
        onAllReposChange={handleAllReposChange}
        onSelectedReposChange={handleSelectedReposChange}
        errors={errors}
      />
    </SettingsDialog>
  );
}
