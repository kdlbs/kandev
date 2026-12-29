"use client";

import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { IconPlayerPause, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { useAppStoreApi } from "@/components/state-provider";
import { useTranslation } from "react-i18next";
import { useWakeupHoldAction } from "@/hooks/domains/session/use-wakeup-hold-action";
import { readWakeupHold } from "@/lib/background-work/wakeup-hold";
import { getLocalStorage, setLocalStorage } from "@/lib/local-storage";
import type { WakeupActionProps } from "./wakeup-hold";

export function BlockedWakeupNotice({
  sessionId,
  hold,
  touch,
  onRequestComposerFocus,
}: WakeupActionProps) {
  const key = `kandev.wakeup-notice.dismissed.${sessionId}`;
  const [dismissed, setDismissed] = useState(() => getLocalStorage(key, "") === hold.revision);
  const [open, setOpen] = useState(false);
  const restoreFocus = useRef(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const action = useWakeupHoldAction(sessionId, hold);
  const store = useAppStoreApi();
  const resumeFromDetails = useRef(false);
  useLayoutEffect(() => {
    if (action.failure) resumeFromDetails.current = false;
  }, [action.failure]);
  useLayoutEffect(
    () => () => {
      const current = store.getState().taskSessions.items[sessionId]?.metadata?.wakeup_hold;
      if (resumeFromDetails.current && !readWakeupHold(current)) {
        onRequestComposerFocus?.();
      }
    },
    [store, sessionId, onRequestComposerFocus],
  );
  const { t } = useTranslation();
  useLayoutEffect(() => {
    if (dismissed && restoreFocus.current) {
      triggerRef.current?.focus({ preventScroll: true });
      restoreFocus.current = false;
    }
  }, [dismissed]);
  const resume = (
    <ResumeWakeupButton
      pending={action.pending}
      resumeRequested={!!hold.resume_requested}
      onResume={() => {
        resumeFromDetails.current = dismissed && open && !touch;
        void action.apply("resume");
      }}
    />
  );
  const recovery = (
    <>
      {hold.resume_requested && <p role="status">{t("task:wakeupHoldResumeRequested")}</p>}
      {action.failure && <WakeupActionFailure failure={action.failure} />}
    </>
  );
  const trigger = (
    <Button
      ref={triggerRef}
      variant="ghost"
      data-testid={dismissed ? "wakeup-hold-dismissed" : "wakeup-hold-details-trigger"}
    >
      {dismissed && <IconPlayerPause aria-hidden="true" />}
      {t(dismissed ? "task:wakeupHoldBlockedTitle" : "task:wakeupHoldDetails")}
    </Button>
  );
  const details = (
    <BlockedDetailsSurface
      touch={touch}
      open={open}
      onOpenChange={setOpen}
      trigger={trigger}
      scheduled={hold.blocked?.cause === "scheduled_prompt"}
    >
      <BlockedWakeupDetails blocked={hold.blocked} />
      {dismissed && !action.failure && (
        <>
          {recovery}
          {resume}
        </>
      )}
    </BlockedDetailsSurface>
  );
  if (dismissed)
    return (
      <DismissedWakeupControl
        details={details}
        recovery={recovery}
        resume={resume}
        showRetry={!!action.failure}
      />
    );
  return (
    <BlockedWakeupBanner
      resume={resume}
      details={details}
      recovery={recovery}
      dismissDisabled={action.pending || !!action.failure || !!hold.resume_requested}
      onDismiss={() => {
        restoreFocus.current = true;
        setLocalStorage(key, hold.revision);
        setDismissed(true);
      }}
    />
  );
}

function ResumeWakeupButton({
  pending,
  resumeRequested,
  onResume,
}: {
  pending: boolean;
  resumeRequested: boolean;
  onResume: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Button
      variant="outline"
      data-testid="resume-agent-button"
      disabled={pending}
      aria-busy={pending}
      className="text-primary"
      onClick={onResume}
    >
      {t(resumeRequested ? "task:wakeupHoldCheckResumeStatus" : "task:resumeAgent")}
    </Button>
  );
}

function DismissedWakeupControl({
  details,
  recovery,
  resume,
  showRetry,
}: {
  details: ReactNode;
  recovery: ReactNode;
  resume: ReactNode;
  showRetry: boolean;
}) {
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-2">
      {details}
      {showRetry && (
        <>
          {recovery}
          {resume}
        </>
      )}
    </div>
  );
}

function BlockedWakeupBanner({
  resume,
  details,
  recovery,
  dismissDisabled,
  onDismiss,
}: {
  resume: ReactNode;
  details: ReactNode;
  recovery: ReactNode;
  dismissDisabled: boolean;
  onDismiss: () => void;
}) {
  const { t } = useTranslation();
  return (
    <section
      data-testid="wakeup-hold-blocked"
      role="alert"
      className="grid w-full min-w-0 grid-cols-[1fr_auto] items-center gap-x-2 rounded-md border bg-muted/30 px-2 py-1 md:flex md:flex-wrap"
    >
      <div className="flex min-w-0 items-center gap-2 text-foreground">
        <IconPlayerPause aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
        <span className="font-medium">{t("task:wakeupHoldBlockedTitle")}</span>
      </div>
      <p className="col-span-2 min-w-0 flex-1 text-muted-foreground max-md:row-start-2">
        {t("task:wakeupHoldBlockedBody")}
      </p>
      <div className="col-span-2 flex items-center gap-1 max-md:row-start-3">
        {resume}
        {details}
      </div>
      <Button
        variant="ghost"
        size="icon"
        aria-label={t("task:wakeupHoldDismiss")}
        data-testid="wakeup-hold-dismiss"
        disabled={dismissDisabled}
        className="col-start-2 row-start-1"
        onClick={onDismiss}
      >
        <IconX aria-hidden="true" />
      </Button>
      <div className="col-span-2 w-full empty:hidden">{recovery}</div>
    </section>
  );
}

function BlockedDetailsSurface({
  touch,
  open,
  onOpenChange,
  trigger,
  children,
  scheduled,
}: {
  touch: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  trigger: ReactNode;
  children: ReactNode;
  scheduled: boolean;
}) {
  const { t } = useTranslation();
  const title = t("task:wakeupHoldBlockedTitle");
  const help = t(scheduled ? "task:wakeupHoldScheduledPrompt" : "task:wakeupHoldBlockedHelp");
  if (touch)
    return (
      <Drawer open={open} onOpenChange={onOpenChange}>
        <DrawerTrigger asChild>{trigger}</DrawerTrigger>
        <DrawerContent data-testid="blocked-wakeup-details">
          <div className="max-h-[70dvh] space-y-3 overflow-y-auto p-4 pb-[max(1rem,env(safe-area-inset-bottom))]">
            <DrawerTitle>{title}</DrawerTitle>
            <DrawerDescription>{help}</DrawerDescription>
            {children}
          </div>
        </DrawerContent>
      </Drawer>
    );
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent
        data-testid="blocked-wakeup-details"
        side="top"
        align="end"
        aria-label={title}
        className="max-h-[70dvh] max-w-[calc(100vw-1rem)] space-y-2 overflow-y-auto text-xs"
      >
        <p className="font-medium">{title}</p>
        <p>{help}</p>
        {children}
      </PopoverContent>
    </Popover>
  );
}

