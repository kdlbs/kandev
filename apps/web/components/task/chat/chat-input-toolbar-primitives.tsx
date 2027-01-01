"use client";

import { useCallback } from "react";
import {
  IconArrowUp,
  IconFileTextSpark,
  IconPaperclip,
  IconPlayerStopFilled,
  IconPlayerPauseFilled,
} from "@tabler/icons-react";

import { GridSpinner } from "@/components/grid-spinner";
import { KeyboardShortcutTooltip } from "@/components/keyboard-shortcut-tooltip";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { Button } from "@kandev/ui/button";
import { SurfaceAction } from "@/components/actions/surface-action";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { getShortcut } from "@/lib/keyboard/shortcut-overrides";
import { SHORTCUTS } from "@/lib/keyboard/constants";
import { formatShortcut } from "@/lib/keyboard/utils";
import { cn } from "@/lib/utils";
import { ChatSubmitPluginDecoration } from "./chat-submit-plugin-decoration";
import type { PluginPresentation } from "@/lib/plugins/types";
import { useTranslation } from "react-i18next";
import { t } from "@/lib/i18n";
import { useComposerActivity } from "./composer-disclosure";
import { SendOptionsMenu, useSendOptionsMenu, type SendNowOption } from "./send-options-menu";

type SubmitButtonProps = {
  standardPhone?: boolean;
  isAgentBusy: boolean;
  canCancelAgent?: boolean;
  sessionId: string | null;
  /** Task context for the `chat-submit-decoration` plugin slot. */
  taskId: string | null;
  taskTitle?: string;
  hasContent: boolean;
  isDisabled: boolean;
  submitDisabledReason?: string;
  /** Keeps a disabled send control activatable so it can explain the refusal. */
  onRefusedSubmit?: () => void;
  isSending: boolean;
  planModeEnabled: boolean;
  onCancel: () => void | Promise<void>;
  onSubmit: () => void;
  /** Adds the menu that can also replace the running turn. */
  sendNow?: SendNowOption;
  submitShortcut: (typeof SHORTCUTS)[keyof typeof SHORTCUTS];
  presentation?: PluginPresentation;
};

type SendSubmitButtonProps = Pick<
  SubmitButtonProps,
  | "isAgentBusy"
  | "sessionId"
  | "taskId"
  | "taskTitle"
  | "presentation"
  | "isDisabled"
  | "isSending"
  | "planModeEnabled"
  | "onSubmit"
  | "sendNow"
  | "onRefusedSubmit"
  | "submitShortcut"
> & {
  tooltipDescription?: string;
};

function submitTooltipDescription(
  isAgentBusy: boolean,
  planModeEnabled: boolean,
  submitDisabledReason?: string,
) {
  if (submitDisabledReason) return submitDisabledReason;
  if (isAgentBusy) return t("task:submitTooltipQueueMessage");
  if (planModeEnabled) return t("task:submitTooltipRequestPlanChanges");
  return undefined;
}

function mobileSubmitName(
  presentation: PluginPresentation,
  isAgentBusy: boolean,
  planModeEnabled: boolean,
) {
  if (presentation !== "mobile") return undefined;
  return submitTooltipDescription(isAgentBusy, planModeEnabled) ?? t("task:send");
}

/** A refused send stays dimmed but activatable so it can say why. */
function submitControlProps(
  isDisabled: boolean,
  name: string | undefined,
  onSubmit: () => void,
  onRefusedSubmit?: () => void,
) {
  if (isDisabled && onRefusedSubmit) {
    // Focusable while refused, so it needs a name on desktop too.
    return {
      "aria-disabled": true,
      "aria-label": name ?? t("task:send"),
      onClick: onRefusedSubmit,
    };
  }
  return { disabled: isDisabled, "aria-label": name, onClick: onSubmit };
}

