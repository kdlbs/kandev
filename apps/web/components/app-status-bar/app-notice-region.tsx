"use client";

import { Fragment, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import {
  useMaintenanceDismissal,
  useMaintenanceProgress,
  useShrinkDismissal,
} from "@/hooks/domains/system/use-maintenance-progress";
import type { MaintenanceOperation, MaintenanceShrink } from "@/lib/types/system";
import { AgentRuntimeUnavailableAlert } from "./agent-runtime-unavailable-alert";
import {
  BackendReloadRequiredNotice,
  useBackendReloadNoticeActive,
} from "./backend-reload-required-alert";
import { ConnectionLostNotice } from "./connection-lost-notice";
import { MaintenanceProgressNotice } from "./maintenance-progress-notice";
import { ShrinkSuggestionNotice } from "./shrink-suggestion-notice";

type NoticeEntry = { id: string; render: (toggle: ReactNode) => ReactNode };

const NOTICE_HEIGHT_PROPERTY = "--app-notice-height";

function isMaintenanceNoticeVisible(operation: MaintenanceOperation): boolean {
  return operation.state === "running" || operation.state === "waiting";
}

/** The suggestion waits until no operation is running or waiting, so it never talks over a live run. */
function shrinkNoticeEntries(
  shrink: MaintenanceShrink | null,
  operations: MaintenanceOperation[],
  dismissed: boolean,
  close: () => void,
): NoticeEntry[] {
  if (!shrink || dismissed || operations.some(isMaintenanceNoticeVisible)) return [];
  return [
    {
      id: "shrink",
      render: (toggle) => (
        <ShrinkSuggestionNotice shrink={shrink} toggle={toggle} onClose={close} />
      ),
    },
  ];
}

function maintenanceNoticeEntries(
  operations: MaintenanceOperation[],
  isClosed: (kind: string) => boolean,
  close: (kind: string) => void,
): NoticeEntry[] {
  return operations
    .filter((operation) => isMaintenanceNoticeVisible(operation) && !isClosed(operation.kind))
    .map(
      (operation): NoticeEntry => ({
        id: `maintenance:${operation.kind}`,
        render: (toggle) => (
          <MaintenanceProgressNotice
            operation={operation}
            toggle={toggle}
            onClose={() => close(operation.kind)}
          />
        ),
      }),
    );
}

/** Publishes the region height so viewport-fixed chrome can start below the notices. */
function publishNoticeHeight(region: HTMLDivElement | null) {
  if (!region) return;
  const root = document.documentElement;
  const publish = () =>
    root.style.setProperty(NOTICE_HEIGHT_PROPERTY, `${region.getBoundingClientRect().height}px`);
  publish();
  const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(publish);
  observer?.observe(region);
  return () => {
    observer?.disconnect();
    root.style.removeProperty(NOTICE_HEIGHT_PROPERTY);
  };
}

/** Shows the most important application notice and keeps the others one click away. */
export function AppNoticeRegion() {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const runtimeActive = useAppStore(
    ({ agentRuntime }) => agentRuntime !== null && agentRuntime.status !== "available",
  );
  const connectionLost = useAppStore((state) => state.connection.issueSeverity === "lost");
  const reloadRequired = useBackendReloadNoticeActive();
  const maintenance = useMaintenanceProgress();
  const dismissal = useMaintenanceDismissal(maintenance.operations);
  const isAdmin = useIsAdmin();
  const shrinkDismissal = useShrinkDismissal(maintenance.shrink);

  const notices = [
    runtimeActive && {
      id: "runtime",
      render: (toggle: ReactNode) => <AgentRuntimeUnavailableAlert toggle={toggle} />,
    },
    reloadRequired && {
      id: "reload",
      render: (toggle: ReactNode) => <BackendReloadRequiredNotice toggle={toggle} />,
    },
    connectionLost && {
      id: "connection",
      render: (toggle: ReactNode) => <ConnectionLostNotice toggle={toggle} />,
    },
    ...maintenanceNoticeEntries(maintenance.operations, dismissal.isClosed, dismissal.close),
    ...(isAdmin
      ? shrinkNoticeEntries(
          maintenance.shrink,
          maintenance.operations,
          shrinkDismissal.isClosed,
          shrinkDismissal.close,
        )
      : []),
  ].filter((notice): notice is NoticeEntry => notice !== false);

  const others = notices.length - 1;
  const toggle = others > 0 && (
    <Button
      key="toggle"
      type="button"
      variant="ghost"
      aria-expanded={expanded}
      onClick={() => setExpanded((current) => !current)}
    >
      {expanded ? t("system:appNoticesLess") : t("system:appNoticesMore", { count: others })}
    </Button>
  );

  if (notices.length === 0) return null;
  return (
    <div ref={publishNoticeHeight} className="pt-safe min-w-0 shrink-0 bg-background">
      {notices.slice(0, expanded ? undefined : 1).map((notice, index) => (
        <Fragment key={notice.id}>{notice.render(index === 0 && toggle)}</Fragment>
      ))}
    </div>
  );
}
