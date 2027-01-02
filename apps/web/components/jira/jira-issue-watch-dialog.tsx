"use client";

import { watchSaveOperation } from "@/components/integrations/watch-stale-error";
import { useId, useState, useEffect, useLayoutEffect, useRef, useCallback, useMemo } from "react";
import { Button } from "@kandev/ui/button";
import { Switch } from "@kandev/ui/switch";
import { Label } from "@kandev/ui/label";
import { Input } from "@kandev/ui/input";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { WatchDialogActions } from "@/components/settings/watch-dialog-actions";
import { SettingsFieldError, SettingsOperationError } from "@/components/settings/settings-error";
import { WatchPromptField, WatchSelectField } from "./jira-issue-watch-fields";
import { Textarea } from "@kandev/ui/textarea";
import { AgentProfilePickerField } from "@/components/settings/agent-profile-picker";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useWorkflows } from "@/hooks/use-workflows";
import { useWorkflowSteps, stepPlaceholder } from "@/hooks/use-workflow-steps";
import { searchJiraTickets } from "@/lib/api/domains/jira-api";
import { DEFAULT_JIRA_ISSUE_WATCH_PROMPT } from "@/components/jira/jira-issue-watch-placeholders";
import { STEP_DEFAULT, resolveProfileId } from "@/lib/watcher-profile-default";
import { isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import { WatcherRepositoryFields } from "@/components/watcher-repository-fields";
import { clearWorkspaceScopedForm } from "@/lib/watcher-repository-default";
import type {
  CreateJiraIssueWatchInput,
  JiraIssueWatch,
  UpdateJiraIssueWatchInput,
} from "@/lib/types/jira";
import { useTranslation } from "react-i18next";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  watch: JiraIssueWatch | null;
  // workspaceId pre-binds the dialog to one workspace (legacy single-workspace
  // surfaces). Omit on the install-wide settings page so the create dialog
  // shows a workspace picker; when editing existing watches, the form pulls
  // workspaceId from the watch row regardless.
  workspaceId?: string;
  onCreate: (req: CreateJiraIssueWatchInput) => Promise<unknown>;
  onUpdate: (id: string, req: UpdateJiraIssueWatchInput) => Promise<unknown>;
  onStaleError?: (error: unknown, operation: "create" | "update") => void;
};

type FormState = {
  workspaceId: string;
  jql: string;
  workflowId: string;
  workflowStepId: string;
  /** Optional repository binding; "" = unbound (repo-less task). */
  repositoryId: string;
  /** Base branch for the worktree; "" = the repository's default branch. */
  baseBranch: string;
  agentProfileId: string;
  executorProfileId: string;
  prompt: string;
  enabled: boolean;
  pollInterval: number;
  /**
   * Per-watcher throttle cap as a free-text input: empty string means
   * "uncapped" (sent as null), non-empty must parse to a positive integer.
   */
  maxInflightTasks: string;
};

function maxInflightTasksString(v: number | null | undefined): string {
  if (v === undefined || v === null) return "";
  if (!Number.isFinite(v) || v <= 0) return "";
  return String(v);
}

function parseMaxInflightTasks(raw: string): number | null | "invalid" {
  const t = raw.trim();
  if (t === "") return null;
  const n = Number(t);
  if (!Number.isInteger(n) || n <= 0) return "invalid";
  return n;
}

// JQL, not copy. Every token here is parsed by Jira — field names (`project`,
// `status`, `created`), operators and a project key — and the string is
// persisted on the watch and sent upstream verbatim. Translating any of it would
// produce a query Jira rejects.
// i18n-exempt: JQL is Jira's query language, not prose.
const DEFAULT_JQL = `project = PROJ AND status = "Open" ORDER BY created DESC`;

function makeEmptyForm(workspaceId: string): FormState {
  return {
    workspaceId,
    jql: DEFAULT_JQL,
    workflowId: "",
    workflowStepId: "",
    repositoryId: "",
    baseBranch: "",
    agentProfileId: "",
    executorProfileId: "",
    prompt: DEFAULT_JIRA_ISSUE_WATCH_PROMPT,
    enabled: true,
    pollInterval: 300,
    maxInflightTasks: "5",
  };
}

