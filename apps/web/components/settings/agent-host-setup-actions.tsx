"use client";

import { useRef } from "react";
import { useTranslation } from "react-i18next";
import {
  IconAlertTriangle,
  IconCheck,
  IconLoader2,
  IconLock,
  IconRefresh,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { AgentSignInAction } from "@/components/settings/agent-sign-in-action";
import type { AgentSetupCheck } from "@/hooks/domains/settings/use-agent-setup";
import type { HostSetup, LoginCommand } from "@/lib/types/http";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import { cn } from "@/lib/utils";

type Props = {
  agentName: string;
  displayName: string;
  available: boolean;
  hostSetup?: HostSetup;
  loginCommand?: LoginCommand;
  canManage: boolean;
  check?: AgentSetupCheck;
  onCheckSignIn: () => Promise<unknown>;
  className?: string;
  focusFallbackId?: string;
};

function statusPresentation(
  state: HostSetup["state"],
  check: AgentSetupCheck | undefined,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (check?.status === "checking") {
    return {
      label: t("agents:hostSetupChecking"),
      icon: <IconLoader2 className="h-3.5 w-3.5 animate-spin" />,
      className: "text-muted-foreground",
    };
  }
  if (check?.status === "failed") {
    return {
      label: t("agents:hostSetupCheckFailed"),
      icon: <IconAlertTriangle className="size-3.5 shrink-0" />,
      className: "text-amber-600 dark:text-amber-400",
    };
  }
  switch (state) {
    case "ready":
      return {
        label: t("agents:hostSetupReady"),
        icon: <IconCheck className="size-3.5 shrink-0" />,
        className: "text-muted-foreground",
      };
    case "sign_in_required":
      return {
        label: t("agents:hostSetupSignInRequired"),
        icon: <IconLock className="size-3.5 shrink-0" />,
        className: "text-amber-600 dark:text-amber-400",
      };
    default:
      return {
        label: t("agents:hostSetupUnverified"),
        icon: <IconAlertTriangle className="size-3.5 shrink-0" />,
        className: "text-muted-foreground",
      };
  }
}

function HostSetupStatus({
  agentName,
  available,
  canManage,
  state,
  check,
  reasonCode,
}: Pick<Props, "agentName" | "available" | "canManage" | "check"> & {
  state: HostSetup["state"];
  reasonCode?: string;
}) {
  const { t } = useTranslation();
  const presentation = statusPresentation(state, check, t);
  const showAdminHint = available && state === "sign_in_required" && !canManage;
  const showUnsupportedHint =
    available &&
    state === "unverified" &&
    check?.status !== "failed" &&
    reasonCode === "unsupported_context";

  return (
    <>
      <span
        role="status"
        data-testid={`host-setup-status-${agentName}`}
        className={cn("inline-flex min-w-0 items-center gap-1 text-xs", presentation.className)}
      >
        {presentation.icon}
        <span>{presentation.label}</span>
      </span>
      {showAdminHint && (
        <span className="text-xs text-muted-foreground">{t("agents:hostSetupAdminRequired")}</span>
      )}
      {showUnsupportedHint && (
        <span className="text-xs text-muted-foreground">
          {t("agents:hostSetupUnsupportedContext")}
        </span>
      )}
    </>
  );
}

function setupActions({ agentName, check, hostSetup, available }: Props) {
  const setup = check?.status === "checked" && check.setup ? check.setup : hostSetup;
  const state = setup?.state ?? "unverified";
  const checking = check?.status === "checking";
  const revision =
    agentName === "codex-acp" || agentName === "codex-app-server"
      ? setup?.runtime_revision
      : undefined;
  const showSignIn = available && !checking && state === "sign_in_required";

  return { setup, state, checking, revision, showSignIn };
}

/**
 * Host setup status for the install catalog, the onboarding step and the Start
 * Task dialog. The sign-in control and its dialogs come from AgentSignInAction.
 */
export function AgentHostSetupActions(props: Props) {
  const {
    agentName,
    displayName,
    available,
    loginCommand,
    canManage,
    check,
    onCheckSignIn,
    className,
    focusFallbackId,
  } = props;
  const { t } = useTranslation();
  const checkButtonRef = useRef<HTMLButtonElement>(null);
  const { setup, state, checking, revision, showSignIn } = setupActions(props);
  if (!isHostSetupAgent(agentName)) return null;
  return (
    <div className={cn("flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1", className)}>
      <HostSetupStatus
        agentName={agentName}
        available={available}
        canManage={canManage}
        state={state}
        check={check}
        reasonCode={setup?.reason_code}
      />
      <div className="flex items-center gap-1">
        <AgentSignInAction
          agentName={agentName}
          displayName={displayName}
          canManage={canManage}
          showSignIn={showSignIn}
          checking={false}
          checkFailed={false}
          revision={revision}
          loginCommand={loginCommand}
          onCheckSignIn={onCheckSignIn}
          onSignedIn={onCheckSignIn}
          getFallbackFocus={() =>
            checkButtonRef.current ??
            (focusFallbackId ? document.getElementById(focusFallbackId) : null)
          }
        />
        {available && (
          <Button
            type="button"
            size="icon"
            variant="ghost"
            aria-label={t("agents:checkSignIn")}
            title={t("agents:checkSignIn")}
            onClick={() => void onCheckSignIn()}
            ref={checkButtonRef}
            disabled={checking}
            className="text-muted-foreground"
            data-testid={`host-setup-check-${agentName}`}
          >
            <IconRefresh aria-hidden="true" className="size-3.5" />
          </Button>
        )}
      </div>
    </div>
  );
}