function SubmitIcon({
  isSending,
  planModeEnabled,
}: Pick<SubmitButtonProps, "isSending" | "planModeEnabled">) {
  if (isSending) return <GridSpinner className="text-primary-foreground" />;
  if (planModeEnabled) return <IconFileTextSpark className="h-4 w-4" />;
  return <IconArrowUp className="h-4 w-4" />;
}

function SendSubmitButton({
  isAgentBusy,
  sessionId,
  taskId,
  taskTitle,
  isDisabled,
  isSending,
  planModeEnabled,
  onSubmit,
  sendNow,
  onRefusedSubmit,
  submitShortcut,
  presentation = "desktop",
  tooltipDescription,
}: SendSubmitButtonProps) {
  const { t } = useTranslation();
  const name = mobileSubmitName(presentation, isAgentBusy, planModeEnabled);
  const menu = useSendOptionsMenu(Boolean(sendNow) && !isDisabled);
  const { onClick, ...control } = submitControlProps(isDisabled, name, onSubmit, onRefusedSubmit);
  return (
    <KeyboardShortcutTooltip
      shortcut={submitShortcut}
      description={tooltipDescription}
      enabled={presentation !== "mobile" && (!isDisabled || !!tooltipDescription)}
      suppressed={menu.replacesTooltip}
    >
      <span
        className="relative inline-flex"
        tabIndex={isDisabled && !!tooltipDescription ? 0 : undefined}
        aria-label={isDisabled ? (tooltipDescription ?? t("task:submitUnavailable")) : undefined}
      >
        <Button
          type="button"
          variant="default"
          size="icon"
          className={cn(
            presentation === "mobile"
              ? "phone-action min-h-11 min-w-11 rounded-full cursor-pointer"
              : "h-7 w-7 rounded-full cursor-pointer",
            planModeEnabled && "bg-violet-600 hover:bg-violet-500",
            "aria-disabled:cursor-not-allowed aria-disabled:opacity-45",
          )}
          {...control}
          {...menu.triggerProps}
          onClick={() => {
            if (!menu.consumePendingClick()) onClick();
          }}
          onMouseDown={(e) => e.preventDefault()}
          data-testid="submit-message-button"
        >
          <SubmitIcon isSending={isSending} planModeEnabled={planModeEnabled} />
        </Button>
        <ChatSubmitPluginDecoration
          sessionId={sessionId}
          taskId={taskId}
          taskTitle={taskTitle}
          presentation={presentation}
          isSending={isSending}
          isAgentBusy={isAgentBusy}
          isDisabled={isDisabled}
          planModeEnabled={planModeEnabled}
        />
        {sendNow && (
          <SendOptionsMenu
            menu={menu}
            sendNow={sendNow}
            submitShortcut={submitShortcut}
            onSubmit={onSubmit}
          />
        )}
      </span>
    </KeyboardShortcutTooltip>
  );
}

