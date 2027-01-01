"use client";

import { useEffect, useState, memo, type ReactElement } from "react";
import {
  IconAlertTriangle,
  IconInfoCircle,
  IconHandStop,
  IconChevronDown,
  IconChevronRight,
} from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import type { Message, SessionNotice } from "@/lib/types/http";
import type { StatusMetadata } from "@/components/task/chat/types";
import { useAppStore } from "@/components/state-provider";
import { useTranslation } from "react-i18next";
import { t } from "@/lib/i18n";
import {
  MutedConfigurationStatus,
  PickerConfigurationStatus,
} from "./configuration-feedback-status";
import { CopilotInterruptionMessage } from "./copilot-interruption-message";
import { SessionNoticeMessage } from "./session-notice-message";
import { SimpleStatusMessage } from "./simple-status-message";
import { safeProviderLabel, safeProviderModelId } from "./safe-provider-label";
import { LaunchSettingsNotice } from "./launch-settings-notice";
import { SendNowFailedWarning } from "./send-now-failed-warning";

const UNKNOWN_TASK_KEY = "task:unknown";

interface ErrorMetadata extends StatusMetadata {
  session_notice?: SessionNotice;
  error?: string;
  text?: string;
  error_data?: Record<string, unknown>;
  stderr?: string[];
  provider?: string;
  provider_agent?: string;
  kind?: string;
  decision_id?: string;
  reason?: string;
  requested_model?: string;
  effective_model?: string;
  fallback_model?: string;
  agent_id?: string;
  executor_type?: string;
  executor_profile_id?: string;
  remediation?: string[];
  configuration_command_feedback?: boolean;
  configuration_picker_feedback?: boolean;
  feedback_status?: "applied" | "clamped" | "unconfirmed";
  dismissible?: boolean;
  original_branch?: string;
  new_branch?: string;
  base_branch?: string;
  options?: unknown;
}

function getStatusStyle(isError: boolean, isWarning: boolean) {
  if (isError) {
    return {
      Icon: IconAlertTriangle,
      iconClass: "text-red-500",
      textClass: "text-red-600 dark:text-red-400",
    };
  }
  if (isWarning) {
    return {
      Icon: IconAlertTriangle,
      iconClass: "text-amber-700 dark:text-amber-500",
      textClass: "text-amber-700 dark:text-amber-400",
    };
  }
  return {
    Icon: IconInfoCircle,
    iconClass: "text-muted-foreground",
    textClass: "text-muted-foreground",
  };
}

function formatErrorDetails(
  metadata: ErrorMetadata | undefined,
): { label: string; value: string }[] {
  const details: { label: string; value: string }[] = [];
  if (!metadata) return details;

  if (metadata.stderr && metadata.stderr.length > 0) {
    details.push({ label: t("task:agentOutput"), value: metadata.stderr.join("\n") });
  }
  if (metadata.error) {
    details.push({ label: t("task:error"), value: metadata.error });
  }
  if (metadata.text) {
    details.push({ label: t("task:details"), value: metadata.text });
  }
  if (metadata.error_data) {
    const filteredData = { ...metadata.error_data };
    delete filteredData.stderr;
    if (Object.keys(filteredData).length > 0) {
      details.push({ label: t("task:errorData"), value: JSON.stringify(filteredData, null, 2) });
    }
  }
  return details;
}

function StatusExpandIcon({
  hasExpandableContent,
  isExpanded,
  iconClass,
  Icon,
}: {
  hasExpandableContent: boolean;
  isExpanded: boolean;
  iconClass: string;
  Icon: React.ElementType;
}) {
  return (
    <div
      className={cn(
        "flex-shrink-0 mt-0.5 relative w-4 h-4",
        hasExpandableContent && "cursor-pointer",
      )}
    >
      <Icon
        className={cn(
          "h-4 w-4 absolute inset-0 transition-opacity",
          iconClass,
          hasExpandableContent && "group-hover:opacity-0",
        )}
      />
      {hasExpandableContent &&
        (isExpanded ? (
          <IconChevronDown className="h-4 w-4 text-muted-foreground absolute inset-0 opacity-0 group-hover:opacity-100 transition-opacity" />
        ) : (
          <IconChevronRight className="h-4 w-4 text-muted-foreground absolute inset-0 opacity-0 group-hover:opacity-100 transition-opacity" />
        ))}
    </div>
  );
}

