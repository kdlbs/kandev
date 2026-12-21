"use client";

import { payloadRetentionMarker } from "@/lib/utils/tool-payload-retention";
import { ToolPayloadRemovedNotice } from "./tool-payload-removed-message";
import { memo } from "react";
import { IconCheck, IconTerminal, IconX } from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import { transformPathsInText } from "@/lib/utils";
import type { Message } from "@/lib/types/http";
import { ShellOutputDisclosure } from "./shell-output-disclosure";
import { normalizeToolCallStatus } from "./tool-status";
import { hasProjectedShellOutput, type ToolCallMetadata } from "../types";
import { useTranslation } from "react-i18next";

type ToolExecuteMessageProps = {
  comment: Message;
  worktreePath?: string;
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
}: {
  comment: Message;
  status: string | undefined;
  shellExec: NonNullable<ToolCallMetadata["normalized"]>["shell_exec"] | undefined;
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
    />
  );
}

export const ToolExecuteMessage = memo(function ToolExecuteMessage({
  comment,
  worktreePath,
}: ToolExecuteMessageProps) {
  const { status, shellExec } = parseExecuteMetadata(comment);
  const command = shellExec?.command || comment.content;
  const displayCommand = transformPathsInText(command, worktreePath);
  const workDir = shellExec?.work_dir;
  const exitCode = shellExec?.output?.exit_code;
  const failed = isFailedExecute(status, exitCode);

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
        <ExecutePayload comment={comment} status={status} shellExec={shellExec} />
      </div>
    </div>
  );
});