function formStateFromWatch(w: JiraIssueWatch): FormState {
  return {
    workspaceId: w.workspaceId,
    jql: w.jql,
    workflowId: w.workflowId,
    workflowStepId: w.workflowStepId,
    repositoryId: w.repositoryId ?? "",
    baseBranch: w.baseBranch ?? "",
    agentProfileId: w.agentProfileId,
    executorProfileId: w.executorProfileId,
    prompt: w.prompt.trim() ? w.prompt : DEFAULT_JIRA_ISSUE_WATCH_PROMPT,
    enabled: w.enabled,
    pollInterval: w.pollIntervalSeconds,
    maxInflightTasks: maxInflightTasksString(w.maxInflightTasks),
  };
}

function useFormData(workspaceId: string) {
  useSettingsData(true);
  useWorkflows(workspaceId, true);
  const allWorkflows = useAppStore((s) => s.workflows.items);
  const workflows = useMemo(() => allWorkflows.filter((w) => !w.hidden), [allWorkflows]);
  const agentProfiles = useAppStore((s) => s.agentProfiles.items);
  const dynamicRoutingEnabled = useFeature("dynamicAgentRouting");
  const executors = useAppStore((s) => s.executors.items);
  const allExecutorProfiles = useMemo(
    () =>
      executors
        .filter((e) => e.type !== "local" && e.type !== "local_pc")
        .flatMap((e) => e.profiles ?? []),
    [executors],
  );
  return { workflows, agentProfiles, dynamicRoutingEnabled, allExecutorProfiles };
}

function JQLField({
  workspaceId,
  jql,
  onChange,
  error,
}: {
  workspaceId: string;
  jql: string;
  onChange: (v: string) => void;
  error?: string;
}) {
  const errorId = useId();
  const { t } = useTranslation();
  const [result, setResult] = useState<{ ok: boolean; message: string } | null>(null);
  const [testing, setTesting] = useState(false);
  const handleTest = useCallback(async () => {
    setTesting(true);
    setResult(null);
    try {
      const res = await searchJiraTickets({ jql, maxResults: 5 }, { workspaceId });
      // "ticket(s)" was an English plural hack; the count now selects the form.
      setResult({ ok: true, message: t("jira:matchedTickets", { count: res.tickets.length }) });
    } catch (err) {
      setResult({ ok: false, message: t("jira:jqlError", { error: String(err) }) });
    } finally {
      setTesting(false);
    }
  }, [workspaceId, jql, t]);

  return (
    <div className="space-y-1.5">
      <div className="flex items-center justify-between">
        <Label>JQL</Label>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={handleTest}
          disabled={!jql.trim() || testing}
          className="cursor-pointer h-7"
        >
          {testing ? t("jira:testingJql") : t("jira:testJql")}
        </Button>
      </div>
      <Textarea
        value={jql}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={Boolean(error)}
        aria-describedby={error ? errorId : undefined}
        // A sample JQL query. JQL is a query language, not copy: `project`,
        // `status` and `PROJ` are the field names and project key Jira parses,
        // so a translated (or pseudo-transliterated) example would not run.
        // eslint-disable-next-line i18next/no-literal-string -- sample JQL query
        placeholder='project = PROJ AND status = "Open"'
        rows={3}
        className="font-mono text-xs resize-y"
      />
      <p className="text-xs text-muted-foreground">{t("jira:atlassianJqlHelp")}</p>
      {error && <SettingsFieldError id={errorId}>{error}</SettingsFieldError>}
      {result && (
        <p className={`text-xs ${result.ok ? "text-emerald-600" : "text-destructive"}`}>
          {result.message}
        </p>
      )}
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
    <WatchSelectField
      label={t("common:workspace")}
      description={t("jira:tasksCreatedByThisWatcherLand")}
      value={value}
      onChange={onChange}
      placeholder={t("jira:selectWorkspace")}
      items={workspaces.map((w) => ({ id: w.id, label: w.name }))}
      disabled={disabled}
      error={error}
    />
  );
}

