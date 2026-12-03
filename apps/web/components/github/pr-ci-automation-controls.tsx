"use client";

import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import { useToast } from "@/components/toast-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useTaskCIAutomationOptions } from "@/hooks/domains/github/use-task-ci-options";
import {
  findCIAutomationStateForPR,
  findPRAutomationOptionsForPR,
  deriveCIAutomationQueueState,
  forkCIApprovalErrorKey,
} from "@/lib/github/ci-automation";
import { getTaskPRWorkflowAttention } from "@/components/github/pr-workflow-attention";
import type {
  ForkCIApprovalOptions,
  TaskCIAutomationOptions,
  TaskCIAutomationPatch,
  TaskCIPRAutomationState,
  TaskPR,
  TaskPRAutomationOptions,
} from "@/lib/types/github";
import { CIAutomationPromptDialog } from "@/components/github/pr-ci-automation-prompt-dialog";
import {
  CIAutomationErrorRow,
  CIAutomationHeader,
  CIAutomationOptionRows,
  CIAutomationPolicyRow,
} from "@/components/github/pr-ci-automation-rows";

function promptDefault(options: TaskCIAutomationOptions | null): string {
  return options?.auto_fix_prompt_override ?? options?.effective_auto_fix_prompt ?? "";
}

function scopedPatch(pr: TaskPR, patch: TaskCIAutomationPatch): TaskCIAutomationPatch {
  return { ...patch, repository_id: pr.repository_id ?? "", pr_number: pr.pr_number };
}

function automationDisabled(
  loading: boolean,
  saving: boolean,
  options: TaskCIAutomationOptions | null,
): boolean {
  return loading || saving || !options;
}

function automationHasError(
  pr: TaskPR,
  error: string | null,
  state: TaskCIPRAutomationState | undefined,
): boolean {
  if (error || state?.last_error) return true;
  return Boolean(forkCIApprovalErrorKey(getTaskPRWorkflowAttention(pr), state));
}

