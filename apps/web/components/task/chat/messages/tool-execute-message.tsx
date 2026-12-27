"use client";

import { payloadRetentionMarker } from "@/lib/utils/tool-payload-retention";
import { ToolPayloadRemovedNotice } from "./tool-payload-removed-message";
import { memo } from "react";
import { IconCheck, IconTerminal, IconX } from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import { transformPathsInText } from "@/lib/utils";
import type { Message } from "@/lib/types/http";
import { ShellOutputDisclosure } from "./shell-output-disclosure";
import { normalizeToolCallStatus, type NormalizedToolCallStatus } from "./tool-status";
import {
  hasProjectedShellOutput,
  type ShellExecOutputSummary,
  type ToolCallMetadata,
} from "../types";
import { useTranslation } from "react-i18next";

type ToolExecuteMessageProps = {
  comment: Message;
  worktreePath?: string;
  activityOutcomeStatus?: string;
  pairedExecutionMessage?: Message;
};

function ExecuteStatusIcon({
  status,
  exitCode,
}: {
  status: string | undefined;
  exitCode: number | undefined;
}) {
  const { t } = useTranslation();
  if (status === "complete" && exitCode === 0) {
    return (
      <span className="shrink-0" aria-label={t("task:commandSucceeded")}>
        <IconCheck aria-hidden className="h-3.5 w-3.5 text-green-500" />
      </span>
    );
  }
  if (
    status === "error" ||
    (status === "complete" && typeof exitCode === "number" && exitCode !== 0)
  ) {
    return (
      <span className="shrink-0" aria-label={t("task:commandFailed")}>
        <IconX aria-hidden className="h-3.5 w-3.5 text-red-500" />
      </span>
    );
  }
  if (status === "cancelled") {
    return (
      <span className="shrink-0" aria-label={t("task:statusCancelled")}>
        <IconX aria-hidden className="h-3.5 w-3.5 text-muted-foreground" />
      </span>
    );
  }
  if (status === "running") {
    return (
      <span className="shrink-0" aria-label={t("task:commandRunning")}>
        <GridSpinner className="text-muted-foreground" />
      </span>
    );
  }
  return null;
}

function parseExecuteMetadata(comment: Message) {
  const metadata = comment.metadata as ToolCallMetadata | undefined;
  const status = normalizeToolCallStatus(metadata?.status);
  const shellExec = metadata?.normalized?.shell_exec;
  return { status, shellExec };
}

function isFailedExecute(status: string | undefined, exitCode: number | undefined) {
  return (
    status === "error" || (status === "complete" && typeof exitCode === "number" && exitCode !== 0)
  );
}

function ExitCodeLabel({ failed, exitCode }: { failed: boolean; exitCode: number | undefined }) {
  const { t } = useTranslation();
  if (!failed || typeof exitCode !== "number") return null;
  const label = t("task:exitCodeShell", { exitCode });
  return (
    <span
      className="inline-flex text-xs text-red-600 dark:text-red-400"
      data-testid="tool-execute-exit-code"
      aria-label={label}
    >
      {label}
    </span>
  );
}

function shellOutputDetailsDiffer(
  first: ShellExecOutputSummary | undefined,
  second: ShellExecOutputSummary | undefined,
) {
  return (
    first?.exit_code !== second?.exit_code ||
    first?.has_output !== second?.has_output ||
    first?.stdout_bytes !== second?.stdout_bytes ||
    first?.stderr_bytes !== second?.stderr_bytes ||
    first?.truncated !== second?.truncated
  );
}

function pairedExecutionStatusKey(status: string | undefined) {
  if (status === "error") return "task:commandFailed";
  if (status === "cancelled") return "task:statusCancelled";
  if (status === "complete") return "task:commandSucceeded";
  if (status === "running") return "task:commandRunning";
  if (status === "pending") return "common:pending";
  return undefined;
}

function pairedExecutionStatusDetail(
  executionStatus: string | undefined,
  outputStatus: string | undefined,
) {
  return executionStatus && executionStatus !== outputStatus
    ? pairedExecutionStatusKey(executionStatus)
    : undefined;
}

