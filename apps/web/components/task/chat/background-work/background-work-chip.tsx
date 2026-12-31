"use client";

import {
  forwardRef,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithoutRef,
} from "react";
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
import type { TFunction } from "i18next";
import { IconActivity, IconAlertCircle } from "@tabler/icons-react";
import { useAppStore } from "@/components/state-provider";
import { useSubagents } from "@/hooks/domains/session/use-subagents";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useBackgroundWork } from "@/hooks/domains/session/use-background-work";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { isStoredUserPrompt } from "@/lib/session-last-prompt";
import { openTaskManager } from "@/lib/state/task-manager-dialog";
import { cn } from "@/lib/utils";
import type { AgentView } from "@/lib/subagents/subagent-views";
import { COMPOSER_STATUS_ACTION_CLASS } from "../composer-status-item";
import { useAgentsUseDrawer, useOpenAgent } from "../subagents/open-agent";
import { AgentListDrawer } from "./background-work-agent-list-drawer";
import { BackgroundWorkMobileSurface } from "./background-work-mobile-surface";
import { WakeupHoldControl } from "./wakeup-hold";
import { SummarySurface, type FocusHandlers } from "./background-work-summary-surface";
import { summarizeActivity, type ActivityChipSegment } from "./activity-summary";
import { UnknownJobsLabel } from "./unknown-jobs-label";

import type { CommandWait } from "@/lib/types/http";

type BackgroundWorkChipProps = {
  commandWait?: CommandWait | null;
  processDetected?: boolean;
  sessionId: string | null;
  detailActive?: boolean;
  onRequestComposerFocus?: () => void;
};

export function BackgroundWorkChip(props: BackgroundWorkChipProps) {
  return <SessionBackgroundWork key={props.sessionId} {...props} />;
}

type TriggerButtonProps = {
  label: string;
  segments: ActivityChipSegment[];
  open: boolean;
} & ComponentPropsWithoutRef<"button">;

const BackgroundWorkTrigger = forwardRef<HTMLButtonElement, TriggerButtonProps>(
  function BackgroundWorkTrigger({ label, segments, open, className, ...buttonProps }, ref) {
    const onlyFailed = segments.length === 1 && segments[0].kind === "failed";
    return (
      <button
        {...buttonProps}
        ref={ref}
        type="button"
        data-testid="background-work-chip"
        aria-label={label}
        aria-expanded={open}
        className={cn(
          COMPOSER_STATUS_ACTION_CLASS,
          "min-w-0 max-w-full",
          open && "bg-muted text-foreground ring-1 ring-foreground/10",
          className,
        )}
      >
        {onlyFailed ? (
          <IconAlertCircle
            aria-hidden="true"
            data-testid="background-work-chip-failed-icon"
            className="text-destructive"
          />
        ) : (
          <IconActivity aria-hidden="true" />
        )}
        <span aria-live="polite" className="inline-flex min-w-0 items-center truncate">
          {segments.map((segment, index) => (
            <span key={segment.kind} className="inline-flex min-w-0 items-center">
              {index > 0 && <span className="whitespace-pre"> · </span>}
              {segment.kind === "failed" && !onlyFailed && (
                <IconAlertCircle
                  aria-hidden="true"
                  size={14}
                  data-testid="background-work-chip-failed-icon"
                  className="mr-1 shrink-0 text-destructive"
                />
              )}
              <span className="truncate">{segment.text}</span>
            </span>
          ))}
        </span>
      </button>
    );
  },
);

function trackFocus(ref: { current: boolean }) {
  return {
    onFocus: () => {
      ref.current = true;
    },
    onBlur: () => {
      ref.current = false;
    },
  };
}

function SessionBackgroundWork(props: BackgroundWorkChipProps) {
  const {
    sessionId,
    detailActive = true,
    commandWait,
    processDetected,
    onRequestComposerFocus,
  } = props;
  const work = useBackgroundWork(sessionId, { detailActive, commandWait, processDetected });
  const hasRunningJobs = work.runningWorkloads.some((job) => job.kind !== "subagent");
  return (
    <>
      <BackgroundWorkSummary {...props} work={work} />
      {sessionId && detailActive && (
        <WakeupHoldControl
          sessionId={sessionId}
          surface="held"
          hasRunningJobs={hasRunningJobs}
          onRequestComposerFocus={onRequestComposerFocus}
        />
      )}
    </>
  );
}

