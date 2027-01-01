"use client";

import { createPortal } from "react-dom";
import { TokenUsageDisplay } from "./token-usage-display";
import {
  useCallback,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import {
  IconAlertTriangle,
  IconAt,
  IconCheck,
  IconDots,
  IconFileTextSpark,
  IconPlugConnected,
  IconRocket,
  IconPlus,
  IconSparkles,
  IconX,
} from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { MobilePickerSheet } from "../mobile/mobile-picker-sheet";
import type { MobileToolbarProps } from "./chat-input-toolbar-mobile";
import { ContextPopover } from "./context-popover";
import { ResetContextButton } from "./reset-context-button";
import { McpProgressMarker } from "./mcp-explorer/mcp-composer-progress";
import { ChatInputPluginActions } from "./chat-input-plugin-actions";
import { PluginActionRowsContext } from "@/components/plugins/plugin-action-surface";
import { McpServerExplorer } from "./mcp-explorer/mcp-server-explorer";
import { McpPolicyBadge } from "./mcp-explorer/mcp-policy-notice";
import {
  buildMcpExplorerServers,
  mcpPolicyExclusions,
} from "./mcp-explorer/mcp-explorer-view-model";
import {
  mcpSelectionMarker,
  mcpSelectionStateLabelKey,
} from "./mcp-explorer/mcp-selection-presentation";

const row = "min-h-11 h-auto w-full justify-start gap-3 whitespace-normal py-2 text-left text-sm";

function PlanCommands({ toolbar, close }: { toolbar: MobileToolbarProps; close: () => void }) {
  const { t } = useTranslation();
  const { onImplementPlan, planActionDisabledReason: disabledReason } = toolbar;
  if (!toolbar.planModeEnabled || toolbar.isAgentBusy || !onImplementPlan) return null;
  return (
    <>
      {[false, true].map((fresh) => (
        <Button
          key={String(fresh)}
          type="button"
          variant="ghost"
          className={row}
          disabled={Boolean(disabledReason)}
          onClick={() => {
            close();
            onImplementPlan(fresh);
          }}
        >
          {fresh ? <IconPlus /> : <IconRocket />}
          {fresh ? t("task:implementInFreshAgent") : t("task:implement")}
        </Button>
      ))}
      {disabledReason && <p className="px-3 text-xs text-muted-foreground">{disabledReason}</p>}
    </>
  );
}

function PhonePluginActions({ toolbar }: { toolbar: MobileToolbarProps }) {
  return (
    <ChatInputPluginActions
      sessionId={toolbar.sessionId}
      taskId={toolbar.taskId}
      taskTitle={toolbar.taskTitle}
      surface={toolbar.composerSurface ?? (toolbar.taskId ? "task-chat" : "quick-chat")}
      presentation="mobile"
      disabled={toolbar.isDisabled}
      submittable={!toolbar.isDisabled && toolbar.hasContent}
      disabledReason={toolbar.submitDisabledReason}
      composer={toolbar.composerCapability}
    />
  );
}

type PhoneToolsProps = MobileToolbarProps & {
  compactUsage: boolean;
  renderMode?: (close: () => void) => ReactNode;
};

function PlanTools({ toolbar, close }: { toolbar: MobileToolbarProps; close: () => void }) {
  const { t } = useTranslation();
  return (
    <>
      {!toolbar.hidePlanMode && (
        <Button
          variant="ghost"
          type="button"
          className={row}
          data-testid="plan-mode-toggle-button"
          data-plan-available={toolbar.planModeAvailable}
          data-plan-enabled={toolbar.planModeEnabled}
          aria-pressed={toolbar.planModeEnabled}
          onClick={() => {
            toolbar.onPlanModeChange(!toolbar.planModeEnabled);
            close();
          }}
        >
          <IconFileTextSpark />
          {toolbar.planModeAvailable ? t("task:planMode") : t("task:plan")}
          {toolbar.planModeEnabled && <IconCheck className="ml-auto" />}
        </Button>
      )}
      <PlanCommands toolbar={toolbar} close={close} />
    </>
  );
}

function PhoneMcpRow({
  toolbar,
  policyBlocked,
  close,
  launch,
}: {
  toolbar: PhoneToolsProps;
  policyBlocked: boolean;
  close: () => void;
  launch: () => void;
}) {
  const { t } = useTranslation();
  const state = toolbar.mcpSelection?.state;
  return (
    <Button
      type="button"
      variant="ghost"
      className={row}
      data-testid="mcp-status-trigger"
      onClick={() => {
        close();
        launch();
      }}
    >
      <IconPlugConnected />
      {t("task:mcpServers")}
      {policyBlocked && (
        <IconAlertTriangle
          data-testid="mcp-policy-row-warning"
          className="shrink-0 text-amber-600 dark:text-amber-400"
          aria-label={t("task:mcpPolicyHint")}
          role="img"
        />
      )}
      {state && <span className="ml-auto text-xs">{t(mcpSelectionStateLabelKey(state))}</span>}
    </Button>
  );
}

function ToolRows({
  policyBlocked,
  pluginHost,
  toolbar,
  close,
  resetPending,
  setResetPending,
  launch,
}: {
  policyBlocked: boolean;
  pluginHost: HTMLDivElement;
  toolbar: PhoneToolsProps;
  close: () => void;
  resetPending: boolean;
  setResetPending: (pending: boolean) => void;
  launch: () => void;
}) {
  const { t } = useTranslation();
  const mountPlugins = useCallback(
    (target: HTMLDivElement | null) => {
      if (!target) return;
      target.appendChild(pluginHost);
      return () => pluginHost.remove();
    },
    [pluginHost],
  );
  return (
    <>
      <PlanTools toolbar={toolbar} close={close} />
      {toolbar.renderMode?.(close)}
      <div ref={mountPlugins} />
      {toolbar.compactUsage && (
        <TokenUsageDisplay
          sessionId={toolbar.sessionId}
          detailActive={false}
          variant="row"
          className={row + " px-3"}
        />
      )}
      <Button
        type="button"
        variant="ghost"
        className={row}
        data-testid="chat-context-button"
        onClick={() => toolbar.onContextPopoverOpenChange(true)}
      >
        <IconAt />
        {t("task:sessionContext")}
        {toolbar.contextCount > 0 && <span className="ml-auto">{toolbar.contextCount}</span>}
      </Button>
      <PhoneMcpRow toolbar={toolbar} policyBlocked={policyBlocked} close={close} launch={launch} />
      {!toolbar.isAgentBusy && (
        <>
          <Button
            type="button"
            variant="ghost"
            className={row}
            data-testid="enhance-prompt-button"
            disabled={
              !toolbar.isUtilityConfigured || toolbar.isEnhancingPrompt || !toolbar.onEnhancePrompt
            }
            onClick={() => {
              close();
              toolbar.onEnhancePrompt?.();
            }}
          >
            <IconSparkles />
            {t("common:enhancePromptWithAi")}
          </Button>
          {toolbar.sessionId && (
            <div className="mt-1 border-t pt-1">
              <ResetContextButton
                resetPending={resetPending}
                onResetPendingChange={setResetPending}
                sessionId={toolbar.sessionId}
                showLabel
                presentation="mobile"
              />
            </div>
          )}
        </>
      )}
    </>
  );
}

function MoreIcon({ toolbar: props, usageId }: { toolbar: PhoneToolsProps; usageId: string }) {
  const { t } = useTranslation();
  const marker = mcpSelectionMarker(props.mcpSelection?.state);
  return (
    <>
      {props.compactUsage && (
        <span id={usageId} className="contents">
          <TokenUsageDisplay
            sessionId={props.sessionId}
            detailActive={props.detailActive}
            variant="indicator"
          />
        </span>
      )}
      <IconDots />
      {props.mcpSelection?.state && (
        <span className="sr-only" role="status">
          {t(mcpSelectionStateLabelKey(props.mcpSelection.state))}
        </span>
      )}
      <McpProgressMarker>
        {(props.contextCount > 0 || props.planModeEnabled || marker) && (
          <span
            data-testid={marker ? "mcp-selection-marker" : undefined}
            data-state={marker}
            className="absolute right-0 top-0 rounded-full bg-primary px-1 text-[10px] text-primary-foreground"
          >
            {marker ? "!" : props.contextCount || <IconFileTextSpark className="size-3" />}
          </span>
        )}
      </McpProgressMarker>
    </>
  );
}

function usePhonePlugins(capability: MobileToolbarProps["composerCapability"], context: boolean) {
  // The sheet unmounts on dismissal. A session-owned portal keeps active tools alive.
  const [pluginHost] = useState(() => {
    const host = document.createElement("div");
    host.className = "flex flex-col items-stretch";
    return host;
  });
  const [open, setOpen] = useState(false);
  const restoreEditor = useRef(false);
  // Plugins can retain the capability while Session context owns focus.
  const contextOpen = useRef(context);
  useLayoutEffect(() => {
    contextOpen.current = context;
    if (context) restoreEditor.current = false;
  }, [context]);
  const composer = useMemo(
    () =>
      capability && {
        ...capability,
        focus: () => {
          if (contextOpen.current) return { status: "unavailable" as const };
          const result = capability.focus();
          if (result.status === "focused") {
            restoreEditor.current = true;
            setOpen(false);
          }
          return result;
        },
      },
    [capability],
  );
  return { pluginHost, composer, open, setOpen, restoreEditor };
}

function CloseToolsButton({ close }: { close: () => void }) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      size="icon"
      variant="ghost"
      className="min-h-11 min-w-11"
      aria-label={t("common:close")}
      onClick={close}
    >
      <IconX />
    </Button>
  );
}