type PairedExecutionDetailState = {
  statusKey?: string;
  result?: string;
  exitCode?: number;
  failed: boolean;
  output?: ShellExecOutputSummary;
  status?: string;
};

function pairedExecutionResult(
  executionMetadata: ToolCallMetadata | undefined,
  outputMetadata: ToolCallMetadata | undefined,
) {
  const result = executionMetadata?.result?.trim();
  return result && result !== outputMetadata?.result?.trim() ? result : undefined;
}

function pairedExecutionOutputDetails(
  execution: Message,
  outputOwner: Message,
  executionOutput: ShellExecOutputSummary | undefined,
  output: ShellExecOutputSummary | undefined,
) {
  const hasDetails = Boolean(
    executionOutput &&
    (hasProjectedShellOutput(executionOutput) ||
      typeof executionOutput.exit_code === "number" ||
      executionOutput.truncated),
  );
  const differs = hasDetails && shellOutputDetailsDiffer(executionOutput, output);
  const hasRetainedOutput = Boolean(
    executionOutput && (hasProjectedShellOutput(executionOutput) || executionOutput.truncated),
  );
  const hasDisplayableOutput = execution.id !== outputOwner.id && hasRetainedOutput;
  return {
    differs,
    output: hasDisplayableOutput ? executionOutput : undefined,
  };
}

function pairedExecutionExitCode(
  executionOutput: ShellExecOutputSummary | undefined,
  output: ShellExecOutputSummary | undefined,
  outputStatus: NormalizedToolCallStatus | undefined,
) {
  const executionExitCode = executionOutput?.exit_code;
  const outputExitCode = output?.exit_code;
  const outputShowsExitCode =
    typeof outputExitCode === "number" && isFailedExecute(outputStatus, outputExitCode);
  return typeof executionExitCode === "number" &&
    !(outputShowsExitCode && executionExitCode === outputExitCode)
    ? executionExitCode
    : undefined;
}

function pairedExecutionDetailState(
  execution: Message,
  outputOwner: Message,
): PairedExecutionDetailState | null {
  const executionMetadata = execution.metadata as ToolCallMetadata | undefined;
  const outputMetadata = outputOwner.metadata as ToolCallMetadata | undefined;
  const executionStatus = normalizeToolCallStatus(executionMetadata?.status);
  const outputStatus = normalizeToolCallStatus(outputMetadata?.status);
  const executionOutput = executionMetadata?.normalized?.shell_exec?.output;
  const output = outputMetadata?.normalized?.shell_exec?.output;
  const statusKey = pairedExecutionStatusDetail(executionStatus, outputStatus);
  const result = pairedExecutionResult(executionMetadata, outputMetadata);
  const failed = isFailedExecute(executionStatus, executionOutput?.exit_code);
  const outputDetails = pairedExecutionOutputDetails(
    execution,
    outputOwner,
    executionOutput,
    output,
  );
  const exitCode = pairedExecutionExitCode(executionOutput, output, outputStatus);

  if (
    !statusKey &&
    !result &&
    exitCode === undefined &&
    !outputDetails.differs &&
    !outputDetails.output
  ) {
    return null;
  }

  return {
    statusKey,
    result,
    exitCode,
    failed,
    output: outputDetails.output,
    status: executionStatus,
  };
}

