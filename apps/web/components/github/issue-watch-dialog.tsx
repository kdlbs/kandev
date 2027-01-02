"use client";

import { useId, useState, useEffect, useCallback, useMemo } from "react";
import { Switch } from "@kandev/ui/switch";
import { Label } from "@kandev/ui/label";
import { Input } from "@kandev/ui/input";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { WatchDialogActions } from "@/components/settings/watch-dialog-actions";
import { SettingsFieldError, SettingsOperationError } from "@/components/settings/settings-error";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Textarea } from "@kandev/ui/textarea";
import { IconInfoCircle } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import { AgentProfilePickerField } from "@/components/settings/agent-profile-picker";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useWorkflows } from "@/hooks/use-workflows";
import { useWorkflowSteps, stepPlaceholder } from "@/hooks/use-workflow-steps";
import { SettingsPromptEditor } from "@/components/settings/settings-prompt-editor";
import {
  issueWatchPlaceholders,
  DEFAULT_ISSUE_WATCH_PROMPT,
} from "@/components/github/issue-watch-placeholders";
import { RepoFilterSelector } from "@/components/github/repo-filter-selector";
import { STEP_DEFAULT, resolveProfileId } from "@/lib/watcher-profile-default";
import { isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import type {
  RepoFilter,
  IssueWatch,
  CreateIssueWatchRequest,
  UpdateIssueWatchRequest,
  CleanupPolicy,
} from "@/lib/types/github";
import { useTranslation } from "react-i18next";
import {
  ISSUE_CLEANUP_POLICY_OPTIONS,
  cleanupPolicyDescription,
  cleanupPolicyItems,
} from "./watch-cleanup-policy";

type IssueWatchDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  watch: IssueWatch | null;
  // Pre-binds the dialog to one workspace. Omit on the install-wide settings
  // page so the create flow shows a workspace picker.
  workspaceId?: string;
  onCreate: (req: CreateIssueWatchRequest) => Promise<void>;
  onUpdate: (id: string, req: UpdateIssueWatchRequest) => Promise<void>;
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
  labels: string;
  customQuery: string;
  enabled: boolean;
  pollInterval: number;
  cleanupPolicy: CleanupPolicy;
};

// i18n-exempt: GitHub search syntax and label ids, shown as examples.
const DEFAULT_QUERY = "type:issue state:open";
// i18n-exempt: GitHub label ids, shown as examples.
const ISSUE_LABEL_EXAMPLES = "bug, enhancement, priority:high";

function makeDefaultForm(workspaceId: string): FormState {
  return {
    workspaceId,
    selectedRepos: [],
    allRepos: false,
    workflowId: "",
    workflowStepId: "",
    agentProfileId: "",
    executorProfileId: "",
    prompt: DEFAULT_ISSUE_WATCH_PROMPT,
    labels: "",
    customQuery: DEFAULT_QUERY,
    enabled: true,
    pollInterval: 300,
    cleanupPolicy: "auto",
  };
}

function formStateFromWatch(watch: IssueWatch): FormState {
  const hasRepos = watch.repos && watch.repos.length > 0;
  return {
    workspaceId: watch.workspace_id,
    selectedRepos: hasRepos ? watch.repos : [],
    allRepos: !hasRepos,
    workflowId: watch.workflow_id,
    workflowStepId: watch.workflow_step_id,
    agentProfileId: watch.agent_profile_id,
    executorProfileId: watch.executor_profile_id,
    prompt: watch.prompt || DEFAULT_ISSUE_WATCH_PROMPT,
    labels: (watch.labels ?? []).join(", "),
    customQuery: watch.custom_query || DEFAULT_QUERY,
    enabled: watch.enabled,
    pollInterval: watch.poll_interval_seconds,
    cleanupPolicy: watch.cleanup_policy ?? "auto",
  };
}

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

