"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@kandev/ui/dropdown-menu";
import { useAppStore } from "@/components/state-provider";
import { HandoffDropdownMenuSub, HandoffProfileMenuItems } from "../handoff-profile-menu-items";
import { NewSessionDialog } from "../new-session-dialog";
import { NOTICE_ACTION_CLASS } from "./recovery-notice";

export function useSessionTaskId(sessionId: string) {
  return useAppStore((state) => state.taskSessions.items[sessionId]?.task_id);
}

/**
 * Starts a handoff to another agent. The button form sits beside the main
 * action; the menu form is a submenu. The owner keeps the target profile so the
 * dialog outlives the menu.
 */
export function RecoveryHandoff({
  mode,
  taskId,
  sessionId,
  disabled,
  primary,
  testId,
  onSelectProfile,
}: {
  mode: "button" | "menu";
  taskId: string;
  sessionId: string;
  disabled: boolean;
  primary: boolean;
  testId: string;
  onSelectProfile: (profileId: string) => void;
}) {
  if (mode === "menu") {
    return (
      <HandoffDropdownMenuSub
        taskId={taskId}
        disabled={disabled}
        onSelectProfile={onSelectProfile}
      />
    );
  }
  return (
    <HandoffButton
      taskId={taskId}
      sessionId={sessionId}
      disabled={disabled}
      primary={primary}
      testId={testId}
      onSelectProfile={onSelectProfile}
    />
  );
}

function HandoffButton({
  taskId,
  sessionId,
  disabled,
  primary,
  testId,
  onSelectProfile,
}: {
  taskId: string;
  sessionId: string;
  disabled: boolean;
  primary: boolean;
  testId: string;
  onSelectProfile: (profileId: string) => void;
}) {
  const { t } = useTranslation();
  const currentProfileId = useAppStore((state) => {
    const session = state.taskSessions.items[sessionId];
    return session?.execution_profile_id || session?.agent_profile_id;
  });
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant={primary ? "default" : "outline"}
          className={controlSizingClassName("standard", NOTICE_ACTION_CLASS)}
          disabled={disabled}
          data-testid={testId}
        >
          {t("chat:quotaUseAnotherAgent")}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto max-w-[calc(100vw-2rem)]">
        <HandoffProfileMenuItems
          taskId={taskId}
          excludeProfileId={currentProfileId}
          onSelectProfile={onSelectProfile}
          itemClassName="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** The new-session dialog for a chosen handoff target. Render it outside the menus. */
export function RecoveryHandoffDialog({
  taskId,
  sessionId,
  targetProfileId,
  onClose,
}: {
  taskId: string;
  sessionId: string;
  targetProfileId: string | null;
  onClose: () => void;
}) {
  if (!targetProfileId) return null;
  return (
    <NewSessionDialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      taskId={taskId}
      handoff={{ sourceSessionId: sessionId, targetProfileId }}
    />
  );
}