function openBackgroundPanel(
  sessionId: string | null,
  workId?: string,
  title?: string,
  history?: boolean,
) {
  useDockviewStore.getState().addBackgroundWorkPanel?.({
    sessionId: sessionId ?? undefined,
    workId,
    title,
    inCenter: true,
    ...(history ? { history: true } : {}),
  });
}

function useSummaryActivity({
  commandWait,
  sessionId,
  detailActive,
  work,
  t,
}: {
  commandWait?: CommandWait | null;
  sessionId: string | null;
  detailActive: boolean;
  work: ReturnType<typeof useBackgroundWork>;
  t: TFunction;
}) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const usesDrawer = isMobile || !isFinePointer;
  const subagents = useSubagents(sessionId, { detailActive });
  const livePrompt = useAppStore((state) =>
    sessionId ? state.messages?.bySession?.[sessionId]?.findLast(isStoredUserPrompt) : undefined,
  );
  const timelinePrompt = useAppStore((state) =>
    sessionId
      ? state.messages?.timelineBySession?.[sessionId]?.readerMessages?.findLast(isStoredUserPrompt)
      : undefined,
  );
  const activity = summarizeActivity({
    agents: subagents.agents,
    runningWorkloads: work.runningWorkloads,
    workloads: work.workloads,
    commandWait,
    prompts: [livePrompt, timelinePrompt],
    t,
  });
  return {
    activity,
    subagents,
    usesDrawer,
  };
}

function useSummaryLayerState({
  visible,
  onRequestComposerFocus,
}: {
  visible: boolean;
  onRequestComposerFocus?: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [returnWorkId, setReturnWorkId] = useState<string | undefined>(undefined);
  const [inspection, setInspection] = useState<{ workId?: string; history?: boolean } | null>(null);
  const [agentsInspection, setAgentsInspection] = useState(false);
  const ownsFocus = useRef(false);
  const restore = useRef<HTMLElement | null>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const reopeningSummary = useRef(false);

  useLayoutEffect(() => {
    if (visible) return;
    setOpen(false);
    setReturnWorkId(undefined);
    if (ownsFocus.current && !inspection && !agentsInspection) onRequestComposerFocus?.();
    ownsFocus.current = false;
  }, [visible, inspection, agentsInspection, onRequestComposerFocus]);

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen);
    if (nextOpen) return;
    setReturnWorkId(undefined);
    window.setTimeout(() => {
      if (!inspection && !agentsInspection && triggerRef.current?.isConnected) {
        triggerRef.current.focus();
      }
    }, 0);
  };
  const closeSummary = () => {
    setOpen(false);
    setReturnWorkId(undefined);
  };
  const rememberFocus = () => {
    restore.current = triggerRef.current ?? (document.activeElement as HTMLElement | null);
  };
  const restoreFocus = () => {
    if (restore.current?.isConnected) restore.current.focus();
    else onRequestComposerFocus?.();
  };
  return {
    open,
    setOpen,
    returnWorkId,
    setReturnWorkId,
    inspection,
    setInspection,
    agentsInspection,
    setAgentsInspection,
    ownsFocus,
    triggerRef,
    reopeningSummary,
    handleOpenChange,
    closeSummary,
    rememberFocus,
    restoreFocus,
  };
}

type SummaryLayerState = ReturnType<typeof useSummaryLayerState>;

