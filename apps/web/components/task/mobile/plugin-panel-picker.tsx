"use client";

import { useTranslation } from "react-i18next";
import { useRef, type ReactNode } from "react";
import {
  IconChevronRight,
  IconBell,
  IconKey,
  IconLayoutGrid,
  IconNetwork,
  IconRobot,
  IconShieldCheck,
  IconTerminal2,
} from "@tabler/icons-react";
import type { Canvas } from "@/lib/api/domains/canvas-api";
import { pluginPanelId } from "@/lib/state/layout-manager/plugin-panels";
import type { MobileSessionPanel } from "@/lib/state/slices/ui/types";
import { resolvePluginIcon } from "@/lib/plugins/icons";
import { pluginRegistry, usePluginRegistry } from "@/lib/plugins/registry";
import type { PluginTaskPanelContext } from "@/lib/plugins/types";
import { registrationIsVisible } from "../plugin-task-panel";
import { resolveTaskPanelTitle } from "@/lib/state/layout-manager/plugin-panels";
import { MobileTaskViewRow } from "./mobile-task-view-row";
import { MobilePickerSheet } from "./mobile-picker-sheet";
import {
  type PortForwardingVisibility,
  useOptionalPortForwardingVisibility,
} from "../port-forwarding-visibility-provider";

type PluginPanelPickerProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSelect: (panel: MobileSessionPanel) => void;
  taskCanvases?: Canvas[];
  activePanel?: MobileSessionPanel;
  activeCanvasId?: string;
  primaryViews?: ReactNode;
  otherViews?: ReactNode;
  onCloseAutoFocus?: (event: Event) => void;
  onOpenPorts?: () => void;
  onOpenCanvas?: (canvasId: string) => void;
  taskId?: string | null;
  /** Resolved phone panel context; absent until the task workspace is known. */
  pluginContext?: PluginTaskPanelContext | null;
  /** Built-in Background Work entry, available without any plugin panels. */
  backgroundWorkAvailable?: boolean;
  /** Built-in Agents entry, available for a managed session. */
  agentsAvailable?: boolean;
  /** Built-in Subscriptions entry, available for any task. */
  subscriptionsAvailable?: boolean;
  /** Built-in Environment entry, available for any task session. */
  environmentAvailable?: boolean;
  /** Environment setup task panel. */
  environmentSetupAvailable?: boolean;
};

/** Scrollable phone picker for task views and tools. */
// eslint-disable-next-line max-lines-per-function -- picker keeps all task view rows in one scroll surface.
export function PluginPanelPicker({
  open,
  onOpenChange,
  onSelect,
  taskCanvases = [],
  onOpenCanvas,
  taskId = null,
  pluginContext = null,
  backgroundWorkAvailable = false,
  agentsAvailable = false,
  subscriptionsAvailable = false,
  environmentAvailable = false,
  environmentSetupAvailable = false,
  activePanel,
  activeCanvasId,
  primaryViews,
  otherViews,
  onCloseAutoFocus,
  onOpenPorts,
}: PluginPanelPickerProps) {
  const { t } = useTranslation();
  const portForwarding = useOptionalPortForwardingVisibility();
  const openingPorts = useRef(false);
  return (
    <MobilePickerSheet
      open={open}
      onOpenChange={onOpenChange}
      title={t("sidebar:taskViews")}
      contentTestId="mobile-task-views-sheet"
      onCloseAutoFocus={(event) => {
        if (openingPorts.current) event.preventDefault();
        else onCloseAutoFocus?.(event);
        openingPorts.current = false;
      }}
    >
      <div className="space-y-1" data-testid="mobile-plugin-panel-options">
        {primaryViews}
        <CanvasViewRows
          canvases={taskCanvases}
          activeCanvasId={activeCanvasId}
          onSelect={(id) => {
            if (id !== activeCanvasId) onOpenCanvas?.(id);
            onOpenChange(false);
          }}
        />
        {otherViews}
        <BuiltInPanelRows
          activePanel={activePanel}
          onSelect={(panel) => {
            onSelect(panel);
            onOpenChange(false);
          }}
          backgroundWorkAvailable={backgroundWorkAvailable}
          agentsAvailable={agentsAvailable}
          subscriptionsAvailable={subscriptionsAvailable}
          environmentAvailable={environmentAvailable}
          environmentSetupAvailable={environmentSetupAvailable}
        />
        {taskId && portForwarding && (
          <PortForwardingPickerAction
            visibility={portForwarding}
            onSelect={() => {
              openingPorts.current = true;
              onOpenChange(false);
              portForwarding.setDialogOpen(true);
            }}
          />
        )}
        {onOpenPorts && (
          <MobileTaskViewRow
            label={t("task:portForwarding")}
            icon={<IconNetwork className="size-5" />}
            testId="mobile-port-forwarding-open"
            onSelect={() => {
              onOpenChange(false);
              onOpenPorts();
            }}
          />
        )}
        <MobilePluginRows
          pluginContext={pluginContext}
          activePanel={activePanel}
          onSelect={(panel) => {
            onSelect(panel);
            onOpenChange(false);
          }}
        />
      </div>
    </MobilePickerSheet>
  );
}