export function SubmitButton({
  standardPhone,
  isAgentBusy,
  canCancelAgent = false,
  sessionId,
  taskId,
  taskTitle,
  hasContent,
  isDisabled,
  submitDisabledReason,
  isSending,
  planModeEnabled,
  onCancel,
  onSubmit,
  sendNow,
  onRefusedSubmit,
  submitShortcut,
  presentation = "desktop",
}: SubmitButtonProps) {
  const { t } = useTranslation();
  const StopIcon = standardPhone ? IconPlayerStopFilled : IconPlayerPauseFilled;
  const showSendButton = !isAgentBusy || hasContent;
  const storeApi = useAppStoreApi();
  const isCancelling = useAppStore((state) => {
    if (!sessionId) return false;
    return (
      state.taskSessions.items[sessionId]?.cancellation_pending === true ||
      state.chatInput.cancellingBySessionId[sessionId] === true
    );
  });
  useComposerActivity({ busy: isCancelling });
  const tooltipDescription = submitTooltipDescription(
    isAgentBusy,
    planModeEnabled,
    submitDisabledReason,
  );
  const handleCancelClick = useCallback(async () => {
    if (!sessionId) return;
    if (storeApi.getState().chatInput.cancellingBySessionId[sessionId]) return;
    storeApi.getState().setCancelTurnPending(sessionId, true);
    try {
      await onCancel();
    } catch (error) {
      console.error("Failed to cancel agent turn:", error);
    } finally {
      storeApi.getState().setCancelTurnPending(sessionId, false);
    }
  }, [onCancel, sessionId, storeApi]);

  return (
    <div className={cn("flex items-center", !standardPhone && "gap-1")}>
      {canCancelAgent && (
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              type="button"
              variant="secondary"
              size="icon"
              className={cn(
                presentation === "mobile" ? "phone-action min-h-11 min-w-11" : "h-7 w-7",
                "rounded-full cursor-pointer bg-destructive/10 text-destructive hover:bg-destructive/20 disabled:cursor-not-allowed disabled:opacity-70",
              )}
              onClick={handleCancelClick}
              disabled={isCancelling}
              aria-label={t("task:cancelAgent")}
              data-testid="cancel-agent-button"
            >
              {isCancelling ? (
                <GridSpinner className="text-destructive" ariaLabel={t("task:cancelling")} />
              ) : (
                <StopIcon className="h-3.5 w-3.5" />
              )}
            </Button>
          </TooltipTrigger>
          <TooltipContent>
            {isCancelling ? t("task:cancelling") : t("task:cancelAgent")}
          </TooltipContent>
        </Tooltip>
      )}
      {showSendButton && (
        <SendSubmitButton
          isAgentBusy={isAgentBusy}
          sessionId={sessionId}
          taskId={taskId}
          taskTitle={taskTitle}
          isDisabled={isDisabled}
          isSending={isSending}
          planModeEnabled={planModeEnabled}
          onSubmit={onSubmit}
          sendNow={sendNow}
          onRefusedSubmit={onRefusedSubmit}
          submitShortcut={submitShortcut}
          presentation={presentation}
          tooltipDescription={tooltipDescription}
        />
      )}
    </div>
  );
}

export function PlanToggleButton({
  planModeEnabled,
  planModeAvailable,
  onPlanModeChange,
  presentation = "desktop",
}: {
  planModeEnabled: boolean;
  planModeAvailable: boolean;
  onPlanModeChange: (enabled: boolean) => void;
  presentation?: "desktop" | "mobile";
}) {
  const { t } = useTranslation();
  const keyboardShortcuts = useAppStore((s) => s.userSettings.keyboardShortcuts);
  const shortcut = formatShortcut(getShortcut("TOGGLE_PLAN_MODE", keyboardShortcuts));
  const tooltip = planModeAvailable
    ? t("task:planModeToggleTooltip", { shortcut })
    : t("task:planLayoutToggleTooltip", { shortcut });

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          data-testid="plan-mode-toggle-button"
          data-plan-available={planModeAvailable}
          data-plan-enabled={planModeEnabled}
          className={cn(
            presentation === "mobile"
              ? "min-h-11 min-w-11 gap-1.5 px-2 hover:bg-muted/40 cursor-pointer"
              : "h-7 gap-1.5 px-2 hover:bg-muted/40 cursor-pointer",
            planModeEnabled && planModeAvailable && "bg-violet-500/15 text-violet-400",
          )}
          onClick={() => onPlanModeChange(!planModeEnabled)}
        >
          <IconFileTextSpark className="h-4 w-4" />
        </Button>
      </TooltipTrigger>
      <TooltipContent className="max-w-xs">{tooltip}</TooltipContent>
    </Tooltip>
  );
}

export function AttachFilesButton({
  onClick,
  presentation = "desktop",
}: {
  onClick: () => void;
  presentation?: "desktop" | "mobile";
}) {
  const { t } = useTranslation();
  const label = t("task:attachFiles");
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <SurfaceAction
          surface="composer"
          presentation={presentation}
          label={label}
          icon={<IconPaperclip />}
          onClick={onClick}
          data-testid="chat-attachments-button"
        />
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}