type WatchErrors = {
  workflow?: string;
  workflowStep?: string;
};

function AutomationFields({
  form,
  setForm,
  errors,
}: {
  form: FormState;
  setForm: React.Dispatch<React.SetStateAction<FormState>>;
  errors: WatchErrors;
}) {
  const { t } = useTranslation();
  const stepDefaultLabel = t("common:useStepDefaultOption");
  const { workflows, agentProfiles, dynamicRoutingEnabled, allExecutorProfiles } = useFormData(
    form.workspaceId,
  );
  const { steps, loading: stepsLoading } = useWorkflowSteps(form.workflowId);
  return (
    <>
      <div className="grid grid-cols-2 gap-4">
        <WatchSelectField
          label={t("jira:workflow")}
          description={t("jira:tasksAreCreatedInThisWorkflow")}
          value={form.workflowId}
          onChange={(v) => setForm((p) => ({ ...p, workflowId: v, workflowStepId: "" }))}
          placeholder={t("jira:selectWorkflow")}
          items={workflows.map((w) => ({ id: w.id, label: w.name }))}
          error={errors.workflow}
        />
        <WatchSelectField
          label={t("jira:workflowStep")}
          description={t("jira:initialStepForNewTasks")}
          value={form.workflowStepId}
          onChange={(v) => setForm((p) => ({ ...p, workflowStepId: v }))}
          placeholder={stepPlaceholder(form.workflowId, stepsLoading, steps.length)}
          items={steps.map((s) => ({ id: s.id, label: s.name }))}
          disabled={!form.workflowId || stepsLoading || steps.length === 0}
          error={errors.workflowStep}
        />
      </div>
      <WatcherRepositoryFields
        workspaceId={form.workspaceId}
        repositoryId={form.repositoryId}
        baseBranch={form.baseBranch}
        onRepositoryChange={(repositoryId) =>
          setForm((p) => ({ ...p, repositoryId, baseBranch: "" }))
        }
        onBaseBranchChange={(baseBranch) => setForm((p) => ({ ...p, baseBranch }))}
      />
      <div className="grid grid-cols-2 gap-4">
        <AgentProfilePickerField
          label={t("jira:agentProfile")}
          description={t("jira:optionalFallsBackToStepDefault")}
          profiles={agentProfiles}
          value={form.agentProfileId || STEP_DEFAULT}
          onValueChange={(v) => setForm((p) => ({ ...p, agentProfileId: resolveProfileId(v) }))}
          profileFilter={(profile) => isSelectableAgentProfile(profile, dynamicRoutingEnabled)}
          fallback={{ value: STEP_DEFAULT, label: stepDefaultLabel }}
          placeholder={stepDefaultLabel}
          testId="jira-issue-watch-agent-profile"
        />
        <WatchSelectField
          label={t("jira:executorProfile")}
          description={t("jira:optionalFallsBackToStepDefault")}
          value={form.executorProfileId || STEP_DEFAULT}
          onChange={(v) => setForm((p) => ({ ...p, executorProfileId: resolveProfileId(v) }))}
          placeholder={stepDefaultLabel}
          items={[
            { id: STEP_DEFAULT, label: stepDefaultLabel },
            ...allExecutorProfiles.map((p) => ({ id: p.id, label: p.name })),
          ]}
        />
      </div>
    </>
  );
}

