"use client";

import { watchSaveOperation } from "@/components/integrations/watch-stale-error";
import { useId, useState, useEffect, useLayoutEffect, useRef, useCallback, useMemo } from "react";
import { Separator } from "@kandev/ui/separator";
import { Label } from "@kandev/ui/label";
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
import { SettingsFields } from "./linear-issue-watch-fields";
import { FilterFields, SelectField } from "./linear-issue-watch-filter-fields";
import { linearIssueWatchPlaceholders } from "./linear-issue-watch-placeholders";
import { STEP_DEFAULT, resolveProfileId } from "@/lib/watcher-profile-default";
import { WatcherRepositoryFields } from "@/components/watcher-repository-fields";
import { isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import {
  type FormState,
  buildWatchPayload,
  formStateFromWatch,
  filterIsEmpty,
  parseMaxInflightTasks,
  makeEmptyForm,
  switchWatchWorkspace,
} from "./linear-issue-watch-form";
import type {
  CreateLinearIssueWatchInput,
  LinearIssueWatch,
  UpdateLinearIssueWatchInput,
} from "@/lib/types/linear";
import { useTranslation } from "react-i18next";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  watch: LinearIssueWatch | null;
  workspaceId?: string;
  onCreate: (req: CreateLinearIssueWatchInput) => Promise<unknown>;
  onUpdate: (id: string, req: UpdateLinearIssueWatchInput) => Promise<unknown>;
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

function PlaceholdersHelp() {
  const { t } = useTranslation();
  const placeholders = useMemo(() => linearIssueWatchPlaceholders(t), [t]);
  return (
    <TooltipProvider>
      <Tooltip>
        <TooltipTrigger asChild>
          <IconInfoCircle className="h-3.5 w-3.5 text-muted-foreground/50 hover:text-muted-foreground cursor-help shrink-0" />
        </TooltipTrigger>
        <TooltipContent className="max-w-xs" align="start">
          <p className="text-xs font-medium mb-1">{t("linear:availablePlaceholders")}</p>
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
  // Memoized because `ScriptEditor` keys its Monaco completion-provider
  // registration on `placeholders` identity. This used to be a module-scope
  // const, so it was stable for free; now that it is built from `t`, a fresh
  // array on every render would re-register the provider on every keystroke.
  const placeholders = useMemo(() => linearIssueWatchPlaceholders(t), [t]);
  return (
    <div className="space-y-1.5">
      <div className="flex items-center gap-1.5">
        <Label>{t("linear:taskPrompt")}</Label>
        <PlaceholdersHelp />
      </div>
      <SettingsPromptEditor
        value={value}
        onChange={onChange}
        placeholders={placeholders}
        promptReferences
        ariaLabel={t("linear:taskPrompt")}
        testId="linear-issue-watch-prompt-editor"
        help={
          <p className="text-xs text-muted-foreground">
            {/* The `{{` token is passed as a value so it never reaches the catalog,
                where i18next would interpolate it away. */}
            {t("linear:promptFieldHelp", { token: "{{" })}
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
      description={t("linear:workspaceHelp")}
      value={value}
      onChange={onChange}
      placeholder={t("linear:selectWorkspace")}
      items={workspaces.map((w) => ({ id: w.id, label: w.name }))}
      disabled={disabled}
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
        <SelectField
          label={t("linear:workflow")}
          description={t("linear:workflowHelp")}
          value={form.workflowId}
          onChange={(v) => setForm((p) => ({ ...p, workflowId: v, workflowStepId: "" }))}
          placeholder={t("linear:selectWorkflow")}
          items={workflows.map((w) => ({ id: w.id, label: w.name }))}
          error={errors.workflow}
        />
        <SelectField
          label={t("linear:workflowStep")}
          description={t("linear:workflowStepHelp")}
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
          label={t("linear:agentProfile")}
          description={t("linear:fallsBackToStepDefault")}
          profiles={agentProfiles}
          value={form.agentProfileId || STEP_DEFAULT}
          onValueChange={(v) => setForm((p) => ({ ...p, agentProfileId: resolveProfileId(v) }))}
          profileFilter={(profile) => isSelectableAgentProfile(profile, dynamicRoutingEnabled)}
          fallback={{ value: STEP_DEFAULT, label: stepDefaultLabel }}
          placeholder={stepDefaultLabel}
          testId="linear-issue-watch-agent-profile"
        />
        <SelectField
          label={t("linear:executorProfile")}
          description={t("linear:fallsBackToStepDefault")}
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

export function LinearIssueWatchDialog(props: Props) {
  const activeWorkspaceId = useAppStore((s) => s.workspaces.activeId);
  if (!props.open) return null;
  return (
    <WatchDialogOpening
      key={JSON.stringify([props.workspaceId, props.watch?.id, props.watch?.workspaceId])}
      {...props}
      defaultWorkspaceId={activeWorkspaceId ?? ""}
    />
  );
}

function useWatchOpening({
  watch,
  workspaceId,
  defaultWorkspaceId,
  onOpenChange,
}: Pick<Props, "watch" | "workspaceId" | "onOpenChange"> & { defaultWorkspaceId: string }) {
  const [saving, setSaving] = useState(false);
  const [form, setForm] = useState<FormState>(() =>
    watch ? formStateFromWatch(watch) : makeEmptyForm(workspaceId ?? defaultWorkspaceId),
  );
  const live = useRef(false);
  const submission = useRef<symbol | null>(null);
  useLayoutEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
    };
  }, []);
  useEffect(() => {
    if (!watch && !workspaceId && defaultWorkspaceId) {
      setForm((prev) => (prev.workspaceId ? prev : switchWatchWorkspace(prev, defaultWorkspaceId)));
    }
  }, [watch, workspaceId, defaultWorkspaceId]);
  const changeOpen = useCallback(
    (nextOpen: boolean) => {
      if (!nextOpen) live.current = false;
      onOpenChange(nextOpen);
    },
    [onOpenChange],
  );
  const changeWorkspace = useCallback(
    (nextWorkspace: string) => {
      if (nextWorkspace === form.workspaceId) return;
      submission.current = null;
      setSaving(false);
      setForm((prev) => switchWatchWorkspace(prev, nextWorkspace));
    },
    [form.workspaceId],
  );

  return { form, setForm, saving, setSaving, live, submission, changeOpen, changeWorkspace };
}

function linearWatchErrors(form: FormState, attempted: boolean, t: (key: string) => string) {
  return {
    workspace: attempted && !form.workspaceId ? t("common:watchSelectWorkspace") : undefined,
    workflow: attempted && !form.workflowId ? t("common:watchSelectWorkflow") : undefined,
    workflowStep:
      attempted && !form.workflowStepId ? t("common:watchSelectWorkflowStep") : undefined,
    prompt: attempted && !form.prompt.trim() ? t("common:watchEnterPrompt") : undefined,
    filter: attempted && filterIsEmpty(form) ? t("linear:watchFilterRequired") : undefined,
  };
}

function linearWatchInvalid(form: FormState) {
  return (
    !form.workspaceId ||
    !form.workflowId ||
    !form.workflowStepId ||
    !form.prompt.trim() ||
    filterIsEmpty(form) ||
    parseMaxInflightTasks(form.maxInflightTasks) === "invalid"
  );
}

function WatchDialogOpening({
  open,
  onOpenChange,
  watch,
  workspaceId,
  onCreate,
  onUpdate,
  onStaleError,
  defaultWorkspaceId,
}: Props & { defaultWorkspaceId: string }) {
  const { t } = useTranslation();
  const { form, setForm, saving, setSaving, live, submission, changeOpen, changeWorkspace } =
    useWatchOpening({ watch, workspaceId, defaultWorkspaceId, onOpenChange });

  const [attempted, setAttempted] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const updateForm = useCallback<React.Dispatch<React.SetStateAction<FormState>>>(
    (action) => {
      setError(null);
      setForm(action);
    },
    [setForm],
  );
  const workspaceLocked = !!watch || !!workspaceId;
  const errors = linearWatchErrors(form, attempted, t);

  const handleSave = useCallback(async () => {
    const payload = buildWatchPayload(form);
    if (!payload || !live.current || submission.current) return;
    const owner = Symbol();
    submission.current = owner;
    setSaving(true);
    setError(null);
    try {
      if (watch) {
        await onUpdate(watch.id, payload);
      } else {
        await onCreate({ ...payload, workspaceId: form.workspaceId });
      }
      if (live.current && submission.current === owner) changeOpen(false);
    } catch (cause) {
      if (live.current && submission.current === owner)
        setError(cause instanceof Error ? cause.message : t("linear:watchSaveFailed"));
      else onStaleError?.(cause, watchSaveOperation(watch));
    } finally {
      if (live.current && submission.current === owner) {
        submission.current = null;
        setSaving(false);
      }
    }
  }, [changeOpen, form, onCreate, onStaleError, onUpdate, t, watch]);
  const submit = () => {
    setAttempted(true);
    setError(null);
    if (linearWatchInvalid(form)) return;
    void handleSave();
  };

  return (
    <SettingsDialog
      open={open}
      onOpenChange={changeOpen}
      size="wide"
      title={watch ? t("linear:editLinearWatcher") : t("linear:createLinearWatcher")}
      description={t("linear:watchDialogDescription")}
      contentTestId="linear-issue-watch-dialog"
      error={error ? <SettingsOperationError title={error} /> : undefined}
      footer={
        <WatchDialogActions
          onCancel={() => changeOpen(false)}
          onSubmit={submit}
          saving={saving}
          submitLabel={watch ? t("linear:update") : t("linear:create")}
          savingLabel={t("linear:saving")}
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
        <Separator />
        <FilterFields form={form} setForm={updateForm} filterError={errors.filter} />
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
    </SettingsDialog>
  );
}