function BuiltInPanelRows({
  activePanel,
  onSelect,
  backgroundWorkAvailable,
  agentsAvailable,
  subscriptionsAvailable,
  environmentAvailable,
  environmentSetupAvailable,
}: {
  activePanel?: MobileSessionPanel;
  onSelect: (panel: MobileSessionPanel) => void;
  backgroundWorkAvailable: boolean;
  agentsAvailable: boolean;
  subscriptionsAvailable: boolean;
  environmentAvailable: boolean;
  environmentSetupAvailable: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      {backgroundWorkAvailable && (
        <MobileTaskViewRow
          label={t("task:panelBackgroundWork")}
          icon={<IconTerminal2 className="size-5" />}
          current={activePanel === "background-work"}
          testId="mobile-background-work-open"
          onSelect={() => onSelect("background-work")}
        />
      )}
      {agentsAvailable && (
        <MobileTaskViewRow
          label={t("common:agents")}
          icon={<IconRobot className="size-5" />}
          current={activePanel === "agents"}
          testId="mobile-agents-open"
          onSelect={() => onSelect("agents")}
        />
      )}
      {subscriptionsAvailable && (
        <MobileTaskViewRow
          label={t("task:subscriptions.title")}
          icon={<IconBell className="size-5" />}
          current={activePanel === "subscriptions"}
          testId="mobile-subscriptions-open"
          onSelect={() => onSelect("subscriptions")}
        />
      )}
      {environmentAvailable && (
        <MobileTaskViewRow
          label={t("task:environmentPanel")}
          icon={<IconKey className="size-5" />}
          current={activePanel === "environment"}
          testId="mobile-environment-open"
          onSelect={() => onSelect("environment")}
        />
      )}
      {environmentSetupAvailable && (
        <MobileTaskViewRow
          label={t("task:panelEnvironmentSetup")}
          icon={<IconShieldCheck className="size-5" />}
          current={activePanel === "environment-setup"}
          testId="mobile-environment-setup-open"
          onSelect={() => onSelect("environment-setup")}
        />
      )}
    </>
  );
}

function MobilePluginRows({
  pluginContext,
  activePanel,
  onSelect,
}: {
  pluginContext: PluginTaskPanelContext | null;
  activePanel?: MobileSessionPanel;
  onSelect: (panel: MobileSessionPanel) => void;
}) {
  usePluginRegistry();
  const registrations = pluginContext
    ? pluginRegistry
        .getTaskPanels()
        .filter((registration) => registration.mobileEnabled)
        .filter((registration) => registrationIsVisible(registration, pluginContext))
    : [];

  return registrations.map((registration) => {
    const panelId = pluginPanelId(registration.pluginId, registration.id);
    const Icon = resolvePluginIcon(registration.icon);
    return (
      <MobileTaskViewRow
        key={panelId}
        label={resolveTaskPanelTitle(registration)}
        icon={<Icon className="size-5" />}
        current={activePanel === panelId}
        testId={`mobile-plugin-panel-option-${registration.pluginId}-${registration.id}`}
        onSelect={() => onSelect(panelId as MobileSessionPanel)}
      />
    );
  });
}

function CanvasViewRows({
  canvases,
  activeCanvasId,
  onSelect,
}: {
  canvases: Canvas[];
  activeCanvasId?: string;
  onSelect: (id: string) => void;
}) {
  const { t } = useTranslation();
  if (canvases.length === 0) return null;
  return (
    <>
      <h3 className="px-3 py-2 text-xs font-medium text-muted-foreground">
        {t("canvases:canvases")}
      </h3>
      {canvases.map((canvas) => (
        <MobileTaskViewRow
          key={canvas.id}
          label={canvas.title}
          icon={<IconLayoutGrid className="size-5" />}
          current={activeCanvasId === canvas.id}
          testId={`mobile-canvas-option-${canvas.id}`}
          onSelect={() => onSelect(canvas.id)}
        />
      ))}
    </>
  );
}

function PortForwardingPickerAction({
  visibility,
  onSelect,
}: {
  visibility: PortForwardingVisibility;
  onSelect: () => void;
}) {
  const { t } = useTranslation();
  const disabled = !visibility.canToggle || visibility.isUpdating;
  return (
    <>
      <h3 className="px-3 py-2 text-xs font-medium text-muted-foreground">{t("task:taskTools")}</h3>
      <button
        type="button"
        data-testid="mobile-port-forwarding-open"
        className="flex min-h-11 w-full min-w-0 cursor-pointer items-center gap-3 rounded-md px-3 py-2 text-left text-sm hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-default disabled:opacity-50"
        aria-label={t("task:portForwarding")}
        aria-describedby={disabled ? "mobile-port-forwarding-unavailable" : undefined}
        disabled={disabled}
        onClick={onSelect}
      >
        <IconNetwork className="h-5 w-5 shrink-0 text-muted-foreground" aria-hidden="true" />
        <span className="min-w-0 flex-1">{t("task:portForwarding")}</span>
        <IconChevronRight className="h-4 w-4 shrink-0" aria-hidden="true" />
      </button>
      {disabled && (
        <p
          id="mobile-port-forwarding-unavailable"
          className="px-3 pb-2 text-xs text-muted-foreground"
        >
          {visibility.isUpdating ? t("task:saving") : t("task:portForwardingUnavailable")}
        </p>
      )}
    </>
  );
}
