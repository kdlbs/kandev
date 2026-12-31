"use client";

import { useState } from "react";
import type { AgentUpdateStatus } from "@/lib/api";
import { AgentOptionsDialog } from "@/app/settings/agents/agent-options-dialog";
import { AddTUIAgentDialog } from "@/components/settings/add-tui-agent-dialog";
import { HostShellDialog } from "@/components/settings/host-shell-dialog";
import { AgentsPageMenu, useRuntimeUpdateCount } from "@/components/settings/agents-page-menu";
import type { useAgentPageState } from "@/hooks/domains/settings/use-agent-page-state";
import type { useAgentRuntimeUpdateManager } from "@/hooks/domains/settings/use-agent-runtime-update-manager";

/**
 * The page-level actions: the "..." menu and the dialogs its items open. The
 * page owns the dialog state; focus returns to the menu trigger when a dialog
 * closes.
 */
export function AgentsPageActions({
  state,
  manager,
  statuses,
  hasRuntimeControl,
}: {
  state: ReturnType<typeof useAgentPageState>;
  manager: ReturnType<typeof useAgentRuntimeUpdateManager>;
  statuses: AgentUpdateStatus[];
  hasRuntimeControl: (agentName: string) => boolean;
}) {
  const [optionsOpen, setOptionsOpen] = useState(false);
  const [shellOpen, setShellOpen] = useState(false);
  const runtimeUpdateCount = useRuntimeUpdateCount({
    statuses,
    installJobs: state.installJobs,
    updateJobs: state.updateJobs,
    hasRuntimeControl,
  });
  const triggerRef = manager.headerButtonRef;
  const returnFocus = (event: Event) => {
    event.preventDefault();
    triggerRef.current?.focus();
  };
  return (
    <>
      <AgentsPageMenu
        canManage={state.canManage}
        rescanning={state.rescanning}
        runtimeUpdateCount={runtimeUpdateCount}
        triggerRef={triggerRef}
        onOpenRuntimeUpdates={(opener) => manager.openOverview(opener)}
        onOpenOptions={() => setOptionsOpen(true)}
        onOpenShell={() => setShellOpen(true)}
        onRescan={() => void state.handleRescan()}
        onOpenCustomAgent={() => state.setTuiDialogOpen(true)}
      />
      <AgentOptionsDialog
        open={optionsOpen}
        onOpenChange={setOptionsOpen}
        onCloseAutoFocus={returnFocus}
      />
      <HostShellDialog
        open={shellOpen}
        onOpenChange={setShellOpen}
        // Rescan after the user closes the shell: they may have installed an agent CLI or fixed auth.
        onClose={() => void state.handleRescan()}
        onCloseAutoFocus={returnFocus}
      />
      <AddTUIAgentDialog
        open={state.tuiDialogOpen}
        onOpenChange={state.setTuiDialogOpen}
        onSubmit={state.handleCreateCustomTUI}
        onCloseAutoFocus={returnFocus}
      />
    </>
  );
}
