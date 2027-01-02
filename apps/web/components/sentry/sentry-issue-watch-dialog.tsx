"use client";

import { watchSaveOperation } from "@/components/integrations/watch-stale-error";
import { useId, useState, useEffect, useLayoutEffect, useRef, useCallback, useMemo } from "react";
import { Separator } from "@kandev/ui/separator";
import { Switch } from "@kandev/ui/switch";
import { Label } from "@kandev/ui/label";
import { Input } from "@kandev/ui/input";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { WatchDialogActions } from "@/components/settings/watch-dialog-actions";
import { SettingsFieldError, SettingsOperationError } from "@/components/settings/settings-error";
import { IconInfoCircle } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useWorkflows } from "@/hooks/use-workflows";
import { useWorkflowSteps, stepPlaceholder } from "@/hooks/use-workflow-steps";
import { SettingsPromptEditor } from "@/components/settings/settings-prompt-editor";
import { AgentProfilePickerField } from "@/components/settings/agent-profile-picker";
import { listSentryInstances, listSentryOrganizations } from "@/lib/api/domains/sentry-api";
import { WatcherRepositoryFields } from "@/components/watcher-repository-fields";
import { clearWorkspaceScopedForm } from "@/lib/watcher-repository-default";
import { isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import { STEP_DEFAULT, resolveProfileId } from "@/lib/watcher-profile-default";
import type { ScriptPlaceholder } from "@/components/settings/profile-edit/script-editor-completions";
import { sentryIssueWatchPlaceholders } from "./sentry-issue-watch-placeholders";
import { MaxInflightTasksField } from "./sentry-issue-watch-throttle-field";
import { SelectField, FilterFields, type FormSetter } from "./sentry-issue-watch-filter-fields";
import {
  type FormState,
  parseMaxInflightTasks,
  buildWatchPayload,
  formStateFromWatch,
  makeEmptyForm,
} from "./sentry-issue-watch-form";
import type {
  CreateSentryIssueWatchRequest,
  SentryConfig,
  SentryIssueWatch,
  UpdateSentryIssueWatchRequest,
} from "@/lib/types/sentry";
import { useTranslation } from "react-i18next";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  watch: SentryIssueWatch | null;
  workspaceId?: string;
  onCreate: (req: CreateSentryIssueWatchRequest) => Promise<unknown>;
  onUpdate: (
    id: string,
    workspaceId: string,
    req: UpdateSentryIssueWatchRequest,
  ) => Promise<unknown>;
  onStaleError?: (error: unknown, operation: "create" | "update") => void;
};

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