function MaxInflightTasksField({
  form,
  setForm,
}: {
  form: FormState;
  setForm: React.Dispatch<React.SetStateAction<FormState>>;
}) {
  const { t } = useTranslation();
  const parsed = parseMaxInflightTasks(form.maxInflightTasks);
  const invalid = parsed === "invalid";
  return (
    <div className="space-y-1.5">
      <Label>{t("jira:maxInFlightTasks")}</Label>
      <p className="text-xs text-muted-foreground">{t("jira:capOnOpenTasksCreatedBy")}</p>
      <Input
        type="number"
        value={form.maxInflightTasks}
        onChange={(e) => setForm((p) => ({ ...p, maxInflightTasks: e.target.value }))}
        min={1}
        step={1}
        placeholder={t("jira:noCap")}
        aria-invalid={invalid}
      />
      {invalid && (
        <p className="text-xs text-destructive">{t("jira:enterAPositiveIntegerOrLeave")}</p>
      )}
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
        <Label>{t("jira:pollIntervalSeconds")}</Label>
        <p className="text-xs text-muted-foreground">{t("jira:howOftenToReRunThe")}</p>
        <Input
          type="number"
          value={form.pollInterval}
          onChange={(e) => setForm((p) => ({ ...p, pollInterval: Number(e.target.value) }))}
          min={60}
          max={3600}
        />
      </div>
      <MaxInflightTasksField form={form} setForm={setForm} />
      <div className="flex items-center justify-between">
        <div>
          <Label>{t("jira:enabled")}</Label>
          <p className="text-xs text-muted-foreground">{t("jira:pauseOrResumePolling")}</p>
        </div>
        <Switch
          checked={form.enabled}
          onCheckedChange={(v) => setForm((p) => ({ ...p, enabled: v }))}
          className="cursor-pointer"
        />
      </div>
    </>
  );
}

export function JiraIssueWatchDialog(props: Props) {
  if (!props.open) return null;
  return (
    <WatchDialogOpening
      key={JSON.stringify([props.workspaceId, props.watch?.id, props.watch?.workspaceId])}
      {...props}
    />
  );
}

function useWatchSave(
  { watch, onCreate, onUpdate, onOpenChange, onStaleError }: Props,
  form: FormState,
) {
  const { t } = useTranslation();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const live = useRef(false);
  const pending = useRef<object | null>(null);
  useLayoutEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
    };
  }, []);
  const retireSave = useCallback(() => {
    pending.current = null;
    setSaving(false);
  }, []);
  const changeOpen = useCallback(
    (nextOpen: boolean) => {
      if (!nextOpen) live.current = false;
      onOpenChange(nextOpen);
    },
    [onOpenChange],
  );
  const handleSave = useCallback(async () => {
    const maxInflight = parseMaxInflightTasks(form.maxInflightTasks);
    if (maxInflight === "invalid" || !live.current || pending.current) return;
    const request = {};
    pending.current = request;
    setSaving(true);
    try {
      const payload = {
        jql: form.jql,
        workflowId: form.workflowId,
        workflowStepId: form.workflowStepId,
        // Empty repositoryId clears the binding; empty base branch lets the
        // backend fill the repository's default branch at save time.
        repositoryId: form.repositoryId,
        baseBranch: form.repositoryId ? form.baseBranch : "",
        agentProfileId: form.agentProfileId,
        executorProfileId: form.executorProfileId,
        prompt: form.prompt,
        enabled: form.enabled,
        pollIntervalSeconds: form.pollInterval,
        maxInflightTasks: maxInflight,
      };
      if (watch) {
        await onUpdate(watch.id, payload);
      } else {
        await onCreate({ ...payload, workspaceId: form.workspaceId });
      }
      if (live.current && pending.current === request) changeOpen(false);
    } catch (cause) {
      if (live.current && pending.current === request)
        setError(cause instanceof Error ? cause.message : t("jira:watchSaveFailed"));
      else onStaleError?.(cause, watchSaveOperation(watch));
    } finally {
      if (live.current && pending.current === request) retireSave();
    }
  }, [changeOpen, form, onCreate, onOpenChange, onStaleError, onUpdate, retireSave, t, watch]);
  return { saving, error, setError, handleSave, changeOpen, retireSave };
}

