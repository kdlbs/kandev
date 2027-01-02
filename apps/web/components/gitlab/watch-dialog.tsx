"use client";

import { useCallback, useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { WatchDialogActions } from "@/components/settings/watch-dialog-actions";
import { SettingsFieldError, SettingsOperationError } from "@/components/settings/settings-error";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { AgentProfilePickerField } from "@/components/settings/agent-profile-picker";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { WatcherRepositoryFields } from "@/components/watcher-repository-fields";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { useWorkflowSteps, stepPlaceholder } from "@/hooks/use-workflow-steps";
import { useWorkflows } from "@/hooks/use-workflows";
import { STEP_DEFAULT, resolveProfileId } from "@/lib/watcher-profile-default";
import { isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import type {
  CreateIssueWatchRequest,
  CreateReviewWatchRequest,
  UpdateIssueWatchRequest,
  UpdateReviewWatchRequest,
} from "@/lib/api/domains/gitlab-api";
import type { IssueWatch, ReviewWatch } from "@/lib/types/gitlab";
import {
  buildWatchPayload,
  makeWatchForm,
  watchFormFromWatch,
  type GitLabWatchForm,
  type GitLabWatchKind,
} from "./watch-form";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { SettingsPromptEditor } from "@/components/settings/settings-prompt-editor";
import { gitlabIssueWatchPlaceholders } from "./issue-watch-placeholders";
import { gitlabReviewWatchPlaceholders } from "./review-watch-placeholders";

type Watch = ReviewWatch | IssueWatch;
type CreateRequest = CreateReviewWatchRequest | CreateIssueWatchRequest;
type UpdateRequest = UpdateReviewWatchRequest | UpdateIssueWatchRequest;

export type GitLabWatchDialogProps = {
  kind: GitLabWatchKind;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  watch: Watch | null;
  workspaceId: string;
  onCreate: (request: CreateRequest) => Promise<unknown>;
  onUpdate: (id: string, request: UpdateRequest) => Promise<unknown>;
  onStaleError?: (error: unknown) => void;
};

type SelectItemShape = { id: string; label: string };

function SelectField(props: {
  label: string;
  description: string;
  value: string;
  onChange: (value: string) => void;
  placeholder: string;
  items: SelectItemShape[];
  disabled?: boolean;
  error?: string;
}) {
  const id = useId();
  const errorId = `${id}-error`;
  return (
    <div className="min-w-0 space-y-1.5">
      <Label htmlFor={id}>{props.label}</Label>
      <p className="text-xs text-muted-foreground">{props.description}</p>
      <Select
        value={props.value || undefined}
        onValueChange={props.onChange}
        disabled={props.disabled}
      >
        <SelectTrigger
          id={id}
          className="w-full cursor-pointer"
          aria-invalid={Boolean(props.error)}
          aria-describedby={props.error ? errorId : undefined}
        >
          <SelectValue placeholder={props.placeholder} />
        </SelectTrigger>
        <SelectContent>
          {props.items.map((item) => (
            <SelectItem key={item.id} value={item.id}>
              {item.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {props.error && <SettingsFieldError id={errorId}>{props.error}</SettingsFieldError>}
    </div>
  );
}

function SectionTitle({ children }: { children: React.ReactNode }) {
  return <h3 className="border-b pb-2 text-sm font-medium">{children}</h3>;
}

function useDialogData(workspaceId: string, workflowId: string) {
  useSettingsData(true);
  useWorkflows(workspaceId, true);
  const workflows = useAppStore((state) => state.workflows.items).filter((item) => !item.hidden);
  const agentProfiles = useAppStore((state) => state.agentProfiles.items);
  const dynamicRoutingEnabled = useFeature("dynamicAgentRouting");
  const executors = useAppStore((state) => state.executors.items);
  const executorProfiles = useMemo(
    () =>
      executors
        .filter((item) => item.type !== "local" && item.type !== "local_pc")
        .flatMap((item) => item.profiles ?? []),
    [executors],
  );
  const { steps, loading } = useWorkflowSteps(workflowId);
  return {
    workflows,
    agentProfiles,
    dynamicRoutingEnabled,
    executorProfiles,
    steps,
    stepsLoading: loading,
  };
}

function FilterFields({ kind, form, setForm }: Omit<FormFieldsProps, "errors">) {
  const { t } = useTranslation();
  return (
    <div className="space-y-4">
      <SectionTitle>{t("gitlab:match")}</SectionTitle>
      <div className="space-y-1.5">
        <Label htmlFor={`${kind}-watch-projects`}>{t("gitlab:projectPaths")}</Label>
        <p className="text-xs text-muted-foreground">
          {t("gitlab:optionalCommaSeparatedNamespaceProjectPaths")}
        </p>
        <Input
          id={`${kind}-watch-projects`}
          value={form.projectPaths}
          onChange={(event) =>
            setForm((current) => ({ ...current, projectPaths: event.target.value }))
          }
          // Sample namespace/project paths, i.e. the shape of the GitLab data the
          // field accepts. Not copy — a translated "group" would stop being a
          // usable example.
          // eslint-disable-next-line i18next/no-literal-string -- example project paths
          placeholder="group/api, group/web"
        />
      </div>
      {kind === "issue" && (
        <div className="space-y-1.5">
          <Label htmlFor="gitlab-watch-labels">{t("gitlab:labels")}</Label>
          <p className="text-xs text-muted-foreground">
            {t("gitlab:optionalCommaSeparatedGitlabLabelsThat")}
          </p>
          <Input
            id="gitlab-watch-labels"
            value={form.labels}
            onChange={(event) => setForm((current) => ({ ...current, labels: event.target.value }))}
            // Sample GitLab label names — user data, like the labels the user
            // will actually type here.
            // eslint-disable-next-line i18next/no-literal-string -- example label names
            placeholder="bug, priority::high"
          />
        </div>
      )}
      <div className="space-y-1.5">
        <Label htmlFor={`${kind}-watch-query`}>{t("gitlab:gitlabQueryParameters")}</Label>
        <p className="text-xs text-muted-foreground">
          {kind === "review"
            ? t("gitlab:leaveEmptyToMatchMergeRequests")
            : // The example is a literal GitLab API query string, so it is
              // interpolated rather than written into the catalog — a translated
              // (or pseudo-transliterated) copy of it would not parse.
              t("gitlab:optionalGitlabApiQueryParametersSuch", {
                example: "state=opened&milestone=Next",
              })}
        </p>
        <Input
          id={`${kind}-watch-query`}
          value={form.customQuery}
          onChange={(event) =>
            setForm((current) => ({ ...current, customQuery: event.target.value }))
          }
          // A literal GitLab API query parameter. It is submitted to GitLab
          // verbatim, so it is protocol, not copy.
          // eslint-disable-next-line i18next/no-literal-string -- GitLab API query parameter
          placeholder="state=opened"
          className="font-mono text-xs"
        />
      </div>
      {kind === "review" && (
        <SelectField
          label={t("gitlab:reviewScope")}
          description={t("gitlab:chooseWhetherToIncludeOnlyDirect")}
          value={form.reviewScope}
          onChange={(value) =>
            setForm((current) => ({
              ...current,
              reviewScope: value as GitLabWatchForm["reviewScope"],
            }))
          }
          placeholder={t("gitlab:directRequests")}
          items={[
            { id: "user", label: t("gitlab:directRequests") },
            { id: "user_and_teams", label: t("gitlab:directAndGroupCompatibleRequests") },
          ]}
        />
      )}
    </div>
  );
}

type WatchErrors = {
  workflow?: string;
  workflowStep?: string;
  prompt?: string;
  pollInterval?: string;
  maxInflight?: string;
};

type FormFieldsProps = {
  kind: GitLabWatchKind;
  form: GitLabWatchForm;
  setForm: React.Dispatch<React.SetStateAction<GitLabWatchForm>>;
  errors: WatchErrors;
};

function AutomationFields({ kind, form, setForm, errors }: FormFieldsProps) {
  const { t } = useTranslation();
  const stepDefaultLabel = t("common:useStepDefaultOption");
  const data = useDialogData(form.workspaceId, form.workflowId);
  const placeholders = useMemo(
    () => (kind === "review" ? gitlabReviewWatchPlaceholders(t) : gitlabIssueWatchPlaceholders(t)),
    [kind, t],
  );
  return (
    <div className="space-y-4">
      <SectionTitle>{t("gitlab:taskAutomation")}</SectionTitle>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <SelectField
          label={t("gitlab:workflow")}
          description={t("gitlab:workflowThatReceivesNewTasks")}
          value={form.workflowId}
          onChange={(workflowId) =>
            setForm((current) => ({ ...current, workflowId, workflowStepId: "" }))
          }
          placeholder={t("gitlab:selectWorkflow")}
          items={data.workflows.map((item) => ({ id: item.id, label: item.name }))}
          error={errors.workflow}
        />
        <SelectField
          label={t("gitlab:workflowStep")}
          description={t("gitlab:initialStepForEachNewTask")}
          value={form.workflowStepId}
          onChange={(workflowStepId) => setForm((current) => ({ ...current, workflowStepId }))}
          placeholder={stepPlaceholder(form.workflowId, data.stepsLoading, data.steps.length)}
          items={data.steps.map((item) => ({ id: item.id, label: item.name }))}
          disabled={!form.workflowId || data.stepsLoading || data.steps.length === 0}
          error={errors.workflowStep}
        />
      </div>
      <WatcherRepositoryFields
        workspaceId={form.workspaceId}
        repositoryId={form.repositoryId}
        baseBranch={form.baseBranch}
        onRepositoryChange={(repositoryId) =>
          setForm((current) => ({ ...current, repositoryId, baseBranch: "" }))
        }
        onBaseBranchChange={(baseBranch) => setForm((current) => ({ ...current, baseBranch }))}
      />
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <AgentProfilePickerField
          label={t("gitlab:agentProfile")}
          description={t("gitlab:optionalOtherwiseUsesTheWorkflowStep")}
          profiles={data.agentProfiles}
          value={form.agentProfileId || STEP_DEFAULT}
          onValueChange={(value) =>
            setForm((current) => ({ ...current, agentProfileId: resolveProfileId(value) }))
          }
          profileFilter={(profile) => isSelectableAgentProfile(profile, data.dynamicRoutingEnabled)}
          fallback={{ value: STEP_DEFAULT, label: stepDefaultLabel }}
          placeholder={stepDefaultLabel}
          testId="gitlab-watch-agent-profile"
        />
        <SelectField
          label={t("gitlab:executorProfile")}
          description={t("gitlab:optionalOtherwiseUsesTheWorkflowStep")}
          value={form.executorProfileId || STEP_DEFAULT}
          onChange={(value) =>
            setForm((current) => ({ ...current, executorProfileId: resolveProfileId(value) }))
          }
          placeholder={stepDefaultLabel}
          items={[
            { id: STEP_DEFAULT, label: stepDefaultLabel },
            ...data.executorProfiles.map((item) => ({ id: item.id, label: item.name })),
          ]}
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${kind}-watch-prompt`}>{t("gitlab:taskPrompt")}</Label>
        <p className="text-xs text-muted-foreground">{t("gitlab:promptSentToTheSelectedAgent")}</p>
        <SettingsPromptEditor
          value={form.prompt}
          onChange={(value) => setForm((current) => ({ ...current, prompt: value }))}
          placeholders={placeholders}
          promptReferences
          ariaLabel={t("gitlab:taskPrompt")}
          testId={`${kind}-watch-prompt-editor`}
          help={
            <p className="text-xs text-muted-foreground">
              {t("gitlab:promptSentToTheSelectedAgent")}
            </p>
          }
        />
        {errors.prompt && <SettingsFieldError>{errors.prompt}</SettingsFieldError>}
      </div>
    </div>
  );
}

function ScheduleFields({ kind, form, setForm, errors }: FormFieldsProps) {
  const { t } = useTranslation();
  return (
    <div className="space-y-4">
      <SectionTitle>{t("gitlab:pollingAndCleanup")}</SectionTitle>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor={`${kind}-watch-interval`}>{t("gitlab:pollIntervalSeconds")}</Label>
          <p className="text-xs text-muted-foreground">{t("gitlab:between60And3600Seconds")}</p>
          <Input
            id={`${kind}-watch-interval`}
            type="number"
            min={60}
            max={3600}
            value={form.pollIntervalSeconds}
            aria-invalid={Boolean(errors.pollInterval)}
            onChange={(event) =>
              setForm((current) => ({ ...current, pollIntervalSeconds: event.target.value }))
            }
          />
          {errors.pollInterval && <SettingsFieldError>{errors.pollInterval}</SettingsFieldError>}
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={`${kind}-watch-inflight`}>{t("gitlab:maximumInFlightTasks")}</Label>
          <p className="text-xs text-muted-foreground">
            {t("gitlab:optionalCapPollingResumesWhenActive")}
          </p>
          <Input
            id={`${kind}-watch-inflight`}
            type="number"
            min={1}
            value={form.maxInflightTasks}
            aria-invalid={Boolean(errors.maxInflight)}
            onChange={(event) =>
              setForm((current) => ({ ...current, maxInflightTasks: event.target.value }))
            }
            placeholder={t("gitlab:noLimit")}
          />
          {errors.maxInflight && <SettingsFieldError>{errors.maxInflight}</SettingsFieldError>}
        </div>
      </div>
      <SelectField
        label={t("gitlab:cleanupPolicy")}
        description={t("gitlab:controlsTaskDeletionWhenTheGitlab")}
        value={form.cleanupPolicy}
        onChange={(value) =>
          setForm((current) => ({
            ...current,
            cleanupPolicy: value as GitLabWatchForm["cleanupPolicy"],
          }))
        }
        placeholder={t("gitlab:auto")}
        items={[
          { id: "auto", label: t("gitlab:autoKeepEngagedTasks") },
          { id: "always", label: t("gitlab:alwaysDelete") },
          { id: "never", label: t("gitlab:neverDelete") },
        ]}
      />
    </div>
  );
}

function dialogTitle(t: TFunction, kind: GitLabWatchKind, editing: boolean): string {
  if (kind === "review") {
    return editing ? t("gitlab:editReviewWatch") : t("gitlab:createReviewWatch");
  }
  return editing ? t("gitlab:editIssueWatch") : t("gitlab:createIssueWatch");
}

function useWatchSave(props: GitLabWatchDialogProps, payload: CreateRequest | null) {
  const { watch, onCreate, onUpdate, onOpenChange, onStaleError } = props;
  const { t } = useTranslation();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const live = useRef(false);
  useLayoutEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
    };
  }, []);
  const changeOpen = useCallback(
    (open: boolean) => {
      if (!open) live.current = false;
      onOpenChange(open);
    },
    [onOpenChange],
  );
  const save = useCallback(async () => {
    if (!payload || !live.current) return;
    setSaving(true);
    setError("");
    try {
      if (watch) {
        const { workspace_id: _workspaceId, ...update } = payload;
        await onUpdate(watch.id, update);
      } else {
        await onCreate(payload);
      }
      if (live.current) changeOpen(false);
    } catch (cause) {
      if (live.current) {
        setError(cause instanceof Error ? cause.message : t("gitlab:gitlabWatchCouldNotBeSaved"));
      } else {
        onStaleError?.(cause);
      }
    } finally {
      if (live.current) setSaving(false);
    }
  }, [changeOpen, onCreate, onStaleError, onUpdate, payload, t, watch]);
  return { saving, error, setError, save, changeOpen };
}

export function GitLabWatchDialog(props: GitLabWatchDialogProps) {
  if (!props.open) return null;
  return (
    <WatchDialogOpening
      key={JSON.stringify([props.kind, props.workspaceId, props.watch?.id ?? null])}
      {...props}
    />
  );
}

function gitlabWatchErrors(
  form: GitLabWatchForm,
  attempted: boolean,
  pollIntervalInvalid: boolean,
  inflightInvalid: boolean,
  t: (key: string) => string,
): WatchErrors {
  return {
    workflow: attempted && !form.workflowId ? t("common:watchSelectWorkflow") : undefined,
    workflowStep:
      attempted && !form.workflowStepId ? t("common:watchSelectWorkflowStep") : undefined,
    prompt: attempted && !form.prompt.trim() ? t("common:watchEnterPrompt") : undefined,
    pollInterval:
      attempted && pollIntervalInvalid ? t("gitlab:watchPollIntervalInvalid") : undefined,
    maxInflight: attempted && inflightInvalid ? t("gitlab:watchMaxInflightInvalid") : undefined,
  };
}

function gitlabPollIntervalInvalid(form: GitLabWatchForm) {
  const pollInterval = Number(form.pollIntervalSeconds);
  return !Number.isInteger(pollInterval) || pollInterval < 60 || pollInterval > 3600;
}

function gitlabWatchInvalid(
  form: GitLabWatchForm,
  pollIntervalInvalid: boolean,
  inflightInvalid: boolean,
) {
  return (
    !form.workspaceId ||
    !form.workflowId ||
    !form.workflowStepId ||
    !form.prompt.trim() ||
    pollIntervalInvalid ||
    inflightInvalid
  );
}

function WatchDialogOpening(props: GitLabWatchDialogProps) {
  const { kind, watch, workspaceId } = props;
  const { t } = useTranslation();
  const [form, setForm] = useState(() =>
    watch ? watchFormFromWatch(kind, watch) : makeWatchForm(kind, workspaceId),
  );
  const payload = buildWatchPayload(kind as "review", form, Boolean(watch)) as CreateRequest | null;
  const { saving, error, setError, save, changeOpen } = useWatchSave(props, payload);
  const [attempted, setAttempted] = useState(false);
  const updateForm = useCallback<React.Dispatch<React.SetStateAction<GitLabWatchForm>>>(
    (action) => {
      setError("");
      setForm(action);
    },
    [setError],
  );
  const inflight = Number(form.maxInflightTasks);
  const pollIntervalInvalid = gitlabPollIntervalInvalid(form);
  const inflightInvalid =
    form.maxInflightTasks.trim() !== "" && (!Number.isInteger(inflight) || inflight < 1);
  const errors = gitlabWatchErrors(form, attempted, pollIntervalInvalid, inflightInvalid, t);
  const submit = () => {
    setAttempted(true);
    setError("");
    if (gitlabWatchInvalid(form, pollIntervalInvalid, inflightInvalid)) return;
    void save();
  };
  return (
    <SettingsDialog
      open
      onOpenChange={changeOpen}
      size="wide"
      title={dialogTitle(t, kind, Boolean(watch))}
      description={
        kind === "review"
          ? t("gitlab:reviewWatchDialogDescription")
          : t("gitlab:issueWatchDialogDescription")
      }
      contentTestId="gitlab-watch-dialog"
      error={error ? <SettingsOperationError title={error} /> : undefined}
      footer={
        <WatchDialogActions
          onCancel={() => changeOpen(false)}
          onSubmit={submit}
          saving={saving}
          submitLabel={watch ? t("gitlab:updateWatch") : t("gitlab:createWatch")}
          savingLabel={t("gitlab:saving")}
        />
      }
    >
      <div className="space-y-6">
        <FilterFields kind={kind} form={form} setForm={updateForm} />
        <AutomationFields kind={kind} form={form} setForm={updateForm} errors={errors} />
        <ScheduleFields kind={kind} form={form} setForm={updateForm} errors={errors} />
      </div>
    </SettingsDialog>
  );
}