function useSummaryActions({
  sessionId,
  usesDrawer,
  state,
  t,
}: {
  sessionId: string | null;
  usesDrawer: boolean;
  state: SummaryLayerState;
  t: TFunction;
}) {
  const openAgent = useOpenAgent();
  const agentsUseDrawer = useAgentsUseDrawer() || usesDrawer;
  const openAgentTarget = (agent: AgentView) => {
    openAgent(
      {
        sessionId: sessionId ?? agent.workload?.session_id ?? "",
        callId: agent.id,
        title: agent.title ?? t("task:subagent"),
      },
      state.triggerRef.current,
    );
  };
  const chooseAgent = (agent: AgentView) => {
    state.closeSummary();
    openAgentTarget(agent);
  };
  const inspect = (workId?: string, title?: string, history = false) => {
    state.closeSummary();
    if (usesDrawer) {
      state.rememberFocus();
      state.setInspection({ workId, history });
      return;
    }
    openBackgroundPanel(sessionId, workId, title, history);
  };
  const openAllAgents = () => {
    state.closeSummary();
    if (agentsUseDrawer) {
      state.rememberFocus();
      state.setAgentsInspection(true);
      return;
    }
    useDockviewStore.getState().addAgentsPanel({ sessionId: sessionId ?? undefined });
  };
  const chooseAgentFromAll = (agent: AgentView) => {
    state.setAgentsInspection(false);
    openAgentTarget(agent);
  };
  const onBackToSummary = (workId: string) => {
    state.reopeningSummary.current = true;
    state.setInspection(null);
    state.setReturnWorkId(workId);
    state.setOpen(true);
  };
  const closeInspection = () => {
    state.reopeningSummary.current = false;
    state.setInspection(null);
  };
  const returnInspectionFocus = () => {
    if (state.reopeningSummary.current) {
      state.reopeningSummary.current = false;
      return;
    }
    state.restoreFocus();
  };
  return {
    chooseAgent,
    inspect,
    openAllAgents,
    chooseAgentFromAll,
    onBackToSummary,
    closeInspection,
    returnInspectionFocus,
    closeAgentsInspection: () => state.setAgentsInspection(false),
  };
}

function useSummaryInteraction({
  sessionId,
  usesDrawer,
  visible,
  onRequestComposerFocus,
  t,
}: {
  sessionId: string | null;
  usesDrawer: boolean;
  visible: boolean;
  onRequestComposerFocus?: () => void;
  t: TFunction;
}) {
  const state = useSummaryLayerState({ visible, onRequestComposerFocus });
  const actions = useSummaryActions({ sessionId, usesDrawer, state, t });
  return {
    ...state,
    ...actions,
    inspectionOpen: Boolean(state.inspection) || state.agentsInspection,
  };
}

function BackgroundWorkSummary({
  commandWait,
  processDetected,
  sessionId,
  detailActive = true,
  onRequestComposerFocus,
  work,
}: BackgroundWorkChipProps & { work: ReturnType<typeof useBackgroundWork> }) {
  const { t } = useTranslation();
  const { activity, subagents, usesDrawer } = useSummaryActivity({
    commandWait,
    sessionId,
    detailActive,
    work,
    t,
  });
  const visible = activity.visible;
  const ui = useSummaryInteraction({
    sessionId,
    usesDrawer,
    visible,
    onRequestComposerFocus,
    t,
  });
  const focusHandlers = trackFocus(ui.ownsFocus);
  const showUnknownJobs = !visible && !processDetected && work.unknownJobCount > 0;
  return (
    <>
      <ProcessIndicator
        announcement={
          showUnknownJobs ? t("task:backgroundUnknownJobs", { count: work.unknownJobCount }) : ""
        }
        visible={!visible && processDetected === true && !ui.inspectionOpen}
        usesDrawer={usesDrawer}
        onRequestComposerFocus={onRequestComposerFocus}
      />
      {showUnknownJobs && (
        <UnknownJobsLabel
          count={work.unknownJobCount}
          onOpen={() => ui.inspect(undefined, undefined, true)}
        />
      )}
      {visible && (
        <SummarySurface
          usesDrawer={usesDrawer}
          open={ui.open}
          hidden={ui.inspectionOpen}
          onOpenChange={ui.handleOpenChange}
          commandWait={commandWait}
          sessionId={sessionId ?? ""}
          agents={activity.summaryAgents}
          onOpenAgent={ui.chooseAgent}
          onOpenAllAgents={ui.openAllAgents}
          workloads={activity.background.workloads}
          initialFocusWorkId={ui.returnWorkId}
          onOpenWorkload={ui.inspect}
          onOpenAll={(history) => ui.inspect(undefined, undefined, history)}
          onOpenResources={
            sessionId ? () => openTaskManager({ tab: "processes", sessionId }) : undefined
          }
          focusHandlers={focusHandlers}
        >
          <BackgroundWorkTrigger
            ref={ui.triggerRef}
            label={activity.label}
            segments={activity.segments}
            open={ui.open}
            {...focusHandlers}
          />
        </SummarySurface>
      )}
      {ui.inspection && (
        <InspectionDrawer
          sessionId={sessionId}
          work={work}
          initialWorkId={ui.inspection.workId}
          history={ui.inspection.history}
          onBackToSummary={ui.onBackToSummary}
          onClose={ui.closeInspection}
          onReturnFocus={ui.returnInspectionFocus}
        />
      )}
      {ui.agentsInspection && (
        <AgentListDrawer
          sessionId={sessionId ?? ""}
          agents={subagents.agents}
          onOpenAgent={ui.chooseAgentFromAll}
          onClose={ui.closeAgentsInspection}
          onReturnFocus={ui.restoreFocus}
        />
      )}
    </>
  );
}