export function PhoneComposerTools(props: PhoneToolsProps) {
  const usageId = useId();
  const policyId = useId();
  const exclusions = mcpPolicyExclusions(props.mcpAttachmentHistory);
  const { pluginHost, composer, open, setOpen, restoreEditor } = usePhonePlugins(
    props.composerCapability,
    props.contextPopoverOpen,
  );
  const { t } = useTranslation();
  const [resetPending, setResetPending] = useState(false);
  const ref = useRef<HTMLButtonElement>(null);
  const context = props.contextPopoverOpen;
  const title = t("task:moreActions");
  function close() {
    setOpen(false);
    if (context) props.onContextPopoverOpenChange(false);
  }
  return (
    <>
      {createPortal(
        <PluginActionRowsContext.Provider value>
          <PhonePluginActions toolbar={{ ...props, composerCapability: composer }} />
        </PluginActionRowsContext.Provider>,
        pluginHost,
      )}
      <McpServerExplorer
        trigger={null}
        exclusions={exclusions}
        servers={buildMcpExplorerServers(props.mcpServers, props.mcpAttachmentHistory)}
        selection={props.mcpSelection}
        phoneLauncher={(launch, exploring) => (
          <>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              ref={ref}
              data-testid="phone-composer-more"
              aria-label={title}
              aria-describedby={
                [props.compactUsage && usageId, exclusions.length > 0 && policyId]
                  .filter(Boolean)
                  .join(" ") || undefined
              }
              aria-expanded={open || context}
              aria-haspopup="dialog"
              className="relative min-h-11 min-w-11"
              onClick={() => {
                restoreEditor.current = false;
                setOpen(true);
              }}
            >
              <McpPolicyBadge id={policyId} active={exclusions.length > 0} />
              <MoreIcon toolbar={props} usageId={usageId} />
            </Button>
            <MobilePickerSheet
              compactShort
              bodyClassName="overscroll-contain"
              confirmationHost
              open={open || context}
              onOpenChange={(next) => {
                if (!next) close();
              }}
              title={context ? t("task:sessionContext") : title}
              onCloseAutoFocus={(e) => {
                e.preventDefault();
                if (restoreEditor.current) props.composerCapability?.focus();
                else if (!exploring) ref.current?.focus({ preventScroll: true });
              }}
              headerAction={<CloseToolsButton close={close} />}
            >
              {context ? (
                <ContextPopover
                  open
                  onOpenChange={props.onContextPopoverOpenChange}
                  trigger={null}
                  sessionId={props.sessionId}
                  planContextEnabled={props.planContextEnabled}
                  contextFiles={props.contextFiles}
                  onToggleFile={props.onToggleFile}
                />
              ) : (
                <ToolRows
                  policyBlocked={exclusions.length > 0}
                  pluginHost={pluginHost}
                  resetPending={resetPending}
                  setResetPending={setResetPending}
                  toolbar={props}
                  close={close}
                  launch={launch}
                />
              )}
            </MobilePickerSheet>
          </>
        )}
        phoneFocusRef={ref}
      />
    </>
  );
}
