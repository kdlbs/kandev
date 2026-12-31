"use client";

import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { CodexLoginDialog } from "@/components/settings/codex-login-dialog";
import { AgentLoginDialog } from "@/components/settings/agent-login-dialog";
import { AntigravityLoginDialog } from "@/components/settings/antigravity-login-dialog";
import { HostShellDialog } from "@/components/settings/host-shell-dialog";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import type { AntigravityRuntimeVariant, HostSetup, LoginCommand } from "@/lib/types/http";

/** The sign-in surface an agent opens: native Codex, the standalone Antigravity server, a login command or a host shell. */
type SignInSurface = "codex" | "antigravity" | "login" | "shell";

export type AgentSignInActionProps = {
  agentName: string;
  displayName: string;
  canManage: boolean;
  /** Shows the Sign in button. The caller sets it only for the sign-in group, not while checking. */
  showSignIn: boolean;
  checking: boolean;
  checkFailed: boolean;
  /** Offers Check again for a host result that could not be verified, not only a failed check. */
  recheck?: boolean;
  /** Runtime revision of native Codex, which signs in through its own dialog. */
  revision?: string;
  /** Provider error detail shown as the Sign in button's tooltip and description. */
  description?: string;
  loginCommand?: LoginCommand;
  runtimeVariant?: AntigravityRuntimeVariant;
  /** Re-checks a host setup agent. Other agents omit it. */
  onCheckSignIn?: () => Promise<unknown>;
  /** Runs when a sign-in surface completes. Host setup agents re-check; others rescan. */
  onSignedIn: () => Promise<unknown> | void;
  /** Returns the element to focus when the opener is gone after a surface closes. */
  getFallbackFocus?: () => HTMLElement | null;
};

function surfaceFor(props: AgentSignInActionProps): SignInSurface {
  if (props.revision) return "codex";
  if (props.agentName === "antigravity-acp" && props.runtimeVariant === "standalone") {
    return "antigravity";
  }
  return props.loginCommand ? "login" : "shell";
}

function refreshModelsOnDone(agentName: string, runtimeVariant?: AntigravityRuntimeVariant) {
  return agentName === "minimax-acp" || agentName === "grok-acp" || runtimeVariant === "cli";
}

/** Native Codex completes only when the re-check reports ready for the same runtime. */
async function completeCodexSignIn(
  onSignedIn: () => Promise<unknown> | void,
  revision: string,
): Promise<void> {
  const result = (await onSignedIn()) as HostSetup | undefined;
  if (
    result?.state !== "ready" ||
    (result.runtime_revision && result.runtime_revision !== revision)
  ) {
    throw new Error();
  }
}

function useSignInSurface(props: AgentSignInActionProps) {
  const { revision, canManage } = props;
  const [surface, setSurface] = useState<SignInSurface | null>(null);
  const [openedRevision, setOpenedRevision] = useState<string>();
  // A Codex dialog belongs to the runtime it opened for. A newer runtime closes it.
  const stale = surface === "codex" && Boolean(revision) && revision !== openedRevision;
  const active = canManage && !stale ? surface : null;
  useEffect(() => {
    if (surface !== null && active === null) setSurface(null);
  }, [surface, active]);
  const open = () => {
    setOpenedRevision(revision);
    setSurface(surfaceFor(props));
  };
  return { active, open, setSurface, openedRevision };
}

function restoreFocus(
  event: Event,
  buttonRef: RefObject<HTMLButtonElement | null>,
  getFallbackFocus?: () => HTMLElement | null,
) {
  event.preventDefault();
  const target = buttonRef.current?.isConnected ? buttonRef.current : getFallbackFocus?.();
  target?.focus({ preventScroll: true });
}

