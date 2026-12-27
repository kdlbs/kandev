"use client";

import { IconAlertTriangle, IconPlayerPause } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useWakeupHoldAction } from "@/hooks/domains/session/use-wakeup-hold-action";
import { readWakeupHold } from "@/lib/background-work/wakeup-hold";
import { cn } from "@/lib/utils";

export function WakeupHoldControl({ sessionId }: { sessionId: string }) {
  const rawHold = useAppStore(
    (state) => state.taskSessions.items[sessionId]?.metadata?.wakeup_hold,
  );
  const hold = readWakeupHold(rawHold);
  if (!hold || hold.state === "arming") return null;
  return (
    <WakeupHoldContent key={`${sessionId}:${hold.revision}`} sessionId={sessionId} hold={hold} />
  );
}

function WakeupHoldContent({
  sessionId,
  hold,
}: {
  sessionId: string;
  hold: NonNullable<ReturnType<typeof readWakeupHold>>;
}) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touch = isMobile || !isFinePointer;
  const { pending, failure, apply } = useWakeupHoldAction(sessionId, hold);
  const runAction = () => void apply(hold.state === "held" ? "allow" : "resume");
  return hold.state === "held" ? (
    <HeldWakeupNotice touch={touch} pending={pending} failure={failure} onAllow={runAction} />
  ) : (
    <BlockedWakeupNotice
      hold={hold}
      touch={touch}
      pending={pending}
      failure={failure}
      onResume={runAction}
    />
  );
}

function wakeupButtonClassName(touch: boolean, held: boolean) {
  return cn(
    "inline-flex shrink-0 cursor-pointer items-center justify-center gap-1.5 rounded-md border px-3 text-xs font-medium focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-60",
    touch ? "min-h-11 min-w-11" : "h-7",
    held
      ? "border-amber-500/40 bg-amber-500/10 text-amber-800 hover:bg-amber-500/20 dark:text-amber-300"
      : "border-primary/40 bg-primary/10 text-primary hover:bg-primary/15",
  );
}

function HeldWakeupNotice({
  touch,
  pending,
  failure,
  onAllow,
}: {
  touch: boolean;
  pending: boolean;
  failure: "failed" | "uncertain" | null;
  onAllow: () => void;
}) {
  const { t } = useTranslation();
  return (
    <section
      data-wakeup-hold
      data-testid="wakeup-hold-held"
      className={cn(
        "flex min-w-0 max-w-full flex-wrap items-center gap-2",
        touch && "w-full rounded-md border border-amber-500/30 bg-amber-500/5 p-2",
      )}
    >
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1">
        <span className="inline-flex shrink-0 items-center gap-1 text-[11px] font-medium text-amber-800 dark:text-amber-300">
          <IconPlayerPause aria-hidden className="size-3" />
          {t("task:wakeupHoldPaused")}
        </span>
        <span className="min-w-0 text-[11px] text-muted-foreground">
          {t("task:wakeupHoldPausedHelp")}
        </span>
      </div>
      <button
        type="button"
        className={wakeupButtonClassName(touch, true)}
        aria-busy={pending}
        disabled={pending}
        data-testid="allow-wakeups-button"
        onClick={onAllow}
      >
        {t("task:allowWakeups")}
      </button>
      {failure && <WakeupActionFailure failure={failure} />}
    </section>
  );
}

function BlockedWakeupNotice({
  hold,
  touch,
  pending,
  failure,
  onResume,
}: {
  hold: NonNullable<ReturnType<typeof readWakeupHold>>;
  touch: boolean;
  pending: boolean;
  failure: "failed" | "uncertain" | null;
  onResume: () => void;
}) {
  const { t } = useTranslation();
  return (
    <section
      data-wakeup-hold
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
        className={wakeupButtonClassName(touch, false)}
        aria-busy={pending}
        disabled={pending}
        data-testid="resume-agent-button"
        onClick={onResume}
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
