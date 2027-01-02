"use client";

import type { TaskSessionMCPSelection } from "@/hooks/domains/session/use-task-session-mcp-selection";

import { memo } from "react";

import { SHORTCUTS } from "@/lib/keyboard/constants";
import { DesktopChatInputToolbar } from "./chat-input-toolbar-desktop";
import { MobileChatInputToolbar } from "./chat-input-toolbar-mobile";
import { AttachFilesButton, SubmitButton } from "./chat-input-toolbar-primitives";
import { shouldUseCompactTaskChrome } from "@/hooks/use-compact-task-chrome";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { ContextFile } from "@/lib/state/context-files-store";
import type { MCPAttachmentHistory } from "@/lib/state/slices/session-runtime/types";
import type { PluginComposerCapability, PluginPresentation } from "@/lib/plugins/types";
import type { SendNowOption } from "./send-options-menu";

/**
 * Selects the toolbar row an editable composer renders.
 *
 * - `standard`: the full mode/model/context row.
 * - `minimal`: submit or cancel only.
 * - `attachments`: submit or cancel plus the shared attach control, in one row.
 */
export type ChatInputToolbarVariant = "standard" | "minimal" | "attachments";

export type ChatInputToolbarProps = {
  planModeEnabled: boolean;
  planModeAvailable?: boolean;
  mcpServers?: string[];
  mcpAttachmentHistory?: MCPAttachmentHistory;
  mcpSelection?: TaskSessionMCPSelection | null;
  onPlanModeChange: (enabled: boolean) => void;
  sessionId: string | null;
  detailActive?: boolean;
  taskId: string | null;
  taskTitle?: string;
  taskDescription: string;
  isStarting?: boolean;
  isAgentBusy: boolean;
  canCancelAgent?: boolean;
  /** Whether the input has content to send (text, comments, or context) */
  hasContent?: boolean;
  canSubmitEmpty?: boolean;
  planActionDisabledReason?: string;
  isDisabled: boolean;
  submitDisabledReason?: string;
  onRefusedSubmit?: () => void;
  isSending: boolean;
  onCancel: () => void | Promise<void>;
  onSubmit: () => void;
  /** Present while the send button can also replace the running turn. */
  sendNow?: SendNowOption;
  submitKey?: "enter" | "cmd_enter";
  contextCount?: number;
  contextPopoverOpen?: boolean;
  onContextPopoverOpenChange?: (open: boolean) => void;
  /** Whether plan is selected as context in the popover (independent of plan panel) */
  planContextEnabled?: boolean;
  contextFiles?: ContextFile[];
  onToggleFile?: (file: ContextFile) => void;
  onImplementPlan?: (fresh: boolean) => void;
  /** Callback to enhance the current prompt with AI */
  onEnhancePrompt?: () => void;
  /** Whether prompt enhancement is in progress */
  isEnhancingPrompt?: boolean;
  /** Whether utility agent is configured for AI enhancement */
  isUtilityConfigured?: boolean;
  /** Callback to open file picker for attaching files */
  onAttachFiles?: () => void;
  /** Hide the sessions dropdown (for quick chat) */
  hideSessionsDropdown?: boolean;
  /** Reduced toolbar row; `attachments` adds the attach control. Standard by default. */
  toolbarVariant?: ChatInputToolbarVariant;
  /** Hide ACP/session-specific controls while keeping Plan, attachment, and context controls */
  hideAgentControls?: boolean;
  /** Hide the plan mode toggle button (for ephemeral/quick chat sessions) */
  hidePlanMode?: boolean;
  composerCapability?: PluginComposerCapability;
  composerSurface?: "task-chat" | "quick-chat";
  keyboardDocked?: boolean;
};

function MinimalToolbar({
  isAgentBusy,
  canCancelAgent,
  sessionId,
  hasContent,
  isDisabled,
  submitDisabledReason,
  onRefusedSubmit,
  isSending,
  onCancel,
  onSubmit,
  sendNow,
  submitKey = "cmd_enter",
  onAttachFiles,
  taskId,
  taskTitle,
  presentation,
}: Pick<
  ChatInputToolbarProps,
  | "isAgentBusy"
  | "canCancelAgent"
  | "sessionId"
  | "hasContent"
  | "isDisabled"
  | "submitDisabledReason"
  | "onRefusedSubmit"
  | "isSending"
  | "onCancel"
  | "onSubmit"
  | "sendNow"
  | "submitKey"
  | "onAttachFiles"
  | "taskId"
  | "taskTitle"
> & { presentation: PluginPresentation }) {
  const submitShortcut = submitKey === "enter" ? SHORTCUTS.SUBMIT_ENTER : SHORTCUTS.SUBMIT;
  return (
    <div className="flex items-center justify-end gap-1 px-1 pt-0 pb-0.5 border-t border-border">
      {onAttachFiles && (
        <>
          <AttachFilesButton onClick={onAttachFiles} presentation={presentation} />
          <div className="flex-1" aria-hidden />
        </>
      )}
      <SubmitButton
        isAgentBusy={isAgentBusy}
        canCancelAgent={canCancelAgent}
        sessionId={sessionId}
        taskId={taskId}
        taskTitle={taskTitle}
        presentation={presentation}
        hasContent={hasContent ?? false}
        isDisabled={isDisabled}
        submitDisabledReason={submitDisabledReason}
        onRefusedSubmit={onRefusedSubmit}
        isSending={isSending}
        planModeEnabled={false}
        onCancel={onCancel}
        onSubmit={onSubmit}
        sendNow={sendNow}
        submitShortcut={submitShortcut}
      />
    </div>
  );
}

