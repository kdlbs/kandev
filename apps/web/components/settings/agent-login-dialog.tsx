"use client";

import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { startAgentLogin } from "@/lib/api";
import { ApiError } from "@/lib/api/client";
import { t as translate } from "@/lib/i18n";
import { fetchDynamicModels } from "@/lib/api/domains/settings-api";
import type { AntigravityRuntimeVariant } from "@/lib/types/http";
import { PtyTerminalDialog, type StartPtySession } from "@/components/settings/pty-terminal-dialog";

import { MiniMaxLoginRegion } from "./minimax-login-region";

function loginStartError(error: unknown): never {
  if (error instanceof ApiError && error.errorCode === "login_command_conflict") {
    throw new Error(translate("agents:minimaxLoginConflict"));
  }
  if (error instanceof ApiError && error.errorCode === "login_runtime_changed") {
    throw new Error(translate("agents:antigravityLoginRuntimeChanged"));
  }
  throw error;
}

function completeAgentLogin(
  agentName: string,
  refreshModelsOnDone: boolean,
  onLoginSuccess?: () => void | Promise<void>,
) {
  if (!refreshModelsOnDone) return Promise.resolve(onLoginSuccess?.()).then(() => undefined);
  const finish = () => onLoginSuccess?.();
  return fetchDynamicModels(agentName, { refresh: true })
    .then(finish, finish)
    .then(() => undefined);
}

function defaultCommandVariant(
  agentName: string,
  runtimeVariant: AntigravityRuntimeVariant | undefined,
): string | undefined {
  if (agentName === "antigravity-acp" && runtimeVariant === "cli") return "antigravity-cli";
  return undefined;
}

function needsMiniMaxLoginRegion(
  agentName: string,
  variants: Props["variants"],
  selectedVariant: string | undefined,
) {
  return (
    agentName === "minimax-acp" && Boolean(variants?.cn && variants.global && !selectedVariant)
  );
}

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  agentName: string;
  displayName?: string;
  /** Optional human-readable description rendered above the terminal. */
  description?: string;
  /** Argv of the login command. Surfaced in the dialog so the user can see
   *  (and re-run) the actual command after Ctrl+C drops them into a shell. */
  command?: string[];
  variants?: Record<string, string[]>;
  runtimeVariant?: AntigravityRuntimeVariant;
  /** Called when the user clicks Done. Used to trigger a capability rescan. */
  onLoginSuccess?: () => void | Promise<void>;
  /** Refresh the catalog when the caller only rescans cached agent cards. */
  refreshModelsOnDone?: boolean;
  /** Use the focused install-to-sign-in flow and its explicit setup check. */
  hostSetupFlow?: boolean;
  /** Override focus return when the login action disappears after success. */
  onCloseAutoFocus?: (event: Event) => void;
};

/**
 * Opens a PTY-backed terminal running an agent's login command on the kandev
 * host. MiniMax refreshes the native catalog before settings reread cached
 * agent cards.
 */
export function AgentLoginDialog({
  open,
  onOpenChange,
  agentName,
  displayName,
  description,
  command,
  variants,
  runtimeVariant,
  onLoginSuccess,
  refreshModelsOnDone = false,
  hostSetupFlow = false,
  onCloseAutoFocus,
}: Props) {
  const { t } = useTranslation();
  const [selectedVariant, setSelectedVariant] = useState<string>();
  const initialVariant = defaultCommandVariant(agentName, runtimeVariant);
  const commandVariant = selectedVariant ?? initialVariant;
  useEffect(() => {
    setSelectedVariant(open ? initialVariant : undefined);
  }, [initialVariant, open]);
  const startSession: StartPtySession = useCallback(
    (size, options) =>
      startAgentLogin(agentName, size, { ...options, commandVariant }).catch(loginStartError),
    [agentName, selectedVariant],
  );
  const handleLoginSuccess = useCallback(() => {
    return completeAgentLogin(agentName, refreshModelsOnDone, onLoginSuccess);
  }, [agentName, onLoginSuccess, refreshModelsOnDone]);

  if (needsMiniMaxLoginRegion(agentName, variants, selectedVariant)) {
    return (
      <MiniMaxLoginRegion open={open} onOpenChange={onOpenChange} onSelect={setSelectedVariant} />
    );
  }
  return (
    <PtyTerminalDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("agents:signInToAgent", { name: displayName ?? agentName })}
      description={loginDescription(t, agentName, runtimeVariant, description)}
      command={commandVariant ? variants?.[commandVariant] : command}
      presentation={hostSetupFlow || agentName === "minimax-acp" ? "quick" : "standard"}
      doneLabel={hostSetupFlow ? t("agents:checkSignIn") : undefined}
      testIdPrefix="agent-login"
      startSession={startSession}
      onDone={handleLoginSuccess}
      onCloseAutoFocus={onCloseAutoFocus}
    />
  );
}

function loginDescription(
  t: TFunction,
  agentName: string,
  runtimeVariant: AntigravityRuntimeVariant | undefined,
  description: string | undefined,
): string | undefined {
  const base = loginBaseDescription(t, agentName, runtimeVariant, description);
  return [base, t("agents:signInServerLocation")].filter(Boolean).join(" ");
}

function loginBaseDescription(
  t: TFunction,
  agentName: string,
  runtimeVariant: AntigravityRuntimeVariant | undefined,
  description: string | undefined,
): string | undefined {
  if (agentName === "minimax-acp") {
    return t("agents:minimaxLoginDescription", { dataDir: "~/.minimax" });
  }
  if (agentName === "antigravity-acp" && runtimeVariant === "cli") {
    return t("agents:antigravityCLILoginDescription", { command: "agy acp --login" });
  }
  return description;
}
