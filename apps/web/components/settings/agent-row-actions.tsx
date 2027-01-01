"use client";

import { useRef, useState, type ReactNode, type Ref } from "react";
import { useTranslation } from "react-i18next";
import { IconInfoCircle, IconRefresh, IconUserCheck } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { AgentRuntimeInfo } from "./agent-runtime-summary";
import type { AgentUpdateStatus } from "@/lib/api";
import type { AgentDiscovery, AntigravityRuntimeVariant, RuntimeUpdate } from "@/lib/types/http";

type AgentRowActionsProps = {
  agent: AgentDiscovery;
  displayName: string;
  canManage: boolean;
  runtimeUpdate?: RuntimeUpdate;
  runtimeUpdateStatus?: AgentUpdateStatus;
  runtimeVariant?: AntigravityRuntimeVariant;
  /** Opens the page-owned runtime manager on this agent. */
  onOpenRuntime?: (agentName: string, opener: HTMLElement) => void;
  /** Present for host agents: re-checks the sign-in state. */
  onCheckSignIn?: () => Promise<unknown>;
  checkingSignIn?: boolean;
};

function RowActionButton({
  ref,
  label,
  tooltip,
  testId,
  disabled,
  onClick,
  children,
}: {
  ref?: Ref<HTMLButtonElement>;
  label: string;
  tooltip: string;
  testId: string;
  disabled?: boolean;
  onClick: (button: HTMLButtonElement) => void;
  children: ReactNode;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          ref={ref}
          type="button"
          variant="ghost"
          size="icon"
          className={settingsActionClassName("relative cursor-pointer")}
          aria-label={label}
          data-testid={testId}
          disabled={disabled}
          onClick={(event) => onClick(event.currentTarget)}
        >
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent side="top">{tooltip}</TooltipContent>
    </Tooltip>
  );
}

/** An agent row's inline actions: runtime details, update and, for host agents, a sign-in check. */
export function AgentRowActions({
  agent,
  displayName,
  canManage,
  runtimeUpdate,
  runtimeUpdateStatus,
  runtimeVariant,
  onOpenRuntime,
  onCheckSignIn,
  checkingSignIn,
}: AgentRowActionsProps) {
  const { t } = useTranslation();
  const [detailsOpen, setDetailsOpen] = useState(false);
  const detailsRef = useRef<HTMLButtonElement>(null);
  const name = agent.name;
  const updateAvailable = runtimeUpdateStatus?.check_state === "update_available";
  const canUpdate = canManage && Boolean(runtimeUpdate?.supported && onOpenRuntime);
  const updateLabel = updateAvailable
    ? t("agents:updateAgentAvailable", { name: displayName })
    : t("agents:updateAgent", { name: displayName });
  const returnFocus = (event: Event) => {
    event.preventDefault();
    detailsRef.current?.focus();
  };
  return (
    <>
      {onCheckSignIn && (
        <RowActionButton
          label={t("agents:checkAgainForAgent", { name: displayName })}
          tooltip={t("agents:checkSignIn")}
          testId={`agent-check-sign-in-${name}`}
          disabled={checkingSignIn}
          onClick={() => void onCheckSignIn()}
        >
          <IconUserCheck className="size-4" aria-hidden="true" />
        </RowActionButton>
      )}
      {canUpdate && (
        <RowActionButton
          label={updateLabel}
          tooltip={updateLabel}
          testId={`agent-update-trigger-${name}`}
          onClick={(button) => onOpenRuntime?.(name, button)}
        >
          <IconRefresh className="size-4" aria-hidden="true" />
          {updateAvailable && (
            <span
              aria-hidden="true"
              className="pointer-events-none absolute right-1 top-1 size-2 rounded-full bg-sky-500 ring-2 ring-background"
              data-testid={`agent-update-available-dot-${name}`}
            />
          )}
        </RowActionButton>
      )}
      <RowActionButton
        ref={detailsRef}
        label={t("agents:runtimeDetailsForAgent", { name: displayName })}
        tooltip={t("agents:runtimeDetailsLabel")}
        testId={`agent-runtime-info-${name}`}
        onClick={() => setDetailsOpen(true)}
      >
        <IconInfoCircle className="size-4" aria-hidden="true" />
      </RowActionButton>
      <AgentRuntimeInfo
        agent={agent}
        displayName={displayName}
        runtime={runtimeUpdate}
        status={runtimeUpdateStatus}
        runtimeVariant={runtimeVariant}
        open={detailsOpen}
        onOpenChange={setDetailsOpen}
        anchorRef={detailsRef}
        onCloseAutoFocus={returnFocus}
      />
    </>
  );
}
