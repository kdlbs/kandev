"use client";

import type { ReactNode } from "react";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { useTranslation } from "react-i18next";
import type { CommandWait } from "@/lib/types/http";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { AgentView } from "@/lib/subagents/subagent-views";
import { RunningWorkSummary } from "./background-work-summary";

export type FocusHandlers = {
  onFocus: () => void;
  onBlur: () => void;
};

export function SummarySurface({
  usesDrawer,
  open,
  hidden,
  onOpenChange,
  commandWait,
  sessionId,
  agents,
  onOpenAgent,
  onOpenAllAgents,
  workloads,
  initialFocusWorkId,
  onOpenWorkload,
  onOpenAll,
  onOpenResources,
  focusHandlers,
  children,
}: {
  usesDrawer: boolean;
  open: boolean;
  hidden: boolean;
  onOpenChange: (open: boolean) => void;
  commandWait?: CommandWait | null;
  sessionId: string;
  agents: AgentView[];
  onOpenAgent: (agent: AgentView) => void;
  onOpenAllAgents: () => void;
  workloads: WorkloadRunObservation[];
  initialFocusWorkId?: string;
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: (history?: boolean) => void;
  onOpenResources?: () => void;
  focusHandlers: FocusHandlers;
  children: ReactNode;
}) {
  if (usesDrawer) {
    return (
      <MobileSummaryDrawer
        open={open}
        hidden={hidden}
        onOpenChange={onOpenChange}
        commandWait={commandWait}
        sessionId={sessionId}
        agents={agents}
        onOpenAgent={onOpenAgent}
        onOpenAllAgents={onOpenAllAgents}
        workloads={workloads}
        initialFocusWorkId={initialFocusWorkId}
        onOpenWorkload={onOpenWorkload}
        onOpenAll={onOpenAll}
        onOpenResources={onOpenResources}
        focusHandlers={focusHandlers}
      >
        {children}
      </MobileSummaryDrawer>
    );
  }
  return (
    <DesktopSummaryPopover
      open={open}
      onOpenChange={onOpenChange}
      commandWait={commandWait}
      sessionId={sessionId}
      agents={agents}
      onOpenAgent={onOpenAgent}
      onOpenAllAgents={onOpenAllAgents}
      workloads={workloads}
      onOpenWorkload={onOpenWorkload}
      onOpenAll={onOpenAll}
      onOpenResources={onOpenResources}
      focusHandlers={focusHandlers}
    >
      {children}
    </DesktopSummaryPopover>
  );
}

function DesktopSummaryPopover({
  children,
  open,
  onOpenChange,
  commandWait,
  sessionId,
  agents,
  onOpenAgent,
  onOpenAllAgents,
  workloads,
  onOpenWorkload,
  onOpenAll,
  onOpenResources,
  focusHandlers,
}: {
  children: ReactNode;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  commandWait?: CommandWait | null;
  sessionId: string;
  agents: AgentView[];
  onOpenAgent: (agent: AgentView) => void;
  onOpenAllAgents: () => void;
  workloads: WorkloadRunObservation[];
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: (history?: boolean) => void;
  onOpenResources?: () => void;
  focusHandlers: FocusHandlers;
}) {
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger asChild>{children}</PopoverTrigger>
      <PopoverContent
        side="top"
        align="start"
        sideOffset={6}
        collisionPadding={8}
        data-testid="background-work-popover"
        className="w-96 max-w-[calc(100vw-1rem)] gap-0 p-0 shadow-lg"
        {...focusHandlers}
      >
        <RunningWorkSummary
          sessionId={sessionId}
          agents={agents}
          onOpenAgent={onOpenAgent}
          onOpenAllAgents={onOpenAllAgents}
          workloads={workloads}
          commandWait={commandWait}
          onOpenWorkload={onOpenWorkload}
          onOpenAll={() => onOpenAll(!!commandWait && !commandWait.active)}
          onOpenResources={onOpenResources}
        />
      </PopoverContent>
    </Popover>
  );
}

function MobileSummaryDrawer({
  children,
  open,
  hidden,
  onOpenChange,
  commandWait,
  sessionId,
  agents,
  onOpenAgent,
  onOpenAllAgents,
  workloads,
  initialFocusWorkId,
  onOpenWorkload,
  onOpenAll,
  onOpenResources,
  focusHandlers,
}: {
  children: ReactNode;
  open: boolean;
  hidden: boolean;
  onOpenChange: (open: boolean) => void;
  commandWait?: CommandWait | null;
  sessionId: string;
  agents: AgentView[];
  onOpenAgent: (agent: AgentView) => void;
  onOpenAllAgents: () => void;
  workloads: WorkloadRunObservation[];
  initialFocusWorkId?: string;
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: (history?: boolean) => void;
  onOpenResources?: () => void;
  focusHandlers: FocusHandlers;
}) {
  const { t } = useTranslation();
  return (
    <Drawer autoFocus open={open && !hidden} onOpenChange={onOpenChange}>
      <DrawerTrigger asChild>{children}</DrawerTrigger>
      {open && !hidden && (
        <DrawerContent
          data-testid="background-work-summary-drawer"
          className="max-h-[min(75dvh,calc(100dvh-env(safe-area-inset-bottom)))]"
          onOpenAutoFocus={(event) => {
            if (!initialFocusWorkId || !(event.currentTarget instanceof HTMLElement)) return;
            const target = event.currentTarget.querySelector<HTMLButtonElement>(
              `[data-testid="background-work-open-button-${initialFocusWorkId}"]`,
            );
            if (target) {
              event.preventDefault();
              target.focus();
            }
          }}
          {...focusHandlers}
        >
          <DrawerHeader className="sr-only">
            <DrawerTitle>{t("task:backgroundActivity")}</DrawerTitle>
            <DrawerDescription>{t("task:backgroundWorkDetailsDescription")}</DrawerDescription>
          </DrawerHeader>
          <RunningWorkSummary
            sessionId={sessionId}
            agents={agents}
            onOpenAgent={onOpenAgent}
            onOpenAllAgents={onOpenAllAgents}
            workloads={workloads}
            commandWait={commandWait}
            onOpenWorkload={onOpenWorkload}
            onOpenAll={() => onOpenAll(!!commandWait && !commandWait.active)}
            onOpenResources={onOpenResources}
            onClose={() => onOpenChange(false)}
            showClose
            touchTargets
            initialFocusWorkId={initialFocusWorkId}
          />
        </DrawerContent>
      )}
    </Drawer>
  );
}