function BlockedWakeupDetails({
  blocked,
}: {
  blocked: NonNullable<ReturnType<typeof readWakeupHold>>["blocked"];
}) {
  const { t } = useTranslation();
  return (
    <>
      <BlockedWakeupJob blocked={blocked} />
      {blocked?.cause !== "scheduled_prompt" && blocked?.first_tool_title?.trim() && (
        <p className="min-w-0 break-words [overflow-wrap:anywhere] text-muted-foreground">
          <span>{t("task:wakeupHoldStartedBeforeStop")}</span>{" "}
          <span className="font-mono text-foreground">{blocked.first_tool_title}</span>
        </p>
      )}
      {blocked?.resumable === false && (
        <p className="text-muted-foreground">{t("task:wakeupHoldNewConversation")}</p>
      )}
    </>
  );
}

function BlockedWakeupJob({
  blocked,
}: {
  blocked: NonNullable<ReturnType<typeof readWakeupHold>>["blocked"];
}) {
  const { t } = useTranslation();
  if (blocked?.cause === "scheduled_prompt") return null;
  if (blocked?.title?.trim()) {
    return (
      <>
        <p className="min-w-0 break-words [overflow-wrap:anywhere] text-muted-foreground">
          <span>{t("task:wakeupHoldLatestJob")}</span>{" "}
          <span className="font-mono text-foreground">{blocked.title}</span>
          {blocked.exit_code !== undefined && blocked.exit_code !== null && (
            <> ({t("task:wakeupHoldExitCode", { code: blocked.exit_code })})</>
          )}
        </p>
      </>
    );
  }
  return <p className="text-muted-foreground">{t("task:wakeupHoldUnknownJob")}</p>;
}

export function WakeupActionFailure({ failure }: { failure: "failed" | "uncertain" }) {
  const { t } = useTranslation();
  return (
    <p role={failure === "failed" ? "alert" : "status"} className="text-destructive">
      {t(failure === "uncertain" ? "task:wakeupActionUncertain" : "task:wakeupChangeFailed")}
    </p>
  );
}
