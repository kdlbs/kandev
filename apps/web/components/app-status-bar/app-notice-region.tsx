"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { AgentRuntimeUnavailableAlert } from "./agent-runtime-unavailable-alert";
import {
  BackendReloadRequiredNotice,
  useBackendReloadNoticeActive,
} from "./backend-reload-required-alert";
import { ConnectionLostNotice } from "./connection-lost-notice";

const NOTICE_HEIGHT_PROPERTY = "--app-notice-height";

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

  const notices = [
    runtimeActive && { id: "runtime", Notice: AgentRuntimeUnavailableAlert },
    reloadRequired && { id: "reload", Notice: BackendReloadRequiredNotice },
    connectionLost && { id: "connection", Notice: ConnectionLostNotice },
  ].filter((notice) => notice !== false);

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
      {notices.slice(0, expanded ? undefined : 1).map(({ id, Notice }, index) => (
        <Notice key={id} toggle={index === 0 && toggle} />
      ))}
    </div>
  );
}