const toolbarDefaults = {
  detailActive: true,
  planModeAvailable: true,
  mcpServers: [] as string[],
  toolbarVariant: "standard" as ChatInputToolbarVariant,
  submitKey: "cmd_enter" as const,
  contextCount: 0,
  contextPopoverOpen: false,
  planContextEnabled: false,
  contextFiles: [] as ContextFile[],
  isEnhancingPrompt: false,
  isUtilityConfigured: false,
  hideAgentControls: false,
  hidePlanMode: false,
};

export const ChatInputToolbar = memo(function ChatInputToolbar(rawProps: ChatInputToolbarProps) {
  // A forwarded `undefined` (an ordinary composer) stays standard; only an
  // explicit `minimal` or `attachments` selects a reduced row.
  const props = {
    ...toolbarDefaults,
    ...rawProps,
    toolbarVariant: rawProps.toolbarVariant ?? "standard",
  };
  const submitShortcut = props.submitKey === "enter" ? SHORTCUTS.SUBMIT_ENTER : SHORTCUTS.SUBMIT;
  const responsiveBreakpoint = useResponsiveBreakpoint();
  const usesCompactTaskChrome = shouldUseCompactTaskChrome(responsiveBreakpoint);

  if (props.toolbarVariant !== "standard") {
    return (
      <MinimalToolbar
        isAgentBusy={props.isAgentBusy}
        canCancelAgent={props.canCancelAgent}
        sessionId={props.sessionId}
        hasContent={props.hasContent}
        isDisabled={props.isDisabled}
        submitDisabledReason={props.submitDisabledReason}
        onRefusedSubmit={props.onRefusedSubmit}
        isSending={props.isSending}
        onCancel={props.onCancel}
        onSubmit={props.onSubmit}
        sendNow={props.sendNow}
        onAttachFiles={props.toolbarVariant === "attachments" ? props.onAttachFiles : undefined}
        submitKey={props.submitKey}
        taskId={props.taskId}
        taskTitle={props.taskTitle}
        // Same discriminator the non-minimal path uses to pick the mobile
        // toolbar, so a coarse-pointer tablet does not get the compact
        // toolbar in one composer and a "desktop" decoration in the other.
        presentation={usesCompactTaskChrome ? "mobile" : "desktop"}
      />
    );
  }

  if (usesCompactTaskChrome) {
    return (
      <MobileChatInputToolbar
        planModeEnabled={props.planModeEnabled}
        planModeAvailable={props.planModeAvailable}
        onPlanModeChange={props.onPlanModeChange}
        hidePlanMode={props.hidePlanMode}
        hideAgentControls={props.hideAgentControls}
        hideSessionsDropdown={
          (props.hideSessionsDropdown ?? false) || responsiveBreakpoint.isMobile
        }
        mcpServers={props.mcpServers}
        mcpAttachmentHistory={props.mcpAttachmentHistory}
        mcpSelection={props.mcpSelection}
        sessionId={props.sessionId}
        detailActive={props.detailActive}
        taskId={props.taskId}
        taskTitle={props.taskTitle}
        onAttachFiles={props.onAttachFiles}
        contextPopoverOpen={props.contextPopoverOpen}
        onContextPopoverOpenChange={props.onContextPopoverOpenChange ?? (() => {})}
        contextCount={props.contextCount}
        planContextEnabled={props.planContextEnabled}
        contextFiles={props.contextFiles}
        onToggleFile={props.onToggleFile ?? (() => {})}
        isStarting={props.isStarting ?? false}
        isAgentBusy={props.isAgentBusy}
        canCancelAgent={props.canCancelAgent}
        hasContent={props.hasContent ?? false}
        canSubmitEmpty={props.canSubmitEmpty}
        onImplementPlan={props.onImplementPlan}
        planActionDisabledReason={props.planActionDisabledReason}
        onEnhancePrompt={props.onEnhancePrompt}
        isEnhancingPrompt={props.isEnhancingPrompt}
        isUtilityConfigured={props.isUtilityConfigured}
        isDisabled={props.isDisabled}
        submitDisabledReason={props.submitDisabledReason}
        onRefusedSubmit={props.onRefusedSubmit}
        isSending={props.isSending}
        onCancel={props.onCancel}
        onSubmit={props.onSubmit}
        sendNow={props.sendNow}
        submitShortcut={submitShortcut}
        composerCapability={props.composerCapability}
        composerSurface={props.composerSurface}
        keyboardDocked={props.keyboardDocked}
        presentation={
          responsiveBreakpoint.isMobile || responsiveBreakpoint.isTablet ? "mobile" : "desktop"
        }
      />
    );
  }

  const { submitKey: _submitKey, ...desktopProps } = props;
  return <DesktopChatInputToolbar {...desktopProps} submitShortcut={submitShortcut} />;
});
