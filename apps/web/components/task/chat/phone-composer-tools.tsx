"use client";

import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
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
import { McpServerExplorer } from "./mcp-explorer/mcp-server-explorer";
import { buildMcpExplorerServers } from "./mcp-explorer/mcp-explorer-view-model";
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

function KeyboardDockedPluginActions({ toolbar }: { toolbar: MobileToolbarProps }) {
  if (!toolbar.keyboardDocked || toolbar.hideAgentControls) return null;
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

function ToolRows({
  toolbar,
  close,
  resetPending,
  setResetPending,
  launch,
}: {
  toolbar: MobileToolbarProps;
  close: () => void;
  resetPending: boolean;
  setResetPending: (pending: boolean) => void;
  launch: () => void;
}) {
  const { t } = useTranslation();
  const state = toolbar.mcpSelection?.state;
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
      <KeyboardDockedPluginActions toolbar={toolbar} />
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
        {state && <span className="ml-auto text-xs">{t(mcpSelectionStateLabelKey(state))}</span>}
      </Button>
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

export function PhoneComposerTools(props: MobileToolbarProps) {
  const { t } = useTranslation();
  const [resetPending, setResetPending] = useState(false);
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLButtonElement>(null);
  const marker = mcpSelectionMarker(props.mcpSelection?.state);
  const context = props.contextPopoverOpen;
  const title = t("task:moreActions");
  function close() {
    setOpen(false);
    if (context) props.onContextPopoverOpenChange(false);
  }
  return (
    <McpServerExplorer
      trigger={null}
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
            aria-expanded={open || context}
            aria-haspopup="dialog"
            className="relative min-h-11 min-w-11"
            onClick={() => setOpen(true)}
          >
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
          </Button>
          <MobilePickerSheet
            confirmationHost
            open={open || context}
            onOpenChange={(next) => {
              if (!next) close();
            }}
            title={context ? t("task:sessionContext") : title}
            onCloseAutoFocus={(e) => {
              e.preventDefault();
              if (!exploring) ref.current?.focus({ preventScroll: true });
            }}
            headerAction={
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
            }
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
  );
}
