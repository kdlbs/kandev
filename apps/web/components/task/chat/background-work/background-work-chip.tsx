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
import { IconActivity } from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useBackgroundWork } from "@/hooks/domains/session/use-background-work";
import { useDockviewStore } from "@/lib/state/dockview-store";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { COMPOSER_STATUS_ACTION_CLASS } from "../composer-status-item";
import { BackgroundWorkMobileSurface } from "./background-work-mobile-surface";
import { WakeupHoldControl } from "./wakeup-hold";
import { RunningWorkSummary } from "./background-work-summary";
import { UnknownJobsLabel } from "./unknown-jobs-label";

import type { CommandWait } from "@/lib/types/http";
import { summarizeBackgroundWork } from "./command-wait-summary";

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
  label?: string;
  count: number;
  open: boolean;
} & ComponentPropsWithoutRef<"button">;

const BackgroundWorkTrigger = forwardRef<HTMLButtonElement, TriggerButtonProps>(
  function BackgroundWorkTrigger({ label, count, open, className, ...buttonProps }, ref) {
    const { t } = useTranslation();
    return (
      <button
        {...buttonProps}
        ref={ref}
        type="button"
        data-testid="background-work-chip"
        aria-label={label ?? t("task:backgroundJobs", { count })}
        aria-expanded={open}
        className={cn(
          COMPOSER_STATUS_ACTION_CLASS,
          "min-w-0 max-w-full",
          open && "bg-muted text-foreground ring-1 ring-foreground/10",
          className,
        )}
      >
        <IconActivity aria-hidden="true" />
        <span aria-live="polite" className="truncate">
          {label ?? t("task:backgroundCount", { count })}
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
  return (
    <>
      <BackgroundWorkSummary {...props} work={work} />
      {sessionId && detailActive && (
        <WakeupHoldControl
          sessionId={sessionId}
          surface="held"
          hasRunningJobs={work.runningWorkloads.length > 0}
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

function useSummarySurfaceState(sessionId: string | null, usesDrawer: boolean) {
  const [open, setOpen] = useState(false);
  const [returnWorkId, setReturnWorkId] = useState<string | undefined>(undefined);
  const [inspection, setInspection] = useState<{ workId?: string; history?: boolean } | null>(null);
  const ownsFocus = useRef(false);
  const restore = useRef<HTMLElement | null>(null);
  const reopeningSummary = useRef(false);

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen);
    if (!nextOpen) setReturnWorkId(undefined);
  };

  const inspect = (workId?: string, title?: string, history = false) => {
    setOpen(false);
    setReturnWorkId(undefined);
    if (usesDrawer) {
      restore.current = document.activeElement as HTMLElement;
      setInspection({ workId, history });
      return;
    }
    openBackgroundPanel(sessionId, workId, title, history);
  };

  return {
    open,
    returnWorkId,
    setReturnWorkId,
    setOpen,
    inspection,
    setInspection,
    ownsFocus,
    restore,
    reopeningSummary,
    handleOpenChange,
    inspect,
    focusHandlers: trackFocus(ownsFocus),
  };
}

function BackgroundWorkSummary({
  commandWait,
  processDetected,
  sessionId,
  onRequestComposerFocus,
  work,
}: BackgroundWorkChipProps & { work: ReturnType<typeof useBackgroundWork> }) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const usesDrawer = isMobile || !isFinePointer;
  const { t } = useTranslation();
  const { count, label, workloads } = summarizeBackgroundWork(
    work.runningWorkloads,
    work.workloads,
    commandWait,
    t,
  );
  const visible = count > 0 || !!commandWait;
  const {
    open,
    returnWorkId,
    setReturnWorkId,
    setOpen,
    inspection,
    setInspection,
    ownsFocus,
    restore,
    reopeningSummary,
    handleOpenChange,
    inspect,
    focusHandlers,
  } = useSummarySurfaceState(sessionId, usesDrawer);

  useLayoutEffect(() => {
    if (visible) return;
    setOpen(false);
    setReturnWorkId(undefined);
    if (ownsFocus.current && !inspection) onRequestComposerFocus?.();
    ownsFocus.current = false;
  }, [visible, inspection, onRequestComposerFocus, ownsFocus, setOpen, setReturnWorkId]);

  return (
    <>
      <ProcessIndicator
        visible={!visible && processDetected === true && !inspection}
        usesDrawer={usesDrawer}
        onRequestComposerFocus={onRequestComposerFocus}
      />
      {!visible && !processDetected && work.unknownJobCount > 0 && (
        <UnknownJobsLabel
          count={work.unknownJobCount}
          onOpen={() => inspect(undefined, undefined, true)}
        />
      )}
      {visible && (
        <SummarySurface
          usesDrawer={usesDrawer}
          open={open}
          hidden={Boolean(inspection)}
          onOpenChange={handleOpenChange}
          commandWait={commandWait}
          workloads={workloads}
          initialFocusWorkId={returnWorkId}
          onOpenWorkload={inspect}
          onOpenAll={(history) => inspect(undefined, undefined, history)}
          focusHandlers={focusHandlers}
        >
          <BackgroundWorkTrigger label={label} count={count} open={open} {...focusHandlers} />
        </SummarySurface>
      )}
      {inspection && (
        <InspectionDrawer
          sessionId={sessionId}
          work={work}
          initialWorkId={inspection.workId}
          history={inspection.history}
          onBackToSummary={(workId) => {
            reopeningSummary.current = true;
            setInspection(null);
            setReturnWorkId(workId);
            setOpen(true);
          }}
          onClose={() => {
            reopeningSummary.current = false;
            setInspection(null);
          }}
          onReturnFocus={() => {
            if (reopeningSummary.current) {
              reopeningSummary.current = false;
              return;
            }
            if (restore.current?.isConnected) restore.current.focus();
            else onRequestComposerFocus?.();
          }}
        />
      )}
    </>
  );
}

function ProcessIndicator({
  visible,
  usesDrawer,
  onRequestComposerFocus,
}: {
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
        {visible ? label : ""}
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

type FocusHandlers = {
  onFocus: () => void;
  onBlur: () => void;
};

function SummarySurface({
  usesDrawer,
  open,
  hidden,
  onOpenChange,
  commandWait,
  workloads,
  initialFocusWorkId,
  onOpenWorkload,
  onOpenAll,
  focusHandlers,
  children,
}: {
  usesDrawer: boolean;
  open: boolean;
  hidden: boolean;
  onOpenChange: (open: boolean) => void;
  commandWait?: CommandWait | null;
  workloads: WorkloadRunObservation[];
  initialFocusWorkId?: string;
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: (history?: boolean) => void;
  focusHandlers: FocusHandlers;
  children: React.ReactNode;
}) {
  if (usesDrawer) {
    return (
      <MobileSummaryDrawer
        open={open}
        hidden={hidden}
        onOpenChange={onOpenChange}
        commandWait={commandWait}
        workloads={workloads}
        initialFocusWorkId={initialFocusWorkId}
        onOpenWorkload={onOpenWorkload}
        onOpenAll={onOpenAll}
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
      workloads={workloads}
      onOpenWorkload={onOpenWorkload}
      onOpenAll={onOpenAll}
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
  workloads,
  onOpenWorkload,
  onOpenAll,
  focusHandlers,
}: {
  children: React.ReactNode;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  commandWait?: CommandWait | null;
  workloads: WorkloadRunObservation[];
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: (history?: boolean) => void;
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
          workloads={workloads}
          commandWait={commandWait}
          onOpenWorkload={onOpenWorkload}
          onOpenAll={() => onOpenAll(!!commandWait && !commandWait.active)}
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
  workloads,
  initialFocusWorkId,
  onOpenWorkload,
  onOpenAll,
  focusHandlers,
}: {
  children: React.ReactNode;
  open: boolean;
  hidden: boolean;
  onOpenChange: (open: boolean) => void;
  commandWait?: CommandWait | null;
  workloads: WorkloadRunObservation[];
  initialFocusWorkId?: string;
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: (history?: boolean) => void;
  focusHandlers: FocusHandlers;
}) {
  const { t } = useTranslation();
  return (
    <Drawer autoFocus open={open && !hidden} onOpenChange={onOpenChange}>
      <DrawerTrigger asChild>{children}</DrawerTrigger>
      {!hidden && (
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
            workloads={workloads}
            commandWait={commandWait}
            onOpenWorkload={onOpenWorkload}
            onOpenAll={() => onOpenAll(!!commandWait && !commandWait.active)}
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
