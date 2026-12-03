"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconLoader2 } from "@tabler/icons-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { Button } from "@kandev/ui/button";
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

function PtySessionView({
  startSession,
  testIdPrefix,
  initialInput,
  onDone,
  doneLabel,
  presentation,
  isDonePending,
}: {
  startSession: StartPtySession;
  testIdPrefix?: string;
  initialInput?: string;
  onDone: () => void;
  doneLabel?: string;
  presentation: "standard" | "quick";
  isDonePending: boolean;
}) {
  const [state, setState] = useState<PtyTerminalState>({
    status: "connecting" as PtySessionStatus,
    sessionId: null,
    exitCode: null,
    error: null,
  });
  const { t } = useTranslation();
  return (
    <>
      <PtyTerminalView
        startSession={startSession}
        testIdPrefix={testIdPrefix}
        initialInput={initialInput}
        className={
          presentation === "quick"
            ? "min-h-0 flex-1 rounded-md bg-[#0b0b0c] p-2 overflow-hidden"
            : "h-[420px] rounded-md bg-[#0b0b0c] p-2 overflow-hidden"
        }
        onStateChange={setState}
      />
      <SessionStatus {...state} />
      <DialogFooter className={presentation === "quick" ? "shrink-0" : undefined}>
        {isDonePending && (
          <span role="status" className="sr-only">
            {t("agents:hostSetupChecking")}
          </span>
        )}
        <Button
          type="button"
          onClick={onDone}
          disabled={isDonePending}
          className="cursor-pointer [@media(pointer:coarse)]:min-h-12 [@media(max-width:767px)]:min-h-12"
          data-testid={`${testIdPrefix ?? "pty"}-done`}
        >
          {isDonePending && (
            <IconLoader2 aria-hidden="true" className="mr-2 h-4 w-4 animate-spin" />
          )}
          {doneLabel ?? t("agents:done")}
        </Button>
      </DialogFooter>
    </>
  );
}

/** Dialog wrapper used by agent-login and host-shell settings flows. */
export function PtyTerminalDialog({
  open,
  onOpenChange,
  title,
  description,
  testIdPrefix,
  startSession,
  onDone,
  onCloseAutoFocus,
  doneLabel,
  initialInput,
  command,
  presentation = "standard",
}: Props) {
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
  const dialogClassName =
    presentation === "quick"
      ? "!left-0 !top-0 !h-dvh !max-h-dvh !w-screen !max-w-none !translate-x-0 !translate-y-0 flex flex-col gap-3 overflow-hidden p-4 [padding-top:max(1rem,env(safe-area-inset-top))] [padding-bottom:max(1rem,env(safe-area-inset-bottom))] sm:!left-1/2 sm:!top-1/2 sm:!h-[85dvh] sm:!max-h-[85dvh] sm:!w-[min(1100px,calc(100vw-2rem))] sm:!max-w-none sm:!-translate-x-1/2 sm:!-translate-y-1/2"
      : "sm:max-w-[820px]";

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className={dialogClassName} onCloseAutoFocus={onCloseAutoFocus}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        {cmdLine && (
          <div
            data-testid={`${testIdPrefix ?? "pty"}-command`}
            className="flex min-w-0 items-center gap-1 rounded-md bg-muted px-2 py-1.5 font-mono text-xs"
          >
            <span className="text-muted-foreground">$</span>
            <code
              className={
                presentation === "quick"
                  ? "min-w-0 flex-1 whitespace-pre-wrap break-all"
                  : "min-w-0 flex-1 truncate"
              }
              title={cmdLine}
            >
              {cmdLine}
            </code>
          </div>
        )}
        {open && (
          <PtySessionView
            startSession={startSession}
            testIdPrefix={testIdPrefix}
            initialInput={initialInput}
            onDone={handleDone}
            doneLabel={doneLabel}
            presentation={presentation}
            isDonePending={isDonePending}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}
