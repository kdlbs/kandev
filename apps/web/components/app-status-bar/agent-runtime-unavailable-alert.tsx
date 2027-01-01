"use client";

import type { ReactNode } from "react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { IconAlertCircle, IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import {
  useAgentRuntimeRecovery,
  type AgentRuntimeRecoveryError,
} from "@/hooks/domains/system/use-agent-runtime-recovery";
import { useKandevRestart } from "@/hooks/domains/system/use-kandev-restart";
import { useRestartCapability } from "@/hooks/domains/system/use-restart-capability";
import { RestartProgressDialog } from "@/components/settings/system/restart-progress-dialog";
import { AppNoticeBar } from "./app-notice-bar";

export function AgentRuntimeUnavailableAlert({ toggle }: { toggle?: ReactNode }) {
  const agentRuntime = useAppStore((state) => state.agentRuntime);
  if (!agentRuntime || agentRuntime.status === "available") return null;
  return <AgentRuntimeNotice recovering={agentRuntime.status === "recovering"} toggle={toggle} />;
}

function AgentRuntimeNotice({ recovering, toggle }: { recovering: boolean; toggle?: ReactNode }) {
  const { t } = useTranslation();
  const recovery = useAgentRuntimeRecovery();
  const restartCapability = useRestartCapability();
  const restart = useKandevRestart();
  const recoveryInProgress = recovering || recovery.isRecovering;
  const restartSupported =
    restartCapability.status === "resolved" && restartCapability.capability.supported;

  return (
    <>
      {recoveryInProgress ? (
        <AppNoticeBar
          tone="neutral"
          icon={IconLoader2}
          iconClassName="animate-spin motion-reduce:animate-none"
          title={t("system:agentRuntimeRecoveringTitle")}
          body={t("system:agentRuntimeWorkSaved")}
          testId="agent-runtime-alert"
        >
          {toggle}
        </AppNoticeBar>
      ) : (
        <AppNoticeBar
          tone="error"
          icon={IconAlertCircle}
          title={
            recovery.error === "failed"
              ? t("system:agentRuntimeRetryFailedTitle")
              : t("system:agentRuntimeUnavailableTitle")
          }
          body={stoppedGuidance(t, {
            isAdmin: recovery.isAdmin,
            error: recovery.error,
            restartSupported,
            capabilityLoading: restartCapability.status === "loading",
          })}
          testId="agent-runtime-alert"
        >
          {toggle}
          {recovery.isAdmin && restartSupported && (
            <Button
              type="button"
              variant={recovery.canRetry ? "outline" : "default"}
              disabled={restart.isRestarting}
              onClick={() => void restart.start()}
            >
              {t("system:agentRuntimeUnavailableRestart")}
            </Button>
          )}
          {recovery.canRetry && (
            <Button
              type="button"
              disabled={recovery.isRetrying}
              onClick={() => void recovery.retry()}
            >
              {t("system:agentRuntimeRetry")}
            </Button>
          )}
        </AppNoticeBar>
      )}
      <RestartProgressDialog
        phase={restart.phase}
        errorMessage={restart.errorMessage}
        onDismiss={restart.dismiss}
      />
    </>
  );
}

type StoppedState = {
  isAdmin: boolean;
  error: AgentRuntimeRecoveryError | null;
  restartSupported: boolean;
  capabilityLoading: boolean;
};

/** Names the next step for this user, and confirms saved work when there is room. */
function stoppedGuidance(t: TFunction, state: StoppedState): string {
  if (state.error === "failed") {
    return state.restartSupported
      ? t("system:agentRuntimeRetryFailed")
      : t("system:agentRuntimeRetryFailedManual");
  }
  const saved = t("system:agentRuntimeWorkSaved");
  const step = stoppedNextStep(t, state);
  return step ? `${step} ${saved}` : saved;
}

function stoppedNextStep(t: TFunction, state: StoppedState): string | null {
  if (state.error === "stale") return t("system:agentRuntimeRetryStale");
  if (!state.isAdmin) return t("system:agentRuntimeAdminRequired");
  if (state.restartSupported) return null;
  return state.capabilityLoading
    ? t("system:agentRuntimeCheckingRestart")
    : t("system:agentRuntimeUnavailableManual");
}