export function PRCIAutomationControls({ pr }: { pr: TaskPR }) {
  const {
    options,
    loading: optionsLoading,
    saving,
    error,
    refresh,
    update,
    resetPrompt,
    retryMerge,
  } = useTaskCIAutomationOptions(pr.task_id);
  const { toast } = useToast();
  const { t } = useTranslation();
  const { isFinePointer, isMobile } = useResponsiveBreakpoint();
  const [promptOpen, setPromptOpen] = useState(false);
  const [promptDraft, setPromptDraft] = useState("");
  const [open, setOpen] = useState(false);
  const automationState = findCIAutomationStateForPR(options?.pr_states, pr);
  const prOptions = findPRAutomationOptionsForPR(options?.pr_options, pr);
  const queueState = deriveCIAutomationQueueState(pr, prOptions, automationState);
  const forkCIPolicy = options?.fork_ci_approval;
  const hasError = automationHasError(pr, error, automationState);
  const enabledCount = countEnabledAutomation(prOptions, Boolean(forkCIPolicy?.enabled));
  const loading = optionsLoading;
  const summaryLoading = optionsLoading || !options;
  const touchTarget = isMobile || !isFinePointer;
  const rowHeight = touchTarget ? "min-h-11" : "min-h-7";

  useEffect(() => {
    setOpen(false);
  }, [pr.id, pr.task_id, pr.repository_id, pr.pr_number]);

  const openPromptEditor = useCallback(() => {
    setPromptDraft(promptDefault(options));
    setPromptOpen(true);
  }, [options]);

  const reportError = useCallback(
    (description: string) => {
      toast({ description, variant: "error" });
    },
    [toast],
  );

  // The five automation switches are scoped to this PR; every patch from the
  // switch rows below carries this PR's identity so the backend applies it
  // to this PR only instead of fanning out to every linked PR.
  const patchOption = useCallback(
    (patch: TaskCIAutomationPatch) => {
      Promise.resolve(update(scopedPatch(pr, patch))).catch(() =>
        reportError(t("github:failedToUpdateCiAutomation")),
      );
    },
    [pr, reportError, t, update],
  );

  // The auto-fix prompt override stays task-level (applies to every linked
  // PR), so this patch intentionally omits PR identity.
  const savePrompt = useCallback(() => {
    const value = promptDraft.trim();
    if (!value) return;
    Promise.resolve(update({ auto_fix_prompt_override: value }))
      .then(() => setPromptOpen(false))
      .catch(() => reportError(t("github:failedToSaveAutoFixPrompt")));
  }, [promptDraft, reportError, t, update]);

  const useDefaultPrompt = useCallback(() => {
    Promise.resolve(resetPrompt())
      .then(() => setPromptOpen(false))
      .catch(() => reportError(t("github:failedToResetAutoFixPrompt")));
  }, [reportError, resetPrompt, t]);

  const retryLoad = useCallback(() => {
    Promise.resolve(refresh()).catch(() =>
      reportError(t("github:failedToLoadCiAutomationOptions")),
    );
  }, [refresh, reportError, t]);

  const retryAutoMerge = useCallback(() => {
    Promise.resolve(retryMerge(pr.repository_id ?? "", pr.pr_number))
      .then(() => toast({ description: t("github:autoMergeRetryAccepted") }))
      .catch(() => reportError(t("github:failedToRetryAutoMerge")));
  }, [pr.pr_number, pr.repository_id, reportError, retryMerge, t, toast]);

  return (
    <PRCIAutomationView
      pr={pr}
      options={options}
      prOptions={prOptions}
      automationState={automationState}
      queueState={queueState}
      forkCIPolicy={forkCIPolicy}
      open={open}
      setOpen={setOpen}
      summary={automationSummary(t, summaryLoading, hasError, enabledCount)}
      loading={loading}
      saving={saving}
      hasError={hasError}
      loadError={error}
      rowHeight={rowHeight}
      disabled={automationDisabled(loading, saving, options)}
      promptOpen={promptOpen}
      promptDraft={promptDraft}
      onPromptChange={setPromptDraft}
      onPromptClose={() => setPromptOpen(false)}
      onPromptSave={savePrompt}
      onPromptReset={useDefaultPrompt}
      onEditPrompt={openPromptEditor}
      onPatchOption={patchOption}
      onRefresh={retryLoad}
      onRetryMerge={retryAutoMerge}
    />
  );
}

type PRCIAutomationViewProps = {
  pr: TaskPR;
  options: TaskCIAutomationOptions | null;
  prOptions: TaskPRAutomationOptions;
  automationState?: TaskCIPRAutomationState;
  queueState: ReturnType<typeof deriveCIAutomationQueueState>;
  forkCIPolicy?: ForkCIApprovalOptions;
  open: boolean;
  setOpen: (open: boolean) => void;
  summary: string;
  loading: boolean;
  saving: boolean;
  hasError: boolean;
  loadError: string | null;
  rowHeight: string;
  disabled: boolean;
  promptOpen: boolean;
  promptDraft: string;
  onPromptChange: (value: string) => void;
  onPromptClose: () => void;
  onPromptSave: () => void;
  onPromptReset: () => void;
  onEditPrompt: () => void;
  onPatchOption: (patch: TaskCIAutomationPatch) => void;
  onRefresh: () => void;
  onRetryMerge: () => void;
};

