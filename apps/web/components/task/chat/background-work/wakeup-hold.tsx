"use client";

import { useLayoutEffect, useRef, useState } from "react";
import { IconAlertTriangle, IconPlayerPause } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { useTranslation } from "react-i18next";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useWakeupHoldAction } from "@/hooks/domains/session/use-wakeup-hold-action";
import { readWakeupHold } from "@/lib/background-work/wakeup-hold";
import { cn } from "@/lib/utils";
import { COMPOSER_STATUS_ACTION_CLASS } from "../composer-status-item";

type WakeupHoldControlProps = {
  sessionId: string;
  hasRunningJobs: boolean;
  onRequestComposerFocus?: () => void;
};

export function WakeupHoldControl(props: WakeupHoldControlProps) {
  const { sessionId } = props;
  const rawHold = useAppStore(
    (state) => state.taskSessions.items[sessionId]?.metadata?.wakeup_hold,
  );
  const hold = readWakeupHold(rawHold);
  if (!hold || hold.state === "arming") return null;
  return <WakeupHoldContent key={`${sessionId}:${hold.revision}`} {...props} hold={hold} />;
}

function WakeupHoldContent({
  sessionId,
  hasRunningJobs,
  hold,
  onRequestComposerFocus,
}: WakeupHoldControlProps & {
  hold: NonNullable<ReturnType<typeof readWakeupHold>>;
}) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touch = isMobile || !isFinePointer;
  const ownsFocus = useRef(false);
  useLayoutEffect(() => {
    if (hasRunningJobs || hold.state !== "held") return;
    if (ownsFocus.current && !touch && document.activeElement === document.body) {
      onRequestComposerFocus?.();
    }
    ownsFocus.current = false;
  }, [hasRunningJobs, hold.state, touch, onRequestComposerFocus]);

  if (hold.state === "held" && !hasRunningJobs) return null;
  return hold.state === "held" ? (
    <HeldWakeupChip
      ownsFocus={ownsFocus}
      sessionId={sessionId}
      touch={touch}
      hold={hold}
      onRequestComposerFocus={onRequestComposerFocus}
    />
  ) : (
    <BlockedWakeupNotice hold={hold} touch={touch} sessionId={sessionId} />
  );
}

type HeldWakeupActionProps = {
  touch: boolean;
  pending: boolean;
  failure: "failed" | "uncertain" | null;
  onAllow: () => void;
};

type WakeupActionProps = {
  sessionId: string;
  hold: NonNullable<ReturnType<typeof readWakeupHold>>;
  touch: boolean;
};