function StatusProgressBar({
  progress,
  statusLine,
}: {
  progress: number;
  statusLine: string | undefined;
}) {
  const { t } = useTranslation();
  return (
    <div className="mt-2">
      <div className="flex items-center justify-between text-[10px] text-muted-foreground mb-1">
        <span>{statusLine ?? t("task:progress")}</span>
        <span>{Math.round(progress)}%</span>
      </div>
      <div className="h-1.5 rounded-full bg-muted/70">
        <div
          className="h-full rounded-full bg-primary/80 transition-[width]"
          style={{ width: `${progress}%` }}
        />
      </div>
    </div>
  );
}

function parseStatusMetadata(comment: Message) {
  const metadata = comment.metadata as ErrorMetadata | undefined;
  const progress =
    typeof metadata?.progress === "number" ? Math.min(Math.max(metadata.progress, 0), 100) : null;
  const statusLine = metadata?.stage || metadata?.status;
  return {
    metadata,
    progress,
    statusLine,
    message: getStatusMessage(comment, metadata, statusLine),
    isError: isErrorStatus(comment, metadata),
    isWarning: isWarningStatus(metadata),
  };
}

function detachedEpisodeNotice(kind: string | undefined): string | null {
  if (kind === "turn_ended_detached") return t("task:turnEndedDetached");
  if (kind === "paused_offline_budget") return t("task:pausedOfflineBudget");
  return null;
}

function isWorkflowReviewNoChangesNotice(metadata: ErrorMetadata | undefined): boolean {
  return metadata?.kind === "workflow_review_skipped" && metadata.reason === "review_no_changes";
}

function isWorkflowReplacementAttachFailedNotice(metadata: ErrorMetadata | undefined): boolean {
  return metadata?.kind === "workflow_replacement_attach_failed";
}

function workflowEndpointHoldNotice(reason: string | undefined): string {
  if (reason === "background_work") return t("task:workflowEndpointUnattachedBackgroundWork");
  if (reason === "unverified") return t("task:workflowEndpointUnattachedUnverified");
  return t("task:workflowEndpointUnattached");
}

function getStatusNoticeMessage(metadata: ErrorMetadata | undefined): string | null {
  if (metadata?.kind === "model_selection_warning") return t("task:modelSelectionWarning");
  if (metadata?.kind === "workflow_endpoint_unattached")
    return workflowEndpointHoldNotice(metadata.reason);
  return detachedEpisodeNotice(metadata?.kind);
}

function getStatusMessage(
  comment: Message,
  metadata: ErrorMetadata | undefined,
  statusLine: string | undefined,
): string {
  if (isWorkflowReviewNoChangesNotice(metadata)) {
    return t("review:noChangesToReviewYet");
  }
  if (isWorkflowReplacementAttachFailedNotice(metadata)) {
    return t("task:workflowReplacementAttachFailed");
  }
  if (metadata?.variant === "resume_settings_provider_restored") {
    const confirmedModelId =
      metadata.effective_model_known === true
        ? safeProviderModelId(metadata.effective_model_id)
        : "";
    const model = confirmedModelId
      ? safeProviderLabel(metadata.effective_model_name) || confirmedModelId
      : "";
    return model
      ? t("task:providerRestoredResumeSuccessWithModel", { model })
      : t("task:providerRestoredResumeSuccess");
  }
  const statusNotice = getStatusNoticeMessage(metadata);
  if (statusNotice) return statusNotice;
  return metadata?.message || comment.content || statusLine || t("task:statusUpdate");
}

function isErrorStatus(comment: Message, metadata: ErrorMetadata | undefined): boolean {
  return comment.type === "error" || metadata?.variant === "error";
}

function isWarningStatus(metadata: ErrorMetadata | undefined): boolean {
  return metadata?.variant === "warning" || metadata?.cancelled === true;
}

function modelSelectionReasonLabel(reason: string | undefined): string {
  const keyByReason: Record<string, string> = {
    requested_not_advertised: "task:modelSelectionReasonRequestedNotAdvertised",
    fallback_not_advertised: "task:modelSelectionReasonFallbackNotAdvertised",
    catalog_empty: "task:modelSelectionReasonCatalogEmpty",
    selection_unsupported: "task:modelSelectionReasonUnsupported",
    selection_failed_auto_fallback: "task:modelSelectionReasonAutoFallback",
  };
  // Old persisted rows can contain this retired reason. Rendering it is a
  // migration-only compatibility path; no active selection policy uses it.
  if (reason === "unique_variation_applied") {
    return t("task:modelSelectionReasonUniqueVariation");
  }
  return reason
    ? t(keyByReason[reason] ?? "task:modelSelectionReasonUnknown", { reason })
    : t(UNKNOWN_TASK_KEY);
}