function PRCIAutomationView(props: PRCIAutomationViewProps) {
  const { t } = useTranslation();
  const {
    pr,
    options,
    prOptions,
    automationState,
    queueState,
    forkCIPolicy,
    open,
    setOpen,
    summary,
    loading,
    saving,
    hasError,
    loadError,
    rowHeight,
    disabled,
  } = props;

  return (
    <div
      data-testid="pr-ci-automation-controls"
      className="flex flex-col gap-1 border-t border-border/50 pt-2"
    >
      <Collapsible open={open} onOpenChange={setOpen}>
        <CollapsibleTrigger asChild>
          <Button
            type="button"
            variant="ghost"
            data-testid="pr-ci-automation-trigger"
            aria-label={`${t("github:automation")}, ${summary}`}
            className={`w-full cursor-pointer justify-between gap-2 px-1 text-xs text-muted-foreground ${rowHeight}`}
          >
            <span className="truncate">{t("github:automation")}</span>
            <span
              data-testid="pr-ci-automation-summary"
              className={`truncate text-[11px] ${hasError ? "text-destructive" : ""}`}
              aria-busy={loading}
            >
              {summary}
            </span>
            <IconChevronDown
              aria-hidden="true"
              className={`h-3.5 w-3.5 shrink-0 transition-transform ${open ? "rotate-180" : ""}`}
            />
          </Button>
        </CollapsibleTrigger>
        <CollapsibleContent className="flex flex-col gap-1 pt-1">
          <CIAutomationHeader
            pr={pr}
            queueState={queueState}
            disabled={!options}
            onEditPrompt={props.onEditPrompt}
          />
          <CIAutomationPolicyRow policy={forkCIPolicy} />
          <CIAutomationOptionRows
            pr={pr}
            prOptions={prOptions}
            autoFixMaxRounds={options?.auto_fix_max_rounds}
            disabled={disabled}
            patchOption={props.onPatchOption}
            automationState={automationState}
          />
          <PRCIAutomationErrors
            storedError={automationState?.last_error}
            storedErrorKind={automationState?.last_error_kind}
            loadError={loadError}
            loading={loading}
            saving={saving}
            retryLabel={t("github:retry")}
            refreshLabel={t("github:refresh")}
            onRetryMerge={props.onRetryMerge}
            onRefresh={props.onRefresh}
          />
        </CollapsibleContent>
      </Collapsible>
      <CIAutomationPromptDialog
        open={props.promptOpen}
        prompt={props.promptDraft}
        saving={saving}
        onPromptChange={props.onPromptChange}
        onClose={props.onPromptClose}
        onSave={props.onPromptSave}
        onReset={props.onPromptReset}
      />
    </div>
  );
}

function countEnabledAutomation(options: TaskPRAutomationOptions, forkCIEnabled: boolean): number {
  return (
    [
      options.auto_fix_enabled,
      options.auto_merge_enabled,
      options.prompt_on_review_requested,
      options.prompt_on_merged,
      options.prompt_on_closed,
    ].filter(Boolean).length + (forkCIEnabled ? 1 : 0)
  );
}

function automationSummary(
  t: (key: string, options?: Record<string, unknown>) => string,
  loading: boolean,
  hasError: boolean,
  enabledCount: number,
): string {
  if (hasError) return t("github:needsAttention");
  if (loading) return t("common:loading");
  if (enabledCount === 0) return t("github:automationNoneEnabled");
  return t("github:automationEnabled", { count: enabledCount });
}

function PRCIAutomationErrors({
  storedError,
  storedErrorKind,
  loadError,
  loading,
  saving,
  retryLabel,
  refreshLabel,
  onRetryMerge,
  onRefresh,
}: {
  storedError?: string | null;
  storedErrorKind?: string;
  loadError?: string | null;
  loading: boolean;
  saving: boolean;
  retryLabel: string;
  refreshLabel: string;
  onRetryMerge: () => void;
  onRefresh: () => void;
}) {
  const mergeError = storedErrorKind === "auto_merge";
  return (
    <>
      {storedError && (
        <CIAutomationErrorRow
          error={storedError}
          loading={loading || saving}
          actionLabel={mergeError ? retryLabel : refreshLabel}
          onAction={mergeError ? onRetryMerge : onRefresh}
        />
      )}
      {loadError && (
        <CIAutomationErrorRow
          error={loadError}
          loading={loading}
          actionLabel={refreshLabel}
          onAction={onRefresh}
        />
      )}
    </>
  );
}
