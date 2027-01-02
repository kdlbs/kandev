"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { settingsActionClassName } from "@/components/settings/settings-control";
import {
  PtyTerminalView,
  type PtySessionStatus,
  type PtyTerminalState,
  type StartPtySession,
} from "./pty-terminal-view";

export type { StartPtySession } from "./pty-terminal-view";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  testIdPrefix?: string;
  startSession: StartPtySession;
  onDone?: () => void | Promise<void>;
  onCloseAutoFocus?: (event: Event) => void;
  doneLabel?: string;
  initialInput?: string;
  command?: string[];
  presentation?: "standard" | "quick";
};

function SessionStatus({
  status,
  exitCode,
  error,
}: Pick<PtyTerminalState, "status" | "exitCode" | "error">) {
  const { t } = useTranslation();
  if (status === "connecting") {
    return <p className="text-xs text-muted-foreground">{t("agents:startingSession")}</p>;
  }
  if (status === "exited") {
    return (
      <p className="text-xs text-muted-foreground">
        {exitCode != null
          ? t("agents:sessionEndedWithCode", { code: exitCode })
          : t("agents:sessionEnded")}
      </p>
    );
  }
  if (status === "error" && error) {
    return <p className="text-xs text-destructive">{error}</p>;
  }
  return null;
}

export function PtyTerminalDialog({
  open,
  onOpenChange,
  title,
  description,
  testIdPrefix,
  startSession,
  onDone,
  doneLabel,
  initialInput,
  command,
}: Props) {
  const { t } = useTranslation();
  const [state, setState] = useState<PtyTerminalState>({
    status: "connecting" as PtySessionStatus,
    sessionId: null,
    exitCode: null,
    error: null,
  });
  const [pendingEpoch, setPendingEpoch] = useState<number | null>(null);
  const openEpochRef = useRef(0);
  useEffect(() => {
    openEpochRef.current += 1;
  }, [open]);
  const isDonePending = pendingEpoch === openEpochRef.current;
  const handleDone = async () => {
    if (isDonePending) return;
    const epoch = openEpochRef.current;
    setPendingEpoch(epoch);
    try {
      await onDone?.();
      if (openEpochRef.current === epoch) onOpenChange(false);
    } finally {
      setPendingEpoch((current) => (current === epoch ? null : current));
    }
  };
  const cmdLine = command && command.length > 0 ? command.join(" ") : null;
  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      description={description}
      size="wide"
      contentTestId={`${testIdPrefix ?? "pty"}-dialog`}
      footer={
        <>
          {isDonePending && (
            <span role="status" className="sr-only">
              {t("agents:hostSetupChecking")}
            </span>
          )}
          <Button
            type="button"
            onClick={() => void handleDone()}
            disabled={isDonePending}
            className={settingsActionClassName("cursor-pointer")}
            data-testid={`${testIdPrefix ?? "pty"}-done`}
          >
            {isDonePending && (
              <IconLoader2 aria-hidden="true" className="mr-2 h-4 w-4 animate-spin" />
            )}
            {doneLabel ?? t("agents:done")}
          </Button>
        </>
      }
    >
      <div className="space-y-3">
        {cmdLine && (
          <div
            data-testid={`${testIdPrefix ?? "pty"}-command`}
            className="flex min-w-0 items-center gap-1 rounded-md bg-muted px-2 py-1.5 font-mono text-xs"
          >
            <span className="text-muted-foreground">$</span>
            <code className="min-w-0 flex-1 truncate" title={cmdLine}>
              {cmdLine}
            </code>
          </div>
        )}
        {open && (
          <>
            <PtyTerminalView
              startSession={startSession}
              testIdPrefix={testIdPrefix}
              initialInput={initialInput}
              className="h-[420px] overflow-hidden rounded-md bg-[#0b0b0c] p-2"
              onStateChange={setState}
            />
            <SessionStatus {...state} />
          </>
        )}
      </div>
    </SettingsDialog>
  );
}