function ProcessIndicator({
  announcement,
  visible,
  usesDrawer,
  onRequestComposerFocus,
}: {
  announcement: string;
  visible: boolean;
  usesDrawer: boolean;
  onRequestComposerFocus?: () => void;
}) {
  const { t } = useTranslation();
  const label = t("task:backgroundProcessDetected");
  const explanation = t("task:backgroundProcessExplanation");
  const focused = useRef(false);
  useLayoutEffect(() => {
    if (visible || !focused.current) return;
    focused.current = false;
    if (document.activeElement === document.body) onRequestComposerFocus?.();
  }, [visible, onRequestComposerFocus]);
  const focusHandlers = trackFocus(focused);
  return (
    <>
      <span role="status" className="sr-only">
        {visible ? label : announcement}
      </span>
      {visible && (
        <ProcessIndicatorSurface
          usesDrawer={usesDrawer}
          label={label}
          explanation={explanation}
          focusHandlers={focusHandlers}
        />
      )}
    </>
  );
}

function ProcessIndicatorSurface({
  usesDrawer,
  label,
  explanation,
  focusHandlers,
}: {
  usesDrawer: boolean;
  label: string;
  explanation: string;
  focusHandlers: FocusHandlers;
}) {
  const trigger = (
    <button
      type="button"
      className={cn(COMPOSER_STATUS_ACTION_CLASS, "min-w-0 max-w-full")}
      data-testid="background-process-chip"
      {...focusHandlers}
    >
      <IconActivity aria-hidden="true" />
      <span className="truncate">{label}</span>
    </button>
  );
  if (usesDrawer)
    return (
      <Drawer autoFocus>
        <DrawerTrigger asChild>{trigger}</DrawerTrigger>
        <DrawerContent
          className="p-4 pb-[max(1rem,env(safe-area-inset-bottom))]"
          {...focusHandlers}
        >
          <DrawerHeader>
            <DrawerTitle>{label}</DrawerTitle>
            <DrawerDescription>{explanation}</DrawerDescription>
          </DrawerHeader>
        </DrawerContent>
      </Drawer>
    );
  return (
    <Popover>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent
        side="top"
        align="start"
        className="max-w-[calc(100vw-1rem)] text-sm"
        {...focusHandlers}
      >
        {explanation}
      </PopoverContent>
    </Popover>
  );
}

function InspectionDrawer({
  sessionId,
  work,
  initialWorkId,
  history,
  onBackToSummary,
  onClose,
  onReturnFocus,
}: {
  sessionId: string | null;
  work: ReturnType<typeof useBackgroundWork>;
  initialWorkId?: string;
  history?: boolean;
  onBackToSummary: (workId: string) => void;
  onClose: () => void;
  onReturnFocus: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Drawer
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DrawerContent
        data-testid="background-work-drawer-content"
        style={{ height: "100dvh", maxHeight: "100dvh", marginTop: 0 }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          onReturnFocus();
        }}
      >
        <DrawerHeader className="sr-only">
          <DrawerTitle>{t("task:backgroundWorkOverview")}</DrawerTitle>
          <DrawerDescription>{t("task:backgroundWorkDetailsDescription")}</DrawerDescription>
        </DrawerHeader>
        <BackgroundWorkMobileSurface
          sessionId={sessionId}
          workloads={work.workloads}
          isLoading={work.isLoading || work.isInitialLoading}
          loadError={work.loadError}
          onRetry={work.fetchWorkloads}
          onAction={work.executeAction}
          turnProcessGroupHandlesByWorkId={work.turnProcessGroupHandlesByWorkId}
          unreportedTurnProcessGroupWorkIds={work.unreportedTurnProcessGroupWorkIds}
          turnProcessGroupStatus={work.turnProcessGroupStatus}
          turnProcessGroupHoldRevision={work.turnProcessGroupHoldRevision}
          onRefresh={work.fetchWorkloads}
          initialWorkId={initialWorkId}
          history={history}
          onBackToSummary={onBackToSummary}
          onClose={onClose}
        />
      </DrawerContent>
    </Drawer>
  );
}