function HeldWakeupChip({
  sessionId,
  onRequestComposerFocus,
  ownsFocus,
  hold,
  touch,
}: WakeupActionProps & {
  onRequestComposerFocus?: () => void;
  ownsFocus: React.RefObject<boolean>;
}) {
  const { pending, failure, apply } = useWakeupHoldAction(sessionId, hold);
  const action = { touch, pending, failure, onAllow: () => void apply("allow") };
  const focusHandlers = {
    onFocus: () => {
      ownsFocus.current = true;
    },
    onBlur: () => {
      ownsFocus.current = false;
    },
  };
  const store = useAppStoreApi();
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  // The trigger disappears with the hold, so an open popover hands focus to the composer.
  // Touch is excluded because focusing the composer opens the on-screen keyboard.
  const handOffFocus = useRef<(() => void) | undefined>(undefined);
  useLayoutEffect(() => {
    handOffFocus.current = open && !touch ? onRequestComposerFocus : undefined;
  }, [open, touch, onRequestComposerFocus]);
  useLayoutEffect(
    () => () => {
      // A session switch or a hidden panel unmounts the chip without ending the hold.
      const raw = store.getState().taskSessions.items[sessionId]?.metadata?.wakeup_hold;
      if (readWakeupHold(raw)?.state !== "held") handOffFocus.current?.();
    },
    [store, sessionId],
  );

  const trigger = (
    <button
      type="button"
      {...focusHandlers}
      data-testid="wakeup-hold-held"
      className={cn(
        COMPOSER_STATUS_ACTION_CLASS,
        "text-amber-800 hover:text-amber-800 dark:text-amber-300 dark:hover:text-amber-300",
        open && "bg-muted",
      )}
    >
      <IconPlayerPause aria-hidden="true" />
      <span>{t("task:wakeupHoldPaused")}</span>
    </button>
  );
  const title = t("task:wakeupHoldPaused");
  const help = t("task:wakeupHoldPausedHelp");

  if (touch) {
    return (
      <Drawer autoFocus open={open} onOpenChange={setOpen}>
        <DrawerTrigger asChild>{trigger}</DrawerTrigger>
        <DrawerContent data-testid="wakeup-hold-drawer">
          <div className="space-y-3 p-4 pb-[max(1rem,env(safe-area-inset-bottom))]">
            <div className="space-y-1">
              <DrawerTitle>{title}</DrawerTitle>
              <DrawerDescription>{help}</DrawerDescription>
            </div>
            <HeldWakeupAction {...action} />
          </div>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent
        side="top"
        align="start"
        sideOffset={6}
        collisionPadding={8}
        aria-label={title}
        {...focusHandlers}
        data-testid="wakeup-hold-popover"
        className="max-w-[calc(100vw-1rem)] gap-2.5 p-3"
      >
        <div className="space-y-1">
          <p className="font-medium">{title}</p>
          <p className="text-muted-foreground">{help}</p>
        </div>
        <HeldWakeupAction {...action} />
      </PopoverContent>
    </Popover>
  );
}

function HeldWakeupAction({ touch, pending, failure, onAllow }: HeldWakeupActionProps) {
  const { t } = useTranslation();
  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className={cn("cursor-pointer", touch ? "min-h-11 w-full text-sm" : "self-start")}
        aria-busy={pending}
        disabled={pending}
        data-testid="allow-wakeups-button"
        onClick={onAllow}
      >
        {t("task:allowWakeups")}
      </Button>
      {failure && <WakeupActionFailure failure={failure} />}
    </>
  );
}

function BlockedWakeupNotice({ sessionId, hold, touch }: WakeupActionProps) {
  const { pending, failure, apply } = useWakeupHoldAction(sessionId, hold);
  const { t } = useTranslation();
  return (
    <section
      data-testid="wakeup-hold-blocked"
      role="alert"
      aria-live="assertive"
      className={cn(
        "flex min-w-0 max-w-full flex-wrap items-start gap-2 rounded-md border border-destructive/30 bg-destructive/5 p-2",
        !touch && "items-center",
      )}
    >
      <IconAlertTriangle aria-hidden className="mt-0.5 size-4 shrink-0 text-destructive" />
      <div className="min-w-0 flex-1 space-y-1 text-[11px]">
        <p className="font-medium text-foreground">{t("task:wakeupHoldBlockedTitle")}</p>
        <p className="text-muted-foreground">{t("task:wakeupHoldBlockedBody")}</p>
        <BlockedWakeupDetails blocked={hold.blocked} />
        {hold.resume_requested && (
          <p role="status" className="text-muted-foreground">
            {t("task:wakeupHoldResumeRequested")}
          </p>
        )}
        {failure && <WakeupActionFailure failure={failure} />}
      </div>
      <button
        type="button"
        className={cn(
          "inline-flex shrink-0 cursor-pointer items-center justify-center gap-1.5 rounded-md border border-primary/40 bg-primary/10 px-3 text-xs font-medium text-primary hover:bg-primary/15 focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-60",
          touch ? "min-h-11 min-w-11" : "h-7",
        )}
        aria-busy={pending}
        disabled={pending}
        data-testid="resume-agent-button"
        onClick={() => void apply("resume")}
      >
        {t(hold.resume_requested ? "task:wakeupHoldCheckResumeStatus" : "task:resumeAgent")}
      </button>
    </section>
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
  if (blocked?.cause === "scheduled_prompt") {
    return <p className="text-muted-foreground">{t("task:wakeupHoldScheduledPrompt")}</p>;
  }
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

function WakeupActionFailure({ failure }: { failure: "failed" | "uncertain" }) {
  const { t } = useTranslation();
  return (
    <p role={failure === "failed" ? "alert" : "status"} className="text-destructive">
      {t(failure === "uncertain" ? "task:wakeupActionUncertain" : "task:wakeupChangeFailed")}
    </p>
  );
}
