"use client";

import { useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { IconDots, IconInfoCircle, IconRefresh, IconUserCheck } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { AgentRuntimeInfo } from "./agent-runtime-summary";
import { useMenuSurfaceAction } from "./use-menu-surface-action";
import type { AgentUpdateStatus } from "@/lib/api";
import type { AgentDiscovery, AntigravityRuntimeVariant, RuntimeUpdate } from "@/lib/types/http";

type AgentRowMenuProps = {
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
};

const menuItemClassName =
  "cursor-pointer max-md:min-h-[44px] [@media(pointer:coarse)]:min-h-[44px]";

type AgentRowMenuItemsProps = {
  name: string;
  displayName: string;
  canUpdate: boolean;
  triggerRef: RefObject<HTMLButtonElement | null>;
  schedule: (action: () => void) => void;
  onOpenDetails: () => void;
  onOpenRuntime?: (agentName: string, opener: HTMLElement) => void;
  onCheckSignIn?: () => Promise<unknown>;
};

function AgentRowMenuItems({
  name,
  displayName,
  canUpdate,
  triggerRef,
  schedule,
  onOpenDetails,
  onOpenRuntime,
  onCheckSignIn,
}: AgentRowMenuItemsProps) {
  const { t } = useTranslation();
  return (
    <>
      <DropdownMenuItem
        className={menuItemClassName}
        data-testid={`agent-runtime-info-${name}`}
        onSelect={() => schedule(onOpenDetails)}
      >
        <IconInfoCircle className="mr-2 h-4 w-4" aria-hidden="true" />
        {t("agents:runtimeDetailsLabel")}
      </DropdownMenuItem>
      {canUpdate && (
        <DropdownMenuItem
          className={menuItemClassName}
          data-testid={`agent-update-trigger-${name}`}
          onSelect={() =>
            schedule(() => {
              if (triggerRef.current) onOpenRuntime?.(name, triggerRef.current);
            })
          }
        >
          <IconRefresh className="mr-2 h-4 w-4" aria-hidden="true" />
          {t("agents:updateAgent", { name: displayName })}
        </DropdownMenuItem>
      )}
      {onCheckSignIn && (
        <DropdownMenuItem
          className={menuItemClassName}
          data-testid={`agent-check-sign-in-${name}`}
          onSelect={() => void onCheckSignIn()}
        >
          <IconUserCheck className="mr-2 h-4 w-4" aria-hidden="true" />
          {t("agents:checkSignIn")}
        </DropdownMenuItem>
      )}
    </>
  );
}

/** An agent row's secondary actions: runtime details, update and a sign-in check. */
export function AgentRowMenu({
  agent,
  displayName,
  canManage,
  runtimeUpdate,
  runtimeUpdateStatus,
  runtimeVariant,
  onOpenRuntime,
  onCheckSignIn,
}: AgentRowMenuProps) {
  const { t } = useTranslation();
  const [menuOpen, setMenuOpen] = useState(false);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const { schedule, onCloseAutoFocus } = useMenuSurfaceAction();
  const name = agent.name;
  const updateAvailable = runtimeUpdateStatus?.check_state === "update_available";
  const canUpdate = canManage && Boolean(runtimeUpdate?.supported && onOpenRuntime);
  const label = updateAvailable
    ? t("agents:agentActionsLabelWithUpdate", { name: displayName })
    : t("agents:agentActionsLabel", { name: displayName });
  const returnFocus = (event: Event) => {
    event.preventDefault();
    triggerRef.current?.focus();
  };
  return (
    <>
      <DropdownMenu open={menuOpen} onOpenChange={setMenuOpen}>
        <DropdownMenuTrigger asChild>
          <Button
            ref={triggerRef}
            type="button"
            variant="ghost"
            size="icon"
            className="relative cursor-pointer active:scale-95"
            aria-label={label}
            data-testid={`agent-menu-trigger-${name}`}
          >
            <IconDots className="size-4" aria-hidden="true" />
            {updateAvailable && (
              <span
                aria-hidden="true"
                className="pointer-events-none absolute right-1 top-1 size-2 rounded-full bg-sky-500 ring-2 ring-background"
                data-testid={`agent-update-available-dot-${name}`}
              />
            )}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="end"
          className="w-auto min-w-48"
          onCloseAutoFocus={onCloseAutoFocus}
        >
          <AgentRowMenuItems
            name={name}
            displayName={displayName}
            canUpdate={canUpdate}
            triggerRef={triggerRef}
            schedule={schedule}
            onOpenDetails={() => setDetailsOpen(true)}
            onOpenRuntime={onOpenRuntime}
            onCheckSignIn={onCheckSignIn}
          />
        </DropdownMenuContent>
      </DropdownMenu>
      <AgentRuntimeInfo
        agent={agent}
        displayName={displayName}
        runtime={runtimeUpdate}
        status={runtimeUpdateStatus}
        runtimeVariant={runtimeVariant}
        open={detailsOpen}
        onOpenChange={setDetailsOpen}
        anchorRef={triggerRef}
        onCloseAutoFocus={returnFocus}
      />
    </>
  );
}
