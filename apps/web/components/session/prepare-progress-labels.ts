import type { TFunction } from "i18next";
import { isFallbackNoticeStep } from "@/lib/prepare/summarize";
import { isAgentMcpAuthWarning } from "@/lib/prepare/agent-mcp-warning";
import type {
  PrepareStepInfo,
  SessionPrepareState,
} from "@/lib/state/slices/session-runtime/types";

export type EffectiveStatus =
  | "preparing"
  | "failed"
  | "completed"
  | "completed_with_error"
  | "completed_with_warnings";

export function getHeaderLabel(
  t: TFunction,
  status: EffectiveStatus,
  prepareState: SessionPrepareState,
): string {
  const stage = prepareState.steps.findLast(
    (step) => step.status === "running" || step.status === "failed",
  );
  if (stage?.kind?.startsWith("repository_") && status === "failed") {
    if (stage.failureCode === "unsupported_filter") return t("task:repositoryOnDemandUnsupported");
    return stage.failureCode === "authentication"
      ? t("task:repositoryAuthFailed")
      : t("task:repositoryTransferFailed");
  }
  if (status === "preparing") {
    if (stage && isCheckoutStep(stage)) return remoteHelperDownloadStepLabel(t, stage);
    return t("task:preparingEnvironmentEllipsis");
  }
  if (status === "failed") return t("task:environmentSetupFailed");
  if (status === "completed_with_error") {
    return t("task:environmentSetupFinishedWithErrors");
  }
  if (status === "completed_with_warnings") {
    const warningSteps = prepareState.steps.filter(
      (step) => Boolean(step.warning) || isAgentMcpAuthWarning(step),
    );
    if (warningSteps.length === 1 && isFallbackNoticeStep(warningSteps[0])) {
      return t("task:environmentPreparedOnFreshSandbox");
    }
    return t("task:environmentPreparedWithWarnings");
  }
  return t("task:environmentPrepared");
}

export function hasStepDetails(step: PrepareStepInfo): boolean {
  return Boolean(step.command || step.output || step.error || step.warning || step.warningDetail);
}

export function isCheckoutStep(step: PrepareStepInfo): boolean {
  return (
    step.kind === "repository_clone" ||
    step.kind === "repository_fetch" ||
    step.kind === "worktree_create"
  );
}

export function isVisibleStep(step: PrepareStepInfo): boolean {
  if (step.status === "skipped" && !hasStepDetails(step)) return false;
  if (step.kind === "remote_helper_download" || isCheckoutStep(step)) return true;
  if (step.kind?.startsWith("agent_mcp_")) return true;
  return step.name.trim() !== "" || hasStepDetails(step);
}

export function remoteHelperDownloadStepLabel(t: TFunction, step: PrepareStepInfo): string {
  if (step.kind === "repository_clone") return t("task:repositoryCloneStage");
  if (step.kind === "repository_fetch") return t("task:repositoryFetchStage");
  if (step.kind === "worktree_create") return t("task:worktreeCreateStage");
  if (step.kind !== "remote_helper_download") return step.name;
  const options = { platform: step.remotePlatform ?? "" };
  if (step.status === "running") return t("task:remoteHelperDownloadRunning", options);
  if (step.status === "completed") return t("task:remoteHelperDownloadCompleted", options);
  if (step.status === "failed" && step.failureCode === "timeout") {
    return t("task:remoteHelperDownloadTimedOut", options);
  }
  if (step.status === "failed") return t("task:remoteHelperDownloadFailed", options);
  return t("task:preparingEllipsis");
}
