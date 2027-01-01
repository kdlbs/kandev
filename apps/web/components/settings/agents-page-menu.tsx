"use client";

import { useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import {
  IconDots,
  IconLoader2,
  IconPlus,
  IconRefresh,
  IconAdjustments,
  IconTerminal2,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import type { AgentUpdateJob, AgentUpdateStatus, InstallJob } from "@/lib/api";
import {
  buildRuntimeUpdateManagerModel,
  runtimePolicyKey,
} from "@/lib/agents/runtime-update-manager";
import { useRuntimePolicyControllers } from "./agent-runtime-policies";
import { cn } from "@/lib/utils";
import { useMenuSurfaceAction } from "./use-menu-surface-action";

/**
 * The runtime-update count shown on the page menu. It comes from the same
 * model as the manager: unknown checks, external guidance, unavailable
 * runtimes and busy agents do not count.
 */
export function useRuntimeUpdateCount({
  statuses,
  installJobs,
  updateJobs,
  hasRuntimeControl,
}: {
  statuses: AgentUpdateStatus[];
  installJobs: Record<string, InstallJob>;
  updateJobs: Record<string, AgentUpdateJob>;
  hasRuntimeControl: (agentName: string) => boolean;
}): number {
  const controllers = useRuntimePolicyControllers();
  const dirtyPolicyKeys = new Set(
    controllers
      .filter((controller) => controller.isDirty)
      .map((controller) => runtimePolicyKey(controller.status)),
  );
  return buildRuntimeUpdateManagerModel(statuses, {
    hasRuntimeControl,
    installJobs,
    updateJobs,
    dirtyPolicyKeys,
  }).availableCount;
}

export type AgentsPageMenuProps = {
  canManage: boolean;
  rescanning: boolean;
  runtimeUpdateCount: number;
  triggerRef: RefObject<HTMLButtonElement | null>;
  onOpenRuntimeUpdates: (opener: HTMLElement) => void;
  onOpenOptions: () => void;
  onOpenShell: () => void;
  onRescan: () => void;
  onOpenCustomAgent: () => void;
};

const menuItemClassName =
  "cursor-pointer max-md:min-h-[44px] [@media(pointer:coarse)]:min-h-[44px]";

function UpdateCountBadge({ count }: { count: number }) {
  return (
    <span
      className="inline-flex min-w-5 items-center justify-center rounded-full bg-sky-500 px-1.5 text-xs font-semibold text-white"
      aria-hidden="true"
      data-testid="runtime-updates-count"
    >
      {count}
    </span>
  );
}

function RescanItem({ rescanning, onRescan }: { rescanning: boolean; onRescan: () => void }) {
  const { t } = useTranslation();
  const Icon = rescanning ? IconLoader2 : IconRefresh;
  return (
    <DropdownMenuItem
      className={menuItemClassName}
      data-testid="rescan-agents-button"
      disabled={rescanning}
      onSelect={onRescan}
    >
      <Icon className={cn("mr-2 h-4 w-4", rescanning && "animate-spin")} aria-hidden="true" />
      {t("agents:rescan")}
    </DropdownMenuItem>
  );
}

/**
 * The page's single "..." menu: runtime updates, agent options, the host
 * terminal, rescan and adding a custom agent. A surface an item opens takes
 * focus itself, so closing the menu must not pull focus back first.
 */
export function AgentsPageMenu({
  canManage,
  rescanning,
  runtimeUpdateCount,
  triggerRef,
  onOpenRuntimeUpdates,
  onOpenOptions,
  onOpenShell,
  onRescan,
  onOpenCustomAgent,
}: AgentsPageMenuProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const { schedule, onCloseAutoFocus } = useMenuSurfaceAction();
  const hasUpdates = runtimeUpdateCount > 0;
  const label = hasUpdates
    ? t("agents:agentsPageMenuLabelWithUpdates", { count: runtimeUpdateCount })
    : t("agents:agentsPageMenuLabel");
  return (
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild>
        <Button
          ref={triggerRef}
          type="button"
          variant="outline"
          size={hasUpdates ? "default" : "icon"}
          className="cursor-pointer active:scale-95"
          aria-label={label}
          data-testid="agents-page-menu-trigger"
        >
          <IconDots className="size-4" aria-hidden="true" />
          {hasUpdates && <UpdateCountBadge count={runtimeUpdateCount} />}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-auto min-w-48"
        onCloseAutoFocus={onCloseAutoFocus}
      >
        <DropdownMenuItem
          className={menuItemClassName}
          data-testid="runtime-updates-button"
          onSelect={() =>
            schedule(() => {
              if (triggerRef.current) onOpenRuntimeUpdates(triggerRef.current);
            })
          }
        >
          <IconRefresh className="mr-2 h-4 w-4" aria-hidden="true" />
          {t("agents:runtimeUpdatesTitle")}
          {hasUpdates && (
            <span
              className="ml-auto text-muted-foreground"
              data-testid="runtime-updates-item-count"
            >
              {runtimeUpdateCount}
            </span>
          )}
        </DropdownMenuItem>
        <DropdownMenuItem
          className={menuItemClassName}
          data-testid="agent-options-trigger"
          onSelect={() => schedule(onOpenOptions)}
        >
          <IconAdjustments className="mr-2 h-4 w-4" aria-hidden="true" />
          {t("agents:options")}
        </DropdownMenuItem>
        <DropdownMenuItem
          className={menuItemClassName}
          data-testid="open-host-shell"
          onSelect={() => schedule(onOpenShell)}
        >
          <IconTerminal2 className="mr-2 h-4 w-4" aria-hidden="true" />
          {t("agents:terminal")}
        </DropdownMenuItem>
        <RescanItem rescanning={rescanning} onRescan={onRescan} />
        {canManage && (
          <DropdownMenuItem
            className={menuItemClassName}
            data-testid="new-agent-button"
            onSelect={() => schedule(onOpenCustomAgent)}
          >
            <IconPlus className="mr-2 h-4 w-4" aria-hidden="true" />
            {t("agents:addTuiAgent")}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