function SectionHeader({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex items-center gap-3 pt-1">
      <span className="text-xs font-medium text-muted-foreground uppercase tracking-wider shrink-0">
        {children}
      </span>
      <div className="flex-1 border-t border-border" />
    </div>
  );
}

function PlaceholdersHelp() {
  const { t } = useTranslation();
  const placeholders = useMemo(() => issueWatchPlaceholders(t), [t]);
  return (
    <TooltipProvider>
      <Tooltip>
        <TooltipTrigger asChild>
          <IconInfoCircle className="h-3.5 w-3.5 text-muted-foreground/50 hover:text-muted-foreground cursor-help shrink-0" />
        </TooltipTrigger>
        <TooltipContent className="max-w-xs" align="start">
          <p className="text-xs font-medium mb-1">{t("github:availablePlaceholders")}</p>
          <ul className="text-xs space-y-0.5">
            {placeholders.map((p) => (
              <li key={p.key}>
                <code className="text-[10px] bg-white/15 px-1 rounded">{`{{${p.key}}}`}</code>{" "}
                <span className="opacity-70">{p.description}</span>
              </li>
            ))}
          </ul>
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}

type WatchErrors = {
  workspace?: string;
  workflow?: string;
  workflowStep?: string;
  prompt?: string;
};

function IssueWatchFormFields({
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
  errors: WatchErrors;
}) {
  return (
    <div className="space-y-5">
      <WorkspacePicker
        value={form.workspaceId}
        onChange={(v) =>
          setForm((prev) => ({
            ...prev,
            workspaceId: v,
            workflowId: "",
            workflowStepId: "",
            selectedRepos: [],
            allRepos: false,
          }))
        }
        disabled={workspaceLocked}
        error={errors.workspace}
      />
      <IssueFilterFields
        form={form}
        setForm={setForm}
        onAllReposChange={onAllReposChange}
        onSelectedReposChange={onSelectedReposChange}
      />
      <IssueAutomationFields form={form} setForm={setForm} errors={errors} />
      <IssueSettingsFields form={form} setForm={setForm} />
    </div>
  );
}

function IssueFilterFields({
  form,
  setForm,
  onAllReposChange,
  onSelectedReposChange,
}: {
  form: FormState;
  setForm: React.Dispatch<React.SetStateAction<FormState>>;
  onAllReposChange: (checked: boolean) => void;
  onSelectedReposChange: (repos: RepoFilter[]) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <SectionHeader>{t("github:filter")}</SectionHeader>
      <RepoFilterSelector
        allRepos={form.allRepos}
        selectedRepos={form.selectedRepos}
        onAllReposChange={onAllReposChange}
        onSelectedReposChange={onSelectedReposChange}
        workspaceId={form.workspaceId}
      />
      <div className="space-y-1.5">
        <Label>{t("github:labelsCommaSeparated")}</Label>
        <Input
          value={form.labels}
          onChange={(e) => setForm((prev) => ({ ...prev, labels: e.target.value }))}
          placeholder={t("github:eGBugEnhancementPriorityHigh", {
            examples: ISSUE_LABEL_EXAMPLES,
          })}
        />
        <p className="text-xs text-muted-foreground">
          {t("github:onlyMatchIssuesWithTheseLabels")}
        </p>
      </div>
      <div className="space-y-1.5">
        <Label>{t("github:customQuery")}</Label>
        <Textarea
          value={form.customQuery}
          onChange={(e) => setForm((prev) => ({ ...prev, customQuery: e.target.value }))}
          placeholder={t("github:queryExample", { query: "type:issue state:open label:bug" })}
          rows={1}
          className="font-mono text-xs resize-y"
        />
        <p className="text-xs text-muted-foreground">
          {t("github:githubSearchQueryWhenSetOverrides")}
        </p>
      </div>
    </>
  );
}

function IssueAutomationFields({
  form,
  setForm,
  errors,
}: {
  form: FormState;
  setForm: React.Dispatch<React.SetStateAction<FormState>>;
  errors: WatchErrors;
}) {
  const { t } = useTranslation();
  const { workflows, agentProfiles, dynamicRoutingEnabled, allExecutorProfiles } = useWatchFormData(
    form.workspaceId,
  );
  const stepDefaultLabel = t("common:useStepDefaultOption");
  const { steps: workflowSteps, loading: stepsLoading } = useWorkflowSteps(form.workflowId);
  const placeholders = useMemo(() => issueWatchPlaceholders(t), [t]);

  return (
    <>
      <SectionHeader>{t("github:automation")}</SectionHeader>
      <div className="grid grid-cols-2 gap-4">
        <SelectField
          label={t("github:workflow")}
          description={t("github:theWorkflowToCreateTasksIn")}
          value={form.workflowId}
          onChange={(v) => setForm((prev) => ({ ...prev, workflowId: v, workflowStepId: "" }))}
          placeholder={t("github:selectWorkflow")}
          items={workflows.map((w) => ({ id: w.id, label: w.name }))}
          error={errors.workflow}
        />
        <SelectField
          label={t("github:workflowStep")}
          description={t("github:initialStepForNewTasks")}
          value={form.workflowStepId}
          onChange={(v) => setForm((prev) => ({ ...prev, workflowStepId: v }))}
          placeholder={stepPlaceholder(form.workflowId, stepsLoading, workflowSteps.length)}
          items={workflowSteps.map((s) => ({ id: s.id, label: s.name }))}
          disabled={!form.workflowId || stepsLoading || workflowSteps.length === 0}
          error={errors.workflowStep}
        />
      </div>
      <div className="grid grid-cols-2 gap-4">
        <AgentProfilePickerField
          label={t("github:agentProfile")}
          description={t("github:optionalFallsBackToStepDefault")}
          profiles={agentProfiles}
          value={form.agentProfileId || STEP_DEFAULT}
          onValueChange={(v) =>
            setForm((prev) => ({ ...prev, agentProfileId: resolveProfileId(v) }))
          }
          profileFilter={(profile) => isSelectableAgentProfile(profile, dynamicRoutingEnabled)}
          fallback={{ value: STEP_DEFAULT, label: stepDefaultLabel }}
          placeholder={stepDefaultLabel}
          testId="github-issue-watch-agent-profile"
        />
        <SelectField
          label={t("github:executorProfile")}
          description={t("github:optionalFallsBackToStepDefault")}
          value={form.executorProfileId || STEP_DEFAULT}
          onChange={(v) => setForm((prev) => ({ ...prev, executorProfileId: resolveProfileId(v) }))}
          placeholder={stepDefaultLabel}
          items={[
            { id: STEP_DEFAULT, label: stepDefaultLabel },
            ...allExecutorProfiles.map((p) => ({ id: p.id, label: p.name })),
          ]}
        />
      </div>
      <div className="space-y-1.5">
        <div className="flex items-center gap-1.5">
          <Label>{t("github:taskPrompt")}</Label>
          <PlaceholdersHelp />
        </div>
        <SettingsPromptEditor
          value={form.prompt}
          onChange={(v) => setForm((prev) => ({ ...prev, prompt: v }))}
          placeholders={placeholders}
          promptReferences
          ariaLabel={t("github:taskPrompt")}
          testId="github-issue-watch-prompt-editor"
          help={
            <p className="text-xs text-muted-foreground">
              {/* `{{` is passed as a value so it never reaches the catalog, where
                  i18next would read it as an interpolation opener. */}
              {t("github:issueWatchPromptHelp", { token: "{{" })}
            </p>
          }
        />
        {errors.prompt && <SettingsFieldError>{errors.prompt}</SettingsFieldError>}
      </div>
    </>
  );
}

function IssueSettingsFields({
  form,
  setForm,
}: {
  form: FormState;
  setForm: React.Dispatch<React.SetStateAction<FormState>>;
}) {
  const { t } = useTranslation();
  return (
    <>
      <SectionHeader>{t("common:settings")}</SectionHeader>
      <div className="space-y-1.5">
        <Label>{t("github:pollIntervalSeconds")}</Label>
        <p className="text-xs text-muted-foreground">{t("github:howOftenToCheckForNew")}</p>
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
        description={cleanupPolicyDescription(t, ISSUE_CLEANUP_POLICY_OPTIONS, form.cleanupPolicy)}
        value={form.cleanupPolicy}
        onChange={(v) => setForm((prev) => ({ ...prev, cleanupPolicy: v as CleanupPolicy }))}
        placeholder={t("github:auto")}
        items={cleanupPolicyItems(t, ISSUE_CLEANUP_POLICY_OPTIONS)}
      />
    </>
  );
}

function parseLabels(labelsStr: string): string[] {
  return labelsStr
    .split(",")
    .map((l) => l.trim())
    .filter((l) => l.length > 0);
}

function issueWatchErrors(form: FormState, attempted: boolean, t: (key: string) => string) {
  return {
    workspace: attempted && !form.workspaceId ? t("common:watchSelectWorkspace") : undefined,
    workflow: attempted && !form.workflowId ? t("common:watchSelectWorkflow") : undefined,
    workflowStep:
      attempted && !form.workflowStepId ? t("common:watchSelectWorkflowStep") : undefined,
    prompt: attempted && !form.prompt.trim() ? t("common:watchEnterPrompt") : undefined,
  };
}

function issueWatchInvalid(form: FormState) {
  return !form.workspaceId || !form.workflowId || !form.workflowStepId || !form.prompt.trim();
}

function issueWatchPayload(form: FormState) {
  return {
    workflow_id: form.workflowId,
    workflow_step_id: form.workflowStepId,
    repos: form.allRepos ? [] : form.selectedRepos,
    agent_profile_id: form.agentProfileId,
    executor_profile_id: form.executorProfileId,
    prompt: form.prompt,
    labels: parseLabels(form.labels),
    custom_query: form.customQuery,
    enabled: form.enabled,
    poll_interval_seconds: form.pollInterval,
    cleanup_policy: form.cleanupPolicy,
  };
}

export function IssueWatchDialog({
  open,
  onOpenChange,
  watch,
  workspaceId,
  onCreate,
  onUpdate,
}: IssueWatchDialogProps) {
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

  const errors = issueWatchErrors(form, attempted, t);

  const handleSave = useCallback(async () => {
    setSaving(true);
    setError(null);
    try {
      const payload = issueWatchPayload(form);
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
    if (issueWatchInvalid(form)) return;
    void handleSave();
  };

  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      size="wide"
      title={watch ? t("github:editIssueWatch") : t("github:createIssueWatch")}
      description={t("github:automaticallyCreateTasksWhenNewGithub")}
      contentTestId="github-issue-watch-dialog"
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
      <IssueWatchFormFields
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

type SelectFieldItem = { id: string; label: string; icon?: React.ReactNode };

function SelectField(props: {
  label: string;
  description?: string;
  value: string;
  onChange: (v: string) => void;
  placeholder: string;
  items: SelectFieldItem[];
  disabled?: boolean;
  error?: string;
}) {
  const id = useId();
  const errorId = `${id}-error`;
  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{props.label}</Label>
      {props.description && <p className="text-xs text-muted-foreground">{props.description}</p>}
      <Select
        value={props.value || undefined}
        onValueChange={props.onChange}
        disabled={props.disabled}
      >
        <SelectTrigger
          id={id}
          className="cursor-pointer"
          aria-invalid={Boolean(props.error)}
          aria-describedby={props.error ? errorId : undefined}
        >
          <SelectValue placeholder={props.placeholder} />
        </SelectTrigger>
        <SelectContent>
          {props.items.map((item) => (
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
      {props.error && <SettingsFieldError id={errorId}>{props.error}</SettingsFieldError>}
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
