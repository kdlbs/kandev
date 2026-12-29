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

type BackgroundWorkChipProps = {
  processDetected?: boolean;
  sessionId: string | null;
  detailActive?: boolean;
  onRequestComposerFocus?: () => void;
};

export function BackgroundWorkChip(props: BackgroundWorkChipProps) {
  return <SessionBackgroundWork key={props.sessionId} {...props} />;
}

type TriggerButtonProps = {
  count: number;
  open: boolean;
} & ComponentPropsWithoutRef<"button">;

const BackgroundWorkTrigger = forwardRef<HTMLButtonElement, TriggerButtonProps>(
  function BackgroundWorkTrigger({ count, open, className, ...buttonProps }, ref) {
    const { t } = useTranslation();
    return (
      <button
        {...buttonProps}
        ref={ref}
        type="button"
        data-testid="background-work-chip"
        aria-label={t("task:backgroundJobs", { count })}
        aria-expanded={open}
        className={cn(
          COMPOSER_STATUS_ACTION_CLASS,
          "min-w-0 max-w-full",
          open && "bg-muted text-foreground ring-1 ring-foreground/10",
          className,
        )}
      >
        <IconActivity aria-hidden="true" />
        <span className="truncate">{t("task:backgroundCount", { count })}</span>
      </button>
    );
  },
);

function SessionBackgroundWork(props: BackgroundWorkChipProps) {
  const { sessionId, detailActive = true, onRequestComposerFocus } = props;
  const work = useBackgroundWork(sessionId, { detailActive });
  return (
    <>
      <BackgroundWorkSummary {...props} work={work} />
      {sessionId && detailActive && (
        <WakeupHoldControl
          sessionId={sessionId}
          hasRunningJobs={work.runningWorkloads.length > 0}
          onRequestComposerFocus={onRequestComposerFocus}
        />
      )}
    </>
  );
}

function BackgroundWorkSummary({
  processDetected,
  sessionId,
  onRequestComposerFocus,
  work,
}: BackgroundWorkChipProps & { work: ReturnType<typeof useBackgroundWork> }) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const usesDrawer = isMobile || !isFinePointer;
  const count = work.runningWorkloads.length;
  const [open, setOpen] = useState(false);
  const [returnWorkId, setReturnWorkId] = useState<string | undefined>(undefined);
  const [inspection, setInspection] = useState<{ workId?: string } | null>(null);
  const ownsFocus = useRef(false);
  const restore = useRef<HTMLElement | null>(null);
  const reopeningSummary = useRef(false);

  useLayoutEffect(() => {
    if (count > 0) return;
    setOpen(false);
    setReturnWorkId(undefined);
    if (ownsFocus.current && !inspection) onRequestComposerFocus?.();
    ownsFocus.current = false;
  }, [count, inspection, onRequestComposerFocus]);

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen);
    if (!nextOpen) setReturnWorkId(undefined);
  };

  const inspect = (workId?: string, title?: string) => {
    setOpen(false);
    setReturnWorkId(undefined);
    if (usesDrawer) {
      restore.current = document.activeElement as HTMLElement;
      setInspection({ workId });
      return;
    }
    useDockviewStore.getState().addBackgroundWorkPanel?.({
      sessionId: sessionId ?? undefined,
      workId,
      title,
      inCenter: true,
    });
  };

  const focusHandlers = {
    onFocus: () => {
      ownsFocus.current = true;
    },
    onBlur: () => {
      ownsFocus.current = false;
    },
  };

  return (
    <>
      <ProcessIndicator
        visible={count === 0 && processDetected === true && !inspection}
        usesDrawer={usesDrawer}
        onRequestComposerFocus={onRequestComposerFocus}
      />
      {count > 0 && (
        <SummarySurface
          usesDrawer={usesDrawer}
          open={open}
          hidden={Boolean(inspection)}
          onOpenChange={handleOpenChange}
          workloads={work.runningWorkloads}
          initialFocusWorkId={returnWorkId}
          onOpenWorkload={inspect}
          onOpenAll={() => inspect()}
          focusHandlers={focusHandlers}
        >
          <BackgroundWorkTrigger count={count} open={open} {...focusHandlers} />
        </SummarySurface>
      )}
      {inspection && (
        <InspectionDrawer
          sessionId={sessionId}
          work={work}
          initialWorkId={inspection.workId}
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
  const focusHandlers = {
    onFocus: () => {
      focused.current = true;
    },
    onBlur: () => {
      focused.current = false;
    },
  };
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
  workloads: WorkloadRunObservation[];
  initialFocusWorkId?: string;
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: () => void;
  focusHandlers: FocusHandlers;
  children: React.ReactNode;
}) {
  if (usesDrawer) {
    return (
      <MobileSummaryDrawer
        open={open}
        hidden={hidden}
        onOpenChange={onOpenChange}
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
  workloads,
  onOpenWorkload,
  onOpenAll,
  focusHandlers,
}: {
  children: React.ReactNode;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  workloads: WorkloadRunObservation[];
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: () => void;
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
          onOpenWorkload={onOpenWorkload}
          onOpenAll={onOpenAll}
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
  workloads: WorkloadRunObservation[];
  initialFocusWorkId?: string;
  onOpenWorkload: (workId: string, title: string) => void;
  onOpenAll: () => void;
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
            onOpenWorkload={onOpenWorkload}
            onOpenAll={onOpenAll}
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
  onBackToSummary,
  onClose,
  onReturnFocus,
}: {
  sessionId: string | null;
  work: ReturnType<typeof useBackgroundWork>;
  initialWorkId?: string;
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
          onBackToSummary={onBackToSummary}
          onClose={onClose}
        />
      </DrawerContent>
    </Drawer>
  );
}