// `placeholders` comes from PromptField rather than being rebuilt here: this
// renders inside PromptField, which already needs the same array for
// ScriptEditor, so recomputing it would run the whole table twice per locale
// change for no benefit.
function PlaceholdersHelp({ placeholders }: { placeholders: ScriptPlaceholder[] }) {
  const { t } = useTranslation();
  return (
    <TooltipProvider>
      <Tooltip>
        <TooltipTrigger asChild>
          <IconInfoCircle className="h-3.5 w-3.5 text-muted-foreground/50 hover:text-muted-foreground cursor-help shrink-0" />
        </TooltipTrigger>
        <TooltipContent className="max-w-xs" align="start">
          <p className="text-xs font-medium mb-1">{t("sentry:availablePlaceholders")}</p>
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

function PromptField({
  value,
  onChange,
  error,
}: {
  value: string;
  onChange: (v: string) => void;
  error?: string;
}) {
  const { t } = useTranslation();
  const errorId = useId();
  // Memoized because ScriptEditor keys its completion-provider registration on
  // `placeholders` identity. This used to be a module-scope const, so it was
  // stable for free; now that it is built from `t`, a fresh array on every
  // render would re-register the provider on every keystroke. The tooltip below
  // shares this array rather than building its own.
  const placeholders = useMemo(() => sentryIssueWatchPlaceholders(t), [t]);
  return (
    <div className="space-y-1.5">
      <div className="flex items-center gap-1.5">
        <Label>{t("sentry:taskPrompt")}</Label>
        <PlaceholdersHelp placeholders={placeholders} />
      </div>
      <SettingsPromptEditor
        value={value}
        onChange={onChange}
        placeholders={placeholders}
        promptReferences
        ariaLabel={t("sentry:taskPrompt")}
        testId="sentry-issue-watch-prompt-editor"
        help={
          <p className="text-xs text-muted-foreground">
            {/* The `{{` token is passed as a value so it never reaches the catalog,
                where i18next would interpolate it away. */}
            {t("sentry:promptFieldHelp", { token: "{{" })}
          </p>
        }
      />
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
      description={t("sentry:workspaceHelp")}
      value={value}
      onChange={onChange}
      placeholder={t("sentry:selectWorkspace")}
      items={workspaces.map((w) => ({ id: w.id, label: w.name }))}
      disabled={disabled}
      error={error}
    />
  );
}

// useWorkspaceInstances loads the workspace's Sentry instances for the required
// instance selector and auto-selects the sole instance on a fresh create.
function useWorkspaceInstances(
  open: boolean,
  workspaceId: string,
  hasWatch: boolean,
  setForm: FormSetter,
) {
  const [instances, setInstances] = useState<SentryConfig[]>([]);
  useEffect(() => {
    if (!open || !workspaceId) {
      setInstances([]);
      return;
    }
    let cancelled = false;
    listSentryInstances(workspaceId)
      .then((list) => {
        if (!cancelled) setInstances(list);
      })
      .catch(() => {
        if (!cancelled) setInstances([]);
      });
    return () => {
      cancelled = true;
    };
  }, [open, workspaceId]);
  useEffect(() => {
    if (hasWatch || instances.length !== 1) return;
    setForm((p) => (p.sentryInstanceId ? p : { ...p, sentryInstanceId: instances[0].id }));
  }, [hasWatch, instances, setForm]);
  return instances;
}

function InstancePicker({
  instances,
  value,
  onChange,
  disabled,
  error,
}: {
  instances: SentryConfig[];
  value: string;
  onChange: (v: string) => void;
  disabled?: boolean;
  error?: string;
}) {
  const { t } = useTranslation();
  const noInstances = instances.length === 0;
  return (
    <SelectField
      label={t("sentry:sentryInstance")}
      description={t("sentry:sentryInstanceHelp")}
      value={value}
      onChange={onChange}
      placeholder={noInstances ? t("sentry:noInstancesInWorkspace") : t("sentry:selectAnInstance")}
      items={instances.map((i) => ({ id: i.id, label: i.name }))}
      disabled={disabled || noInstances}
      error={error}
    />
  );
}

type WatchErrors = { workflow?: string; workflowStep?: string };

function AutomationFields({
  form,
  setForm,
  errors,
}: {
  form: FormState;
  setForm: FormSetter;
  errors: WatchErrors;
}) {
  const { t } = useTranslation();
  const { workflows, agentProfiles, dynamicRoutingEnabled, allExecutorProfiles } = useFormData(
    form.workspaceId,
  );
  const { steps, loading: stepsLoading } = useWorkflowSteps(form.workflowId);
  return (
    <>
      <div className="grid grid-cols-2 gap-4">
        <SelectField
          label={t("sentry:workflow")}
          description={t("sentry:workflowHelp")}
          value={form.workflowId}
          onChange={(v) => setForm((p) => ({ ...p, workflowId: v, workflowStepId: "" }))}
          placeholder={t("sentry:selectWorkflow")}
          items={workflows.map((w) => ({ id: w.id, label: w.name }))}
          error={errors.workflow}
        />
        <SelectField
          label={t("sentry:workflowStep")}
          description={t("sentry:workflowStepHelp")}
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
          label={t("sentry:agentProfile")}
          description={t("sentry:fallsBackToStepDefault")}
          profiles={agentProfiles}
          value={form.agentProfileId || STEP_DEFAULT}
          onValueChange={(v) => setForm((p) => ({ ...p, agentProfileId: resolveProfileId(v) }))}
          profileFilter={(profile) =>
            !profile.cli_passthrough && isSelectableAgentProfile(profile, dynamicRoutingEnabled)
          }
          fallback={{ value: STEP_DEFAULT, label: t("sentry:useStepDefault") }}
          placeholder={t("sentry:useStepDefault")}
          testId="sentry-issue-watch-agent-profile"
        />
        <SelectField
          label={t("sentry:executorProfile")}
          description={t("sentry:fallsBackToStepDefault")}
          value={form.executorProfileId}
          onChange={(v) => setForm((p) => ({ ...p, executorProfileId: v }))}
          placeholder={t("sentry:useStepDefault")}
          items={allExecutorProfiles.map((p) => ({ id: p.id, label: p.name }))}
        />
      </div>
    </>
  );
}

function SettingsFields({ form, setForm }: { form: FormState; setForm: FormSetter }) {
  const { t } = useTranslation();
  return (
    <>
      <div className="space-y-1.5">
        <Label>{t("sentry:pollIntervalSeconds")}</Label>
        <p className="text-xs text-muted-foreground">{t("sentry:pollIntervalHelp")}</p>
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
          <Label>{t("sentry:enabled")}</Label>
          <p className="text-xs text-muted-foreground">{t("sentry:enabledHelp")}</p>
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

// useWatchOrgs loads the org list for the org dropdown and auto-selects the
// sole org on a fresh create (with one choice there is nothing to pick).
function useWatchOrgs(
  open: boolean,
  workspaceId: string,
  instanceId: string,
  hasWatch: boolean,
  setForm: FormSetter,
) {
  const [orgs, setOrgs] = useState<string[]>([]);
  useEffect(() => {
    if (!open || !instanceId) {
      setOrgs([]);
      return;
    }
    setOrgs([]);
    let cancelled = false;
    listSentryOrganizations(workspaceId, instanceId)
      .then((res) => {
        if (!cancelled) setOrgs((res.organizations ?? []).map((o) => o.slug));
      })
      .catch(() => {
        if (!cancelled) setOrgs([]);
      });
    return () => {
      cancelled = true;
    };
  }, [open, workspaceId, instanceId]);
  useEffect(() => {
    if (hasWatch || orgs.length !== 1) return;
    setForm((p) => (p.orgSlug ? p : { ...p, orgSlug: orgs[0] }));
  }, [hasWatch, orgs, setForm]);
  return orgs;
}

export function SentryIssueWatchDialog(props: Props) {
  const activeWorkspaceId = useAppStore((s) => s.workspaces.activeId);
  const workspaceId = props.workspaceId ?? activeWorkspaceId ?? "";
  if (!props.open) return null;
  return (
    <WatchDialogOpening
      key={JSON.stringify([
        workspaceId,
        props.watch?.id,
        props.watch?.workspaceId,
        props.watch?.sentryInstanceId,
      ])}
      {...props}
      workspaceId={workspaceId}
    />
  );
}

function fieldError(attempted: boolean, valid: boolean, t: (key: string) => string, key: string) {
  return attempted && !valid ? t(key) : undefined;
}

function sentryWatchErrors(
  form: FormState,
  watch: SentryIssueWatch | null,
  attempted: boolean,
  t: (key: string) => string,
) {
  return {
    workspace: fieldError(attempted, Boolean(form.workspaceId), t, "common:watchSelectWorkspace"),
    instance: fieldError(
      attempted,
      Boolean(watch || form.sentryInstanceId),
      t,
      "sentry:watchSelectInstance",
    ),
    org: fieldError(attempted, Boolean(form.orgSlug.trim()), t, "sentry:watchSelectOrganization"),
    projects: fieldError(
      attempted,
      form.projectSlugs.length > 0,
      t,
      "sentry:watchSelectAtLeastOneProject",
    ),
    workflow: fieldError(attempted, Boolean(form.workflowId), t, "common:watchSelectWorkflow"),
    workflowStep: fieldError(
      attempted,
      Boolean(form.workflowStepId),
      t,
      "common:watchSelectWorkflowStep",
    ),
    prompt: fieldError(attempted, Boolean(form.prompt.trim()), t, "common:watchEnterPrompt"),
  };
}

function sentryWatchInvalid(form: FormState, watch: SentryIssueWatch | null) {
  const pollInterval = Number(form.pollInterval);
  return (
    !form.workspaceId ||
    (!watch && !form.sentryInstanceId) ||
    !form.orgSlug.trim() ||
    form.projectSlugs.length === 0 ||
    !form.workflowId ||
    !form.workflowStepId ||
    !form.prompt.trim() ||
    parseMaxInflightTasks(form.maxInflightTasks) === "invalid" ||
    !Number.isInteger(pollInterval) ||
    pollInterval < 60 ||
    pollInterval > 3600
  );
}

function SentryWatchFields({
  form,
  updateForm,
  errors,
  instances,
  orgs,
  watch,
  workspaceLocked,
}: {
  form: FormState;
  updateForm: FormSetter;
  errors: ReturnType<typeof sentryWatchErrors>;
  instances: SentryConfig[];
  orgs: string[];
  watch: SentryIssueWatch | null;
  workspaceLocked: boolean;
}) {
  return (
    <div className="space-y-5">
      <WorkspacePicker
        value={form.workspaceId}
        onChange={(v) => updateForm((p) => clearWorkspaceScopedForm(p, v))}
        disabled={workspaceLocked}
        error={errors.workspace}
      />
      <InstancePicker
        instances={instances}
        value={form.sentryInstanceId}
        onChange={(v) =>
          updateForm((p) => ({ ...p, sentryInstanceId: v, orgSlug: "", projectSlugs: [] }))
        }
        disabled={!!watch}
        error={errors.instance}
      />
      <Separator />
      <FilterFields form={form} setForm={updateForm} orgs={orgs} errors={errors} />
      <Separator />
      <AutomationFields form={form} setForm={updateForm} errors={errors} />
      <Separator />
      <PromptField
        value={form.prompt}
        onChange={(v) => updateForm((p) => ({ ...p, prompt: v }))}
        error={errors.prompt}
      />
      <Separator />
      <SettingsFields form={form} setForm={updateForm} />
    </div>
  );
}

function useLiveRef() {
  const live = useRef(false);
  useLayoutEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
    };
  }, []);
  return live;
}

function WatchDialogOpening({
  open,
  onOpenChange,
  watch,
  workspaceId,
  onCreate,
  onUpdate,
  onStaleError,
}: Props) {
  const { t } = useTranslation();
  const [saving, setSaving] = useState(false);
  const [form, setForm] = useState<FormState>(() =>
    watch ? formStateFromWatch(watch) : makeEmptyForm(workspaceId ?? ""),
  );
  const live = useLiveRef();
  const changeOpen = useCallback(
    (nextOpen: boolean) => {
      if (!nextOpen) live.current = false;
      onOpenChange(nextOpen);
    },
    [onOpenChange],
  );

  const instances = useWorkspaceInstances(open, form.workspaceId, !!watch, setForm);
  const orgs = useWatchOrgs(open, form.workspaceId, form.sentryInstanceId, !!watch, setForm);

  const [attempted, setAttempted] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const updateForm = useCallback<FormSetter>(
    (action) => {
      setError(null);
      setForm(action);
    },
    [setForm],
  );
  const workspaceLocked = true;
  const errors = sentryWatchErrors(form, watch, attempted, t);

  const handleSave = useCallback(async () => {
    const maxInflight = parseMaxInflightTasks(form.maxInflightTasks);
    if (maxInflight === "invalid" || !live.current) return;
    setSaving(true);
    setError(null);
    try {
      const payload = buildWatchPayload(form, maxInflight);
      if (watch) {
        await onUpdate(watch.id, watch.workspaceId, payload);
      } else {
        await onCreate({
          ...payload,
          workspaceId: form.workspaceId,
          sentryInstanceId: form.sentryInstanceId,
        });
      }
      if (live.current) changeOpen(false);
    } catch (cause) {
      if (live.current)
        setError(cause instanceof Error ? cause.message : t("sentry:watchSaveFailed"));
      else onStaleError?.(cause, watchSaveOperation(watch));
    } finally {
      if (live.current) setSaving(false);
    }
  }, [changeOpen, form, onCreate, onStaleError, onUpdate, t, watch]);
  const submit = () => {
    setAttempted(true);
    setError(null);
    if (sentryWatchInvalid(form, watch)) return;
    void handleSave();
  };

  return (
    <SettingsDialog
      open={open}
      onOpenChange={changeOpen}
      size="wide"
      title={watch ? t("sentry:editSentryWatcher") : t("sentry:createSentryWatcher")}
      description={t("sentry:watchDialogDescription")}
      contentTestId="sentry-issue-watch-dialog"
      error={error ? <SettingsOperationError title={error} /> : undefined}
      footer={
        <WatchDialogActions
          onCancel={() => changeOpen(false)}
          onSubmit={submit}
          saving={saving}
          submitLabel={watch ? t("sentry:update") : t("sentry:create")}
          savingLabel={t("sentry:saving")}
        />
      }
    >
      <SentryWatchFields
        form={form}
        updateForm={updateForm}
        errors={errors}
        instances={instances}
        orgs={orgs}
        watch={watch}
        workspaceLocked={workspaceLocked}
      />
    </SettingsDialog>
  );
}
