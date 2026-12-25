"use client";

import { useLayoutEffect, useRef, useState } from "react";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { useTranslation } from "react-i18next";
import { IconActivity } from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useBackgroundWork } from "@/hooks/domains/session/use-background-work";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { COMPOSER_STATUS_ACTION_CLASS } from "../composer-status-item";
import { BackgroundWorkMobileSurface } from "./background-work-mobile-surface";
import { RunningWorkSummary } from "./background-work-summary";

type BackgroundWorkChipProps = {
  sessionId: string | null;
  detailActive?: boolean;
  onRequestComposerFocus?: () => void;
};

export function BackgroundWorkChip(props: BackgroundWorkChipProps) {
  return <SessionBackgroundWork key={props.sessionId} {...props} />;
}

function SessionBackgroundWork({
  sessionId,
  detailActive = true,
  onRequestComposerFocus,
}: BackgroundWorkChipProps) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const work = useBackgroundWork(sessionId, { detailActive });
  const count = work.runningWorkloads.length;
  const [expanded, setExpanded] = useState(false);
  const [inspection, setInspection] = useState<{ workId?: string } | null>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const ownsFocus = useRef(false);
  const restore = useRef<HTMLElement | null>(null);
  const focusTrigger = useRef(false);

  useLayoutEffect(() => {
    if (!count) {
      setExpanded(false);
      if (ownsFocus.current && !inspection) onRequestComposerFocus?.();
      ownsFocus.current = false;
    }
    if (focusTrigger.current) {
      trigger.current?.focus();
      focusTrigger.current = false;
    }
  }, [count, expanded, inspection, onRequestComposerFocus]);

  const close = () => {
    focusTrigger.current = true;
    setExpanded(false);
  };
  const inspect = (workId?: string, title?: string) => {
    if (isMobile || !isFinePointer) {
      restore.current = document.activeElement as HTMLElement;
      setInspection({ workId });
      return;
    }
    setExpanded(false);
    useDockviewStore.getState().addBackgroundWorkPanel?.({
      sessionId: sessionId ?? undefined,
      workId,
      title,
      inCenter: true,
    });
  };
  const focusProps = {
    onFocus: () => {
      ownsFocus.current = true;
    },
    onBlur: () => {
      ownsFocus.current = false;
    },
  };
  return (
    <>
      {count > 0 &&
        (expanded ? (
          <RunningWorkSummary
            workloads={work.runningWorkloads}
            onOpenWorkload={inspect}
            onOpenAll={() => inspect()}
            onClose={close}
            {...focusProps}
          />
        ) : (
          <button
            ref={trigger}
            type="button"
            data-testid="background-work-chip"
            aria-label={t("task:backgroundJobs", { count })}
            aria-expanded={false}
            onClick={() => setExpanded(true)}
            {...focusProps}
            className={cn(COMPOSER_STATUS_ACTION_CLASS, "min-w-0 max-w-full")}
          >
            <IconActivity aria-hidden="true" />
            <span className="truncate">{t("task:backgroundCount", { count })}</span>
          </button>
        ))}
      {inspection && (
        <InspectionDrawer
          sessionId={sessionId}
          work={work}
          initialWorkId={inspection.workId}
          onClose={() => setInspection(null)}
          onReturnFocus={() => {
            if (restore.current?.isConnected) restore.current.focus();
            else onRequestComposerFocus?.();
          }}
        />
      )}
    </>
  );
}

function InspectionDrawer({
  sessionId,
  work,
  initialWorkId,
  onClose,
  onReturnFocus,
}: {
  sessionId: string | null;
  work: ReturnType<typeof useBackgroundWork>;
  initialWorkId?: string;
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
          onClose={onClose}
        />
      </DrawerContent>
    </Drawer>
  );
}
