"use client";

import { useEffect, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import {
  IconAlertTriangle,
  IconCheck,
  IconLoader2,
  IconLock,
  IconRefresh,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { CodexLoginDialog } from "./codex-login-dialog";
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

function HostSetupButtons({
  agentName,
  available,
  checking,
  showSignIn,
  nativeLogin,
  signInButtonRef,
  checkButtonRef,
  onOpenSignIn,
  onCheckSignIn,
}: Pick<Props, "agentName" | "available" | "onCheckSignIn"> & {
  checking: boolean;
  showSignIn: boolean;
  nativeLogin: boolean;
  signInButtonRef: RefObject<HTMLButtonElement | null>;
  checkButtonRef: RefObject<HTMLButtonElement | null>;
  onOpenSignIn: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-1">
      {showSignIn && (
        <Button
          type="button"
          variant="outline"
          onClick={onOpenSignIn}
          ref={signInButtonRef}
          data-testid={`host-setup-sign-in-${agentName}`}
        >
          {nativeLogin ? t("agents:codexSignIn") : t("agents:signIn")}
        </Button>
      )}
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
  );
}

function restoreSetupFocus(
  event: Event,
  signInButtonRef: RefObject<HTMLButtonElement | null>,
  checkButtonRef: RefObject<HTMLButtonElement | null>,
  focusFallbackId?: string,
) {
  event.preventDefault();
  const target = signInButtonRef.current?.isConnected
    ? signInButtonRef.current
    : checkButtonRef.current;
  const fallback = focusFallbackId ? document.getElementById(focusFallbackId) : null;
  (target ?? fallback)?.focus({ preventScroll: true });
}

function setupActions({ agentName, check, hostSetup, available, loginCommand, canManage }: Props) {
  const setup = check?.status === "checked" && check.setup ? check.setup : hostSetup;
  const state = setup?.state ?? "unverified";
  const checking = check?.status === "checking";
  const revision =
    agentName === "codex-acp" || agentName === "codex-app-server"
      ? setup?.runtime_revision
      : undefined;
  const showSignIn =
    available && !checking && state === "sign_in_required" && Boolean(loginCommand) && canManage;

  return { setup, state, checking, revision, showSignIn };
}

type LoginTarget = "terminal" | { agentName: string; revision: string };
function useActiveRevision(
  agentName: string,
  login: LoginTarget | undefined,
  revision: string | undefined,
  canManage: boolean,
  setLogin: (value: LoginTarget | undefined) => void,
) {
  const target = login === "terminal" ? undefined : login;
  const invalid =
    target &&
    (!canManage || target.agentName !== agentName || (revision && revision !== target.revision));
  useEffect(() => {
    if (invalid) setLogin(undefined);
  }, [invalid, setLogin]);
  return invalid ? undefined : target?.revision;
}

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
  const [login, setLogin] = useState<LoginTarget>();
  const signInButtonRef = useRef<HTMLButtonElement>(null);
  const checkButtonRef = useRef<HTMLButtonElement>(null);

  const { setup, state, checking, revision, showSignIn } = setupActions(props);
  const activeRevision = useActiveRevision(agentName, login, revision, canManage, setLogin);
  if (!isHostSetupAgent(agentName)) return null;
  const restore = (event: Event) =>
    restoreSetupFocus(event, signInButtonRef, checkButtonRef, focusFallbackId);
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
        nativeLogin={Boolean(revision)}
        signInButtonRef={signInButtonRef}
        checkButtonRef={checkButtonRef}
        onOpenSignIn={() => setLogin(revision ? { agentName, revision } : "terminal")}
        onCheckSignIn={onCheckSignIn}
      />
      {activeRevision && (
        <CodexLoginDialog
          agent={agentName}
          revision={activeRevision}
          onClose={() => setLogin(undefined)}
          onTerminal={() => setLogin("terminal")}
          onSuccess={async () => {
            const result = (await onCheckSignIn()) as HostSetup | undefined;
            if (
              result?.state !== "ready" ||
              (result.runtime_revision && result.runtime_revision !== activeRevision)
            )
              throw new Error();
          }}
          onCloseAutoFocus={restore}
        />
      )}
      {loginCommand && canManage && (
        <AgentLoginDialog
          open={login === "terminal"}
          onOpenChange={(open) => setLogin(open ? "terminal" : undefined)}
          agentName={agentName}
          displayName={displayName}
          command={loginCommand.cmd}
          variants={loginCommand.variants}
          hostSetupFlow
          onLoginSuccess={async () => {
            await onCheckSignIn();
          }}
          onCloseAutoFocus={restore}
        />
      )}
    </div>
  );
}
