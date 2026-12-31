"use client";

import { useEffect, useState } from "react";
import { IconAlertTriangle, IconClock, IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { useCanManageOrgConfig } from "@/hooks/domains/auth/use-org-config-manage";
import { t } from "@/lib/i18n";
import { formatDateTime } from "@/lib/i18n/formats";
import { readProviderWait, type ProviderWait, type ProviderWaitKind } from "@/lib/provider-wait";
import type { TaskSession } from "@/lib/types/http";
import { getWebSocketClient } from "@/lib/ws/connection";
import { isTerminalSessionState } from "@/lib/ws/handlers/session-selection";
import { useComposerActivity } from "./composer-disclosure";
import { useSessionComposerRecovery } from "./session-recovery-context";

// setTimeout overflows past this delay and would fire at once.
const MAX_TIMER_MS = 2_147_483_647;

const TITLE_KEYS: Record<ProviderWaitKind, string> = {
  quota: "task:providerWaitQuotaTitle",
  rate: "task:providerWaitRateTitle",
  unavailable: "task:providerWaitUnavailableTitle",
  hold: "task:providerWaitHoldTitle",
};

function useHasPassed(time: number | undefined): boolean {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (time === undefined) return;
    const delay = Math.min(Math.max(time - Date.now(), 0), MAX_TIMER_MS);
    const timer = setTimeout(() => setNow(Date.now()), delay);
    return () => clearTimeout(timer);
  }, [time]);
  return time !== undefined && time <= Math.max(now, Date.now());
}

function waitDetail(wait: ProviderWait, provider: string, resetPassed: boolean): string {
  if (!wait.resetAt) return t("task:providerWaitHoldBody");
  if (resetPassed) return t("task:providerWaitChecking", { provider });
  return t("task:providerWaitResetAt", { time: formatDateTime(wait.resetAt) });
}

/**
 * Permits one turn so the provider can be tested before the reset time. The
 * notice closes from the session event, not from the reply.
 */
function useManualAttempt(sessionId: string) {
  const [status, setStatus] = useState<"idle" | "pending" | "failed">("idle");
  const attempt = async () => {
    setStatus("pending");
    try {
      const client = getWebSocketClient();
      // A request queued while disconnected would run after the UI gave up on it.
      if (client?.getStatus() !== "connected") throw new Error("WebSocket is not connected");
      await client.request(
        "session.route_action",
        { session_id: sessionId, action: "retry", expected_generation: 0 },
        30000,
      );
      setStatus("idle");
    } catch {
      setStatus("failed");
    }
  };
  return { pending: status === "pending", failed: status === "failed", attempt };
}

function TimedWaitBody({ sessionId, children }: { sessionId: string; children: React.ReactNode }) {
  const { pending, failed, attempt } = useManualAttempt(sessionId);
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
      <div className="min-w-0">
        {children}
        {failed && (
          <p role="alert" className="text-destructive">
            {t("task:providerWaitRetryFailed")}
          </p>
        )}
      </div>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="h-7 w-full shrink-0 cursor-pointer gap-1.5 max-md:min-h-11 pointer-coarse:min-h-11 sm:w-auto"
        disabled={pending}
        aria-label={t("task:providerWaitTryNow")}
        onClick={() => void attempt()}
        data-testid="provider-wait-try-now"
      >
        {pending && <IconLoader2 aria-hidden="true" className="size-3.5 animate-spin" />}
        {t(pending ? "task:providerWaitTrying" : "task:providerWaitTryNow")}
      </Button>
    </div>
  );
}

/** The wait to show, or null while another surface owns the session. */
function useVisibleWait(session: TaskSession | null | undefined): ProviderWait | null {
  const wait = readProviderWait(session?.metadata);
  const recovery = useSessionComposerRecovery(session?.id);
  // An active recovery card is the one place to act.
  const cardActive = Boolean(recovery?.model || recovery?.bootstrapSetupError);
  const visible = wait !== null && !cardActive && !isTerminalSessionState(session?.state);
  useComposerActivity({ required: visible });
  return visible ? wait : null;
}

/** Explains why a session's messages wait for its provider. */
export function ProviderWaitNotice({ session }: { session: TaskSession | null | undefined }) {
  const wait = useVisibleWait(session);
  const resetPassed = useHasPassed(wait?.resetAt?.getTime());
  const canConfigureSettings = useCanManageOrgConfig();
  if (!wait) return null;

  const provider = wait.providerName ?? t("chat:providerQuotaProviderFallback");
  const Icon = wait.kind === "hold" ? IconAlertTriangle : IconClock;
  const text = (
    <>
      <p className="font-medium">{t(TITLE_KEYS[wait.kind], { provider })}</p>
      <p className="text-muted-foreground">{waitDetail(wait, provider, resetPassed)}</p>
    </>
  );
  return (
    <div
      role="status"
      data-testid="provider-wait-notice"
      data-kind={wait.kind}
      className="mx-1 mb-1 flex min-w-0 items-start gap-2 rounded-md border border-warning/40 bg-warning/9 px-3 py-2 text-xs leading-5"
    >
      <Icon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0" />
      <div className="flex min-w-0 flex-1 break-words [overflow-wrap:anywhere]">
        {wait.kind === "hold" ? (
          <div className="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
            <div className="min-w-0">
              {text}
              {!canConfigureSettings && (
                <p className="text-muted-foreground">{t("task:providerWaitHoldOtherViewer")}</p>
              )}
            </div>
            {canConfigureSettings && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                asChild
                className="h-7 w-full shrink-0 cursor-pointer max-md:min-h-11 pointer-coarse:min-h-11 sm:w-auto"
              >
                <Link href="/settings/agents" data-testid="provider-wait-view-held-profiles">
                  {t("task:providerWaitViewHeldProfiles")}
                </Link>
              </Button>
            )}
          </div>
        ) : (
          <TimedWaitBody key={session?.id} sessionId={session?.id ?? ""}>
            {text}
          </TimedWaitBody>
        )}
      </div>
    </div>
  );
}