function PairedExecutionDetails({
  execution,
  outputOwner,
  worktreePath,
}: {
  execution: Message;
  outputOwner: Message;
  worktreePath?: string;
}) {
  const { t } = useTranslation();
  const details = pairedExecutionDetailState(execution, outputOwner);
  if (!details) return null;
  const hasTechnicalDetails = Boolean(details.statusKey || details.result || details.output);

  return (
    <>
      {details.failed && typeof details.exitCode === "number" && (
        <ExitCodeLabel failed exitCode={details.exitCode} />
      )}
      {hasTechnicalDetails && (
        <details
          className="min-w-0 text-xs text-muted-foreground"
          data-testid="tool-execute-paired-details"
        >
          <summary className="cursor-pointer rounded text-xs">{t("task:technicalDetails")}</summary>
          <div className="mt-1 space-y-1.5 border-l-2 border-border/30 pl-3">
            {details.statusKey && <p>{t(details.statusKey)}</p>}
            {details.result && (
              <pre className="whitespace-pre-wrap break-words [overflow-wrap:anywhere]">
                {transformPathsInText(details.result, worktreePath)}
              </pre>
            )}
            {details.output && (
              <ShellOutputDisclosure
                sessionId={execution.session_id}
                messageId={execution.id}
                messageStatus={details.status}
                summary={details.output}
              />
            )}
          </div>
        </details>
      )}
    </>
  );
}

function WorkDirectory({
  workDir,
  worktreePath,
}: {
  workDir: string | undefined;
  worktreePath: string | undefined;
}) {
  const { t } = useTranslation();
  if (!workDir) return null;
  const displayWorkDir = transformPathsInText(workDir, worktreePath);
  return (
    <div className="min-w-0 whitespace-pre-wrap break-words [overflow-wrap:anywhere] text-xs text-muted-foreground">
      <span className="opacity-60">{t("task:cwd")}</span>{" "}
      <span className="font-mono" title={workDir}>
        {displayWorkDir}
      </span>
    </div>
  );
}

function ExecutePayload({
  comment,
  status,
  shellExec,
  visibleFailureExitCode,
}: {
  comment: Message;
  status: string | undefined;
  shellExec: NonNullable<ToolCallMetadata["normalized"]>["shell_exec"] | undefined;
  visibleFailureExitCode?: number;
}) {
  if (payloadRetentionMarker(comment.metadata)) {
    return <ToolPayloadRemovedNotice metadata={comment.metadata} />;
  }
  if (!hasProjectedShellOutput(shellExec?.output)) return null;
  return (
    <ShellOutputDisclosure
      sessionId={comment.session_id}
      messageId={comment.id}
      messageStatus={status}
      summary={shellExec?.output}
      visibleFailureExitCode={visibleFailureExitCode}
    />
  );
}

export const ToolExecuteMessage = memo(function ToolExecuteMessage({
  comment,
  worktreePath,
  activityOutcomeStatus,
  pairedExecutionMessage,
}: ToolExecuteMessageProps) {
  const { status: messageStatus, shellExec } = parseExecuteMetadata(comment);
  const status = activityOutcomeStatus ?? messageStatus;
  const command = shellExec?.command || comment.content;
  const displayCommand = transformPathsInText(command, worktreePath);
  const workDir = shellExec?.work_dir;
  const exitCode = shellExec?.output?.exit_code;
  const failed = isFailedExecute(messageStatus, exitCode);

  return (
    <div className="flex w-full min-w-0 items-start gap-3 px-2 py-1 -mx-2">
      <IconTerminal className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" aria-hidden />
      <div className="min-w-0 flex-1 space-y-1.5">
        <div className="flex min-w-0 items-start gap-2">
          <pre
            className="min-w-0 flex-1 whitespace-pre-wrap break-words [overflow-wrap:anywhere] text-left font-mono text-xs text-muted-foreground"
            data-testid="tool-execute-command"
          >
            {displayCommand}
          </pre>
          <ExecuteStatusIcon status={status} exitCode={shellExec?.output?.exit_code} />
        </div>
        <ExitCodeLabel failed={failed} exitCode={exitCode} />
        <WorkDirectory workDir={workDir} worktreePath={worktreePath} />
        <ExecutePayload
          comment={comment}
          status={messageStatus}
          shellExec={shellExec}
          visibleFailureExitCode={failed ? exitCode : undefined}
        />
        {pairedExecutionMessage && (
          <PairedExecutionDetails
            execution={pairedExecutionMessage}
            outputOwner={comment}
            worktreePath={worktreePath}
          />
        )}
      </div>
    </div>
  );
});
