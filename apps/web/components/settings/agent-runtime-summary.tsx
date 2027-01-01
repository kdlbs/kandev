"use client";

import { useId, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { Button } from "@kandev/ui/button";
import { Popover, PopoverAnchor, PopoverContent, PopoverTitle } from "@kandev/ui/popover";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { AgentUpdateStatus } from "@/lib/api";
import type { AgentDiscovery, AntigravityRuntimeVariant, RuntimeUpdate } from "@/lib/types/http";
import { presentAgentRuntimeIdentity } from "@/lib/agent-runtime-identity";
import { presentHostCLIVersion } from "@/lib/agent-host-cli";
import { AntigravityRuntimeLabel } from "./antigravity-runtime-label";

type AgentRuntimeInfoProps = {
  agent: AgentDiscovery;
  displayName: string;
  runtime?: RuntimeUpdate;
  status?: AgentUpdateStatus;
  runtimeVariant?: AntigravityRuntimeVariant;
};

type AgentRuntimeSurfaceProps = AgentRuntimeInfoProps & {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The menu button the desktop popover is positioned against. */
  anchorRef: RefObject<HTMLElement | null>;
  /** Hands focus back to the menu button once the surface closes. */
  onCloseAutoFocus: (event: Event) => void;
};

/**
 * The runtime details surface: a popover on desktop, a drawer on touch. It has
 * no trigger of its own; the agent menu opens it.
 */
export function AgentRuntimeInfo({
  open,
  onOpenChange,
  anchorRef,
  onCloseAutoFocus,
  ...props
}: AgentRuntimeSurfaceProps) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const titleId = useId();
  const title = t("agents:runtimeDetailsForAgent", { name: props.displayName });
  const surfaceTestId = `agent-runtime-details-${props.agent.name}`;
  const details = <AgentRuntimeSummary {...props} />;

  if (isMobile || !isFinePointer) {
    return (
      <Drawer open={open} onOpenChange={onOpenChange} autoFocus>
        <DrawerContent
          aria-describedby={undefined}
          className="data-[vaul-drawer-direction=bottom]:max-h-[85dvh]"
          data-testid={surfaceTestId}
          onCloseAutoFocus={onCloseAutoFocus}
        >
          <DrawerHeader className="shrink-0 border-b border-border group-data-[vaul-drawer-direction=bottom]/drawer-content:text-left">
            <DrawerTitle>{title}</DrawerTitle>
          </DrawerHeader>
          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">{details}</div>
          <DrawerFooter className="shrink-0 pb-[max(1rem,env(safe-area-inset-bottom))]">
            <DrawerClose asChild>
              <Button variant="outline">{t("common:close")}</Button>
            </DrawerClose>
          </DrawerFooter>
        </DrawerContent>
      </Drawer>
    );
  }

  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverAnchor
        virtualRef={anchorRef as RefObject<{ getBoundingClientRect: () => DOMRect }>}
      />
      <PopoverContent
        align="end"
        collisionPadding={12}
        aria-labelledby={titleId}
        className="max-h-[var(--radix-popover-content-available-height)] w-80 max-w-[var(--radix-popover-content-available-width)] gap-0 overflow-y-auto overscroll-contain p-0"
        data-testid={surfaceTestId}
        onCloseAutoFocus={onCloseAutoFocus}
      >
        <PopoverTitle id={titleId} className="border-b border-border px-4 py-2.5 wrap-anywhere">
          {title}
        </PopoverTitle>
        {details}
      </PopoverContent>
    </Popover>
  );
}

function AgentRuntimeSummary({ agent, runtime, status, runtimeVariant }: AgentRuntimeInfoProps) {
  const { t } = useTranslation();
  const identity = presentAgentRuntimeIdentity(agent.name, runtime, status);
  const labels = {
    managed: t("agents:runtimeManaged"),
    native: t("agents:sessionRuntimeNative"),
    harness: t("agents:sessionRuntimeHarness"),
    custom: t("agents:sessionRuntimeCustom"),
    unknown: t("agents:sessionRuntimeUnknown"),
  };
  const managedBridge = identity.kind === "managed" && agent.name === "codex-acp";
  const version =
    identity.kind === "managed"
      ? identity.version || t("agents:sessionRuntimeVersionUnknown")
      : undefined;
  return (
    <div className="min-w-0 space-y-3 px-4 py-3 text-xs">
      <section className="space-y-1" data-testid={`session-runtime-${agent.name}`}>
        <h3 className="font-medium text-muted-foreground">
          {t("agents:sessionRuntimeNewSessions")}
        </h3>
        {managedBridge && (
          <p className="text-sm font-semibold">
            {t("agents:sessionRuntimeAcpBridgeVersion", { version })}
          </p>
        )}
        <p className={managedBridge ? "text-muted-foreground" : "text-sm font-semibold"}>
          {labels[identity.kind]}
        </p>
        {identity.kind === "managed" && (
          <p
            className="font-mono text-muted-foreground wrap-anywhere"
            data-testid={`session-runtime-package-${agent.name}`}
          >
            {managedBridge
              ? identity.package
              : t("agents:sessionRuntimePackage", { package: identity.package, version })}
          </p>
        )}
        {agent.name === "antigravity-acp" && <AntigravityRuntimeLabel variant={runtimeVariant} />}
      </section>
      <section className="space-y-1" data-testid={`agent-mcp-${agent.name}`}>
        <h3 className="font-medium text-muted-foreground">{t("agents:runtimeMcpLabel")}</h3>
        <p>
          {agent.supports_mcp ? t("agents:runtimeMcpSupported") : t("agents:runtimeMcpUnsupported")}
        </p>
      </section>
      <AgentCLIDiagnostics agent={agent} />
    </div>
  );
}

function AgentCLIDiagnostics({ agent }: { agent: AgentDiscovery }) {
  const { t } = useTranslation();
  const version = presentHostCLIVersion(agent);
  if (!agent.matched_path && !version) return null;
  return (
    <section
      className="space-y-1 border-t border-border pt-3"
      data-testid={`agent-diagnostics-${agent.name}`}
    >
      <h3 className="font-medium text-muted-foreground">{t("agents:runtimeDiagnostics")}</h3>
      <div className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1">
        <p className="font-semibold">{t("agents:runtimeLocalCLILabel")}</p>
        {version && (
          <p className="min-w-0 wrap-anywhere" data-testid={`cli-version-${agent.name}`}>
            {version.kind === "known"
              ? version.version
              : t("agents:runtimeLocalCLIVersionUnknown", {
                  reason: version.reason,
                })}
          </p>
        )}
      </div>
      {agent.matched_path && (
        <p className="font-mono text-muted-foreground wrap-anywhere">{agent.matched_path}</p>
      )}
    </section>
  );
}