function ModelSelectionWarningDetails({ metadata }: { metadata: ErrorMetadata }) {
  const unknown = t(UNKNOWN_TASK_KEY);
  const requested = metadata.requested_model || unknown;
  const effective = metadata.effective_model || t("task:modelSelectionProviderDefault");
  const remediation = Array.isArray(metadata.remediation) ? metadata.remediation : [];
  const remediationKey: Record<string, string> = {
    executor_credentials: "task:modelSelectionRemediationCredentials",
    copied_agent_configuration: "task:modelSelectionRemediationConfiguration",
    agent_version: "task:modelSelectionRemediationAgentVersion",
  };
  return (
    <div className="mt-2 space-y-2 text-[11px] text-muted-foreground">
      <div className="grid gap-1">
        <p>
          {t("task:modelSelectionRequested")}: <code>{requested}</code>
        </p>
        <p>
          {t("task:modelSelectionEffective")}: <code>{effective}</code>
        </p>
        {metadata.fallback_model && (
          <p>
            {t("task:modelSelectionFallback")}: <code>{metadata.fallback_model}</code>
          </p>
        )}
        {metadata.agent_id && (
          <p>
            {t("task:modelSelectionAgent")}: <code>{metadata.agent_id}</code>
          </p>
        )}
        {metadata.executor_type && (
          <p>
            {t("task:modelSelectionExecutor")}: <code>{metadata.executor_type}</code>
          </p>
        )}
        {metadata.executor_profile_id && (
          <p>
            {t("task:modelSelectionExecutorProfile")}: <code>{metadata.executor_profile_id}</code>
          </p>
        )}
        <p>
          {t("task:modelSelectionReason")}:{" "}
          <code>{modelSelectionReasonLabel(metadata.reason)}</code>
        </p>
      </div>
      {remediation.length > 0 && (
        <div>
          <p className="font-medium">{t("task:modelSelectionRemediationTitle")}</p>
          <ul className="list-disc space-y-0.5 pl-4">
            {remediation.map((item) => (
              <li key={item}>
                {t(remediationKey[item] ?? "task:modelSelectionRemediationUnknown")}
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

function BranchRecreatedWarning({ metadata }: { metadata: ErrorMetadata }) {
  const { t } = useTranslation();
  const unknown = t(UNKNOWN_TASK_KEY);
  const originalBranch = metadata.original_branch || unknown;
  const newBranch = metadata.new_branch || unknown;
  const baseBranch = metadata.base_branch || unknown;

  return (
    <div
      className="flex items-start gap-3 rounded border border-amber-500/30 bg-amber-500/5 px-3 py-2 text-xs"
      data-testid="branch-recreated-warning"
    >
      <IconAlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-amber-500" />
      <div className="min-w-0 space-y-2 text-muted-foreground">
        <p className="font-medium text-amber-600 dark:text-amber-400">
          {t("task:branchRecreatedWarning")}
        </p>
        <div className="grid gap-1">
          <p>
            {t("task:branchRecreatedOriginal")}: <code>{originalBranch}</code>
          </p>
          <p>
            {t("task:branchRecreatedNew")}: <code>{newBranch}</code>
          </p>
          <p>
            {t("task:branchRecreatedBase")}: <code>{baseBranch}</code>
          </p>
        </div>
        <p>{t("task:branchRecreatedConversation")}</p>
        <p>{t("task:branchRecreatedCodeNotRecovered")}</p>
      </div>
    </div>
  );
}

function computeExpandableContent(isError: boolean, metadata: ErrorMetadata | undefined) {
  if (!isError)
    return { hasExpandableContent: false, errorDetails: [] as { label: string; value: string }[] };
  const hasErrorDetails =
    metadata?.error_data || metadata?.error || metadata?.text || metadata?.stderr;
  if (!hasErrorDetails)
    return { hasExpandableContent: false, errorDetails: [] as { label: string; value: string }[] };
  const errorDetails = formatErrorDetails(metadata);
  return { hasExpandableContent: errorDetails.length > 0, errorDetails };
}

function ProviderRestoredResumeStatus({ message }: { message: string }) {
  const { t } = useTranslation();
  return (
    <div
      className="flex items-start gap-2 rounded border border-border/60 px-3 py-2"
      data-testid="provider-restored-resume-success"
    >
      <IconInfoCircle className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" />
      <div className="min-w-0 space-y-1">
        <p className="text-xs font-medium text-foreground">{message}</p>
        <p className="text-xs text-muted-foreground">
          {t("task:providerRestoredResumeSuccessDetails")}
        </p>
      </div>
    </div>
  );
}

function ConfigurationCommandStatus({
  comment,
  message,
  metadata,
}: {
  comment: Message;
  message: string;
  metadata: ErrorMetadata;
}) {
  const removeMessage = useAppStore((state) => state.removeMessage);
  const positive = metadata.feedback_status === "applied" || metadata.feedback_status === "clamped";
  const dismissible = metadata.dismissible === true;

  useEffect(() => {
    if (!positive || dismissible) return;

    let remaining = 5_000;
    let startedAt = 0;
    let timer: number | undefined;
    const pause = () => {
      if (timer === undefined) return;
      window.clearTimeout(timer);
      timer = undefined;
      remaining = Math.max(0, remaining - (Date.now() - startedAt));
    };
    const resume = () => {
      if (timer !== undefined || document.visibilityState !== "visible") return;
      if (remaining <= 0) {
        removeMessage(comment.session_id, comment.id);
        return;
      }
      startedAt = Date.now();
      timer = window.setTimeout(() => {
        timer = undefined;
        if (document.visibilityState === "visible") {
          removeMessage(comment.session_id, comment.id);
        }
      }, remaining);
    };
    const handleVisibilityChange = () => {
      if (document.visibilityState === "visible") resume();
      else pause();
    };

    resume();
    document.addEventListener("visibilitychange", handleVisibilityChange);
    return () => {
      pause();
      document.removeEventListener("visibilitychange", handleVisibilityChange);
    };
  }, [comment.id, comment.session_id, dismissible, positive, removeMessage]);

  return (
    <MutedConfigurationStatus
      message={message}
      testId="configuration-command-feedback"
      dismiss={dismissible ? () => removeMessage(comment.session_id, comment.id) : undefined}
    />
  );
}

function CancelledStatusMessage({ message }: { message: string }) {
  return (
    <div className="flex items-center gap-3 w-full py-2">
      <div className="flex-1 h-px bg-amber-500/30" />
      <div className="flex items-center gap-1.5 text-xs text-amber-600 dark:text-amber-400">
        <IconHandStop className="h-3 w-3" />
        <span>{message}</span>
      </div>
      <div className="flex-1 h-px bg-amber-500/30" />
    </div>
  );
}

type SpecialStatusArguments = {
  comment: Message;
  metadata: ErrorMetadata | undefined;
  progress: number | null;
  statusLine: string | undefined;
  message: string;
  isError: boolean;
  isWarning: boolean;
};

function renderKindStatusMessage(metadata: ErrorMetadata | undefined): ReactElement | null {
  if (metadata?.kind === "branch_recreated") return <BranchRecreatedWarning metadata={metadata} />;
  if (metadata?.kind === "send_now_failed") return <SendNowFailedWarning />;
  return null;
}

function renderSpecialStatusMessage(args: SpecialStatusArguments): ReactElement | null {
  if (args.metadata?.kind === "launch_settings_unavailable") {
    return <LaunchSettingsNotice options={args.metadata.options} />;
  }
  if (args.metadata?.kind === "session_notice" && args.metadata.session_notice) {
    return <SessionNoticeMessage {...args.metadata.session_notice} />;
  }
  if (args.metadata?.kind === "copilot_managed_plugins_warning") {
    return <SessionNoticeMessage condition="managed_plugins" severity="warning" />;
  }
  const kindStatus = renderKindStatusMessage(args.metadata);
  if (kindStatus) return kindStatus;
  return renderConfigurationCommandStatus(args) ?? renderBaseSpecialStatusMessage(args);
}

function renderConfigurationCommandStatus({
  comment,
  metadata,
  message,
}: SpecialStatusArguments): ReactElement | null {
  if (metadata?.configuration_picker_feedback) {
    return <PickerConfigurationStatus comment={comment} />;
  }
  if (metadata?.configuration_command_feedback && metadata.feedback_status) {
    return <ConfigurationCommandStatus comment={comment} message={message} metadata={metadata} />;
  }
  return null;
}

function renderBaseSpecialStatusMessage({
  comment,
  metadata,
  progress,
  statusLine,
  message,
  isError,
  isWarning,
}: SpecialStatusArguments): ReactElement | null {
  if (metadata?.copilot_interruption_notice) {
    return (
      <CopilotInterruptionMessage comment={comment} kind={metadata.copilot_interruption_notice} />
    );
  }
  if (metadata?.variant === "resume_settings_provider_restored") {
    return <ProviderRestoredResumeStatus message={message} />;
  }
  if (!isError && !isWarning && progress === null && !statusLine && !metadata?.message) {
    return <SimpleStatusMessage message={message} />;
  }
  if (metadata?.cancelled) return <CancelledStatusMessage message={message} />;
  return null;
}

function ExpandableErrorDetails({
  errorDetails,
}: {
  errorDetails: { label: string; value: string }[];
}) {
  return (
    <div className="mt-2 pl-4 border-l-2 border-border/30 space-y-2">
      {errorDetails.map((detail) => (
        <div key={detail.label}>
          <div className="text-[10px] uppercase tracking-wide text-muted-foreground/60 mb-0.5">
            {detail.label}
          </div>
          <pre className="text-xs bg-muted/30 rounded p-2 overflow-x-auto whitespace-pre-wrap break-all font-mono">
            {detail.value}
          </pre>
        </div>
      ))}
    </div>
  );
}

type StatusMessageBodyProps = {
  message: string;
  textClass: string;
  isExpanded: boolean;
  errorDetails: { label: string; value: string }[];
  hasExpandableContent: boolean;
  progress: number | null;
  statusLine: string | undefined;
  modelSelectionWarning?: ErrorMetadata;
};

function StatusMessageBody({
  message,
  textClass,
  isExpanded,
  errorDetails,
  hasExpandableContent,
  progress,
  statusLine,
  modelSelectionWarning,
}: StatusMessageBodyProps) {
  const { t } = useTranslation();
  return (
    <div className="flex-1 min-w-0 pt-0.5">
      <div
        className={cn("min-w-0 break-words text-xs font-mono [overflow-wrap:anywhere]", textClass)}
      >
        {message || t("task:anErrorOccurred")}
      </div>
      {isExpanded && hasExpandableContent && <ExpandableErrorDetails errorDetails={errorDetails} />}
      {modelSelectionWarning && <ModelSelectionWarningDetails metadata={modelSelectionWarning} />}
      {progress !== null && <StatusProgressBar progress={progress} statusLine={statusLine} />}
    </div>
  );
}

export const StatusMessage = memo(function StatusMessage({ comment }: { comment: Message }) {
  const [isExpanded, setIsExpanded] = useState(false);
  const { metadata, progress, statusLine, message, isError, isWarning } =
    parseStatusMetadata(comment);
  const specialStatus = renderSpecialStatusMessage({
    comment,
    metadata,
    progress,
    statusLine,
    message,
    isError,
    isWarning,
  });
  if (specialStatus) return specialStatus;
  const { hasExpandableContent, errorDetails } = computeExpandableContent(isError, metadata);

  const { Icon, iconClass, textClass } = getStatusStyle(isError, isWarning);

  return (
    <div className="w-full group">
      <div
        className={cn(
          "flex items-start gap-3 w-full rounded px-2 py-1 -mx-2 transition-colors",
          hasExpandableContent && "hover:bg-muted/50 cursor-pointer",
        )}
        onClick={hasExpandableContent ? () => setIsExpanded((prev) => !prev) : undefined}
      >
        <StatusExpandIcon
          hasExpandableContent={hasExpandableContent}
          isExpanded={isExpanded}
          iconClass={iconClass}
          Icon={Icon}
        />
        <StatusMessageBody
          message={message}
          textClass={textClass}
          isExpanded={isExpanded}
          errorDetails={errorDetails}
          hasExpandableContent={hasExpandableContent}
          progress={progress}
          statusLine={statusLine}
          modelSelectionWarning={
            metadata?.kind === "model_selection_warning" ? metadata : undefined
          }
        />
      </div>
    </div>
  );
});
