"use client";

import { useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import {
  IconAlertTriangle,
  IconCheck,
  IconLoader2,
  IconLock,
  IconRefresh,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { AgentLoginDialog } from "@/components/settings/agent-login-dialog";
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
      icon: <IconAlertTriangle className="h-3.5 w-3.5" />,
      className: "text-amber-600 dark:text-amber-400",
    };
  }
  switch (state) {
    case "ready":
      return {
        label: t("agents:hostSetupReady"),
        icon: <IconCheck className="h-3.5 w-3.5" />,
        className: "text-green-600 dark:text-green-400",
      };
    case "sign_in_required":
      return {
        label: t("agents:hostSetupSignInRequired"),
        icon: <IconLock className="h-3.5 w-3.5" />,
        className: "text-amber-600 dark:text-amber-400",
      };
    default:
      return {
        label: t("agents:hostSetupUnverified"),
        icon: <IconAlertTriangle className="h-3.5 w-3.5" />,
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

function HostSetupButtons({
  agentName,
  available,
  checking,
  showSignIn,
  signInButtonRef,
  checkButtonRef,
  onOpenSignIn,
  onCheckSignIn,
}: Pick<Props, "agentName" | "available" | "onCheckSignIn"> & {
  checking: boolean;
  showSignIn: boolean;
  signInButtonRef: RefObject<HTMLButtonElement | null>;
  checkButtonRef: RefObject<HTMLButtonElement | null>;
  onOpenSignIn: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      {showSignIn && (
        <Button
          type="button"
          size="sm"
          onClick={onOpenSignIn}
          ref={signInButtonRef}
          className="cursor-pointer [@media(pointer:coarse)]:min-h-11 [@media(max-width:767px)]:min-h-11"
          data-testid={`host-setup-sign-in-${agentName}`}
        >
          {t("agents:signIn")}
        </Button>
      )}
      {available && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={() => void onCheckSignIn()}
          ref={checkButtonRef}
          disabled={checking}
          className="cursor-pointer [@media(pointer:coarse)]:min-h-11 [@media(max-width:767px)]:min-h-11"
          data-testid={`host-setup-check-${agentName}`}
        >
          <IconRefresh className={cn("mr-1 h-3.5 w-3.5", checking && "animate-spin")} />
          {t("agents:checkSignIn")}
        </Button>
      )}
    </>
  );
}

function restoreSetupFocus(
  event: Event,
  signInButtonRef: RefObject<HTMLButtonElement | null>,
  checkButtonRef: RefObject<HTMLButtonElement | null>,
) {
  event.preventDefault();
  const target = signInButtonRef.current?.isConnected
    ? signInButtonRef.current
    : checkButtonRef.current;
  target?.focus({ preventScroll: true });
}

export function AgentHostSetupActions({
  agentName,
  displayName,
  available,
  hostSetup,
  loginCommand,
  canManage,
  check,
  onCheckSignIn,
  className,
}: Props) {
  const [loginOpen, setLoginOpen] = useState(false);
  const signInButtonRef = useRef<HTMLButtonElement>(null);
  const checkButtonRef = useRef<HTMLButtonElement>(null);
  if (!isHostSetupAgent(agentName)) return null;

  const setup = check?.status === "checked" && check.setup ? check.setup : hostSetup;
  const state = setup?.state ?? "unverified";
  const checking = check?.status === "checking";
  const showSignIn =
    available && state === "sign_in_required" && Boolean(loginCommand) && canManage;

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
      <HostSetupButtons
        agentName={agentName}
        available={available}
        checking={checking}
        showSignIn={showSignIn}
        signInButtonRef={signInButtonRef}
        checkButtonRef={checkButtonRef}
        onOpenSignIn={() => setLoginOpen(true)}
        onCheckSignIn={onCheckSignIn}
      />
      {loginCommand && (
        <AgentLoginDialog
          open={loginOpen}
          onOpenChange={setLoginOpen}
          agentName={agentName}
          displayName={displayName}
          command={loginCommand.cmd}
          variants={loginCommand.variants}
          hostSetupFlow
          onLoginSuccess={async () => {
            await onCheckSignIn();
          }}
          onCloseAutoFocus={(event) => restoreSetupFocus(event, signInButtonRef, checkButtonRef)}
        />
      )}
    </div>
  );
}