function SignInDialogs({
  props,
  active,
  setSurface,
  openedRevision,
  onCloseAutoFocus,
}: {
  props: AgentSignInActionProps;
  active: SignInSurface | null;
  setSurface: (surface: SignInSurface | null) => void;
  openedRevision: string | undefined;
  onCloseAutoFocus: (event: Event) => void;
}) {
  const { agentName, displayName, loginCommand, runtimeVariant, onSignedIn } = props;
  const { t } = useTranslation();
  const onOpenChange = (open: boolean) => {
    if (!open) setSurface(null);
  };
  return (
    <>
      {active === "codex" && openedRevision && (
        <CodexLoginDialog
          agent={agentName}
          revision={openedRevision}
          onClose={() => setSurface(null)}
          onTerminal={() => setSurface(loginCommand ? "login" : "shell")}
          onSuccess={() => completeCodexSignIn(onSignedIn, openedRevision)}
          onCloseAutoFocus={onCloseAutoFocus}
        />
      )}
      {agentName === "antigravity-acp" && runtimeVariant === "standalone" && (
        <AntigravityLoginDialog
          open={active === "antigravity"}
          onOpenChange={onOpenChange}
          onComplete={() => void onSignedIn()}
          onCloseAutoFocus={onCloseAutoFocus}
        />
      )}
      {loginCommand && (
        <AgentLoginDialog
          open={active === "login"}
          onOpenChange={onOpenChange}
          agentName={agentName}
          displayName={displayName}
          description={loginCommand.description}
          command={loginCommand.cmd}
          variants={loginCommand.variants}
          runtimeVariant={runtimeVariant}
          hostSetupFlow={isHostSetupAgent(agentName)}
          onLoginSuccess={async () => {
            await onSignedIn();
          }}
          refreshModelsOnDone={refreshModelsOnDone(agentName, runtimeVariant)}
          onCloseAutoFocus={onCloseAutoFocus}
        />
      )}
      {!loginCommand && (
        <HostShellDialog
          open={active === "shell"}
          onOpenChange={onOpenChange}
          description={t("agents:hostShellSignInDescription")}
          onClose={() => void onSignedIn()}
          onCloseAutoFocus={onCloseAutoFocus}
        />
      )}
    </>
  );
}

function SignInControl({
  agentName,
  displayName,
  canManage,
  showSignIn,
  detail,
  descriptionId,
  buttonRef,
  onOpen,
}: {
  agentName: string;
  displayName: string;
  canManage: boolean;
  showSignIn: boolean;
  detail: string | undefined;
  descriptionId: string;
  buttonRef: RefObject<HTMLButtonElement | null>;
  onOpen: () => void;
}) {
  const { t } = useTranslation();
  if (!showSignIn) return null;
  if (!canManage) {
    return (
      <span className="text-xs text-muted-foreground">{t("agents:askAdministratorToSignIn")}</span>
    );
  }
  const button = (
    <Button
      type="button"
      variant="outline"
      onClick={onOpen}
      ref={buttonRef}
      aria-label={t("agents:signInToAgent", { name: displayName })}
      aria-describedby={detail ? descriptionId : undefined}
      data-testid={`host-setup-sign-in-${agentName}`}
    >
      {t("agents:signIn")}
    </Button>
  );
  if (!detail) return button;
  return (
    <>
      <Tooltip>
        <TooltipTrigger asChild>{button}</TooltipTrigger>
        <TooltipContent>{detail}</TooltipContent>
      </Tooltip>
      <span id={descriptionId} className="sr-only">
        {detail}
      </span>
    </>
  );
}

/**
 * The one sign-in control for an agent: a Sign in button, the administrator
 * hint, or Check again after a failed check. It owns the sign-in surface the
 * agent needs. Dialogs stay mounted while the row changes group, so an open
 * sign-in keeps its state.
 */
export function AgentSignInAction(props: AgentSignInActionProps) {
  const { t } = useTranslation();
  const { agentName, displayName, canManage, showSignIn, checking, checkFailed } = props;
  const buttonRef = useRef<HTMLButtonElement>(null);
  const descriptionId = useId();
  const detail = props.description?.trim();
  const { active, open, setSurface, openedRevision } = useSignInSurface(props);
  const onCloseAutoFocus = (event: Event) => restoreFocus(event, buttonRef, props.getFallbackFocus);
  return (
    <>
      <div className="flex max-w-full shrink-0 flex-wrap items-center gap-1 empty:hidden">
        {/* Persistent so a check result inserted later is announced. */}
        <span role="status" aria-live="polite" className="inline-flex items-center gap-1">
          {checking && (
            <span
              className="text-xs text-muted-foreground"
              data-testid={`host-setup-checking-${agentName}`}
            >
              {t("agents:hostSetupChecking")}
            </span>
          )}
          {checkFailed && (
            <span className="text-xs text-amber-600 dark:text-amber-400">
              {t("agents:hostSetupCheckFailed")}
            </span>
          )}
        </span>
        {(checkFailed || props.recheck) && props.onCheckSignIn && (
          <Button
            type="button"
            variant="outline"
            onClick={() => void props.onCheckSignIn?.()}
            disabled={checking}
            data-testid={`host-setup-check-${agentName}`}
            aria-label={t("agents:checkAgainForAgent", { name: displayName })}
          >
            {t("agents:checkAgain")}
          </Button>
        )}
        <SignInControl
          agentName={agentName}
          displayName={displayName}
          canManage={canManage}
          showSignIn={showSignIn}
          detail={detail}
          descriptionId={descriptionId}
          buttonRef={buttonRef}
          onOpen={open}
        />
      </div>
      <SignInDialogs
        props={props}
        active={active}
        setSurface={setSurface}
        openedRevision={openedRevision}
        onCloseAutoFocus={onCloseAutoFocus}
      />
    </>
  );
}