function jiraWatchErrors(form: FormState, attempted: boolean, t: (key: string) => string) {
  return {
    workspace: attempted && !form.workspaceId ? t("common:watchSelectWorkspace") : undefined,
    jql: attempted && !form.jql.trim() ? t("jira:watchJqlRequired") : undefined,
    workflow: attempted && !form.workflowId ? t("common:watchSelectWorkflow") : undefined,
    workflowStep:
      attempted && !form.workflowStepId ? t("common:watchSelectWorkflowStep") : undefined,
    prompt: attempted && !form.prompt.trim() ? t("common:watchEnterPrompt") : undefined,
  };
}

function jiraWatchInvalid(form: FormState) {
  return (
    !form.workspaceId ||
    !form.jql.trim() ||
    !form.workflowId ||
    !form.workflowStepId ||
    !form.prompt.trim() ||
    parseMaxInflightTasks(form.maxInflightTasks) === "invalid"
  );
}

function WatchDialogOpening(props: Props) {
  const { open, watch, workspaceId } = props;
  const { t } = useTranslation();
  const activeWorkspaceId = useAppStore((s) => s.workspaces.activeId);
  const [form, setForm] = useState<FormState>(() =>
    watch ? formStateFromWatch(watch) : makeEmptyForm(workspaceId ?? activeWorkspaceId ?? ""),
  );
  const { saving, error, setError, handleSave, changeOpen, retireSave } = useWatchSave(props, form);
  const [attempted, setAttempted] = useState(false);
  const updateForm = useCallback<React.Dispatch<React.SetStateAction<FormState>>>(
    (action) => {
      setError(null);
      setForm(action);
    },
    [setError, setForm],
  );

  // Default hydration can fill an empty workspace without replacing raw input
  // or a workspace already selected for this opening.
  useEffect(() => {
    if (!watch && !workspaceId && activeWorkspaceId) {
      updateForm((previous) =>
        previous.workspaceId ? previous : clearWorkspaceScopedForm(previous, activeWorkspaceId),
      );
    }
  }, [watch, workspaceId, activeWorkspaceId, updateForm]);
  const changeWorkspace = useCallback(
    (nextWorkspace: string) => {
      if (nextWorkspace === form.workspaceId) return;
      retireSave();
      updateForm((previous) => clearWorkspaceScopedForm(previous, nextWorkspace));
    },
    [form.workspaceId, retireSave, updateForm],
  );

  const workspaceLocked = !!watch || !!workspaceId;
  const errors = jiraWatchErrors(form, attempted, t);
  const submit = () => {
    setAttempted(true);
    setError(null);
    if (jiraWatchInvalid(form)) return;
    void handleSave();
  };

  return (
    <SettingsDialog
      open={open}
      onOpenChange={changeOpen}
      size="wide"
      title={watch ? t("jira:editJiraWatcher") : t("jira:createJiraWatcher")}
      description={t("jira:watchDialogDescription")}
      contentTestId="jira-issue-watch-dialog"
      error={error ? <SettingsOperationError title={error} /> : undefined}
      footer={
        <WatchDialogActions
          onCancel={() => changeOpen(false)}
          onSubmit={submit}
          saving={saving}
          submitLabel={watch ? t("jira:update") : t("jira:create")}
          savingLabel={t("jira:saving")}
        />
      }
    >
      <div className="space-y-5">
        <WorkspacePicker
          value={form.workspaceId}
          onChange={changeWorkspace}
          disabled={workspaceLocked}
          error={errors.workspace}
        />
        <JQLField
          workspaceId={form.workspaceId}
          jql={form.jql}
          onChange={(v) => updateForm((p) => ({ ...p, jql: v }))}
          error={errors.jql}
        />
        <AutomationFields form={form} setForm={updateForm} errors={errors} />
        <WatchPromptField
          value={form.prompt}
          onChange={(v) => updateForm((p) => ({ ...p, prompt: v }))}
          error={errors.prompt}
        />
        <SettingsFields form={form} setForm={updateForm} />
      </div>
    </SettingsDialog>
  );
}
