"use client";

import { useRef, type RefObject } from "react";
import { IconDotsVertical } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  isSessionStoppable,
  isSessionDeletable,
  isSessionResumable,
} from "@/hooks/domains/session/use-session-actions";
import type { TaskSessionState } from "@/lib/types/http";
import { useTranslation } from "react-i18next";
import { HandoffDropdownMenuSub } from "../handoff-profile-menu-items";
import { useSessionMenuOpeningGesture } from "./use-session-menu-opening-gesture";

export type SessionActionsMenuProps = {
  triggerRef: RefObject<HTMLButtonElement | null>;
  taskId: string;
  state: TaskSessionState | null;
  isPrimary: boolean;
  onSetPrimary: () => void;
  onStop: () => void;
  onResume: () => void;
  onRestart: () => void;
  isRestarting: boolean;
  isPending: boolean;
  canRefreshShutdown: boolean;
  onRefreshShutdown: () => void;
  onAskDelete: () => void;
  onHandoffProfile: (profileId: string) => void;
};

function sessionMenuCapabilities(state: TaskSessionState | null) {
  return {
    canSetPrimary: !!state,
    stoppable: !!state && isSessionStoppable(state),
    resumable: !!state && isSessionResumable(state),
    deletable: !!state && isSessionDeletable(state),
  };
}

/** Exposes touch-accessible session actions and blocks conflicting lifecycle requests during restart. */
export function SessionActionsMenu({
  triggerRef,
  taskId,
  state,
  isPrimary,
  onSetPrimary,
  onStop,
  onResume,
  onRestart,
  isRestarting,
  isPending,
  canRefreshShutdown,
  onRefreshShutdown,
  onAskDelete,
  onHandoffProfile,
}: SessionActionsMenuProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const pendingDelete = useRef(false);
  const { open, setOpen, triggerProps } = useSessionMenuOpeningGesture();
  const blocked = isRestarting || isPending;
  const { canSetPrimary, stoppable, resumable, deletable } = sessionMenuCapabilities(state);
  const hasLifecycleAction = stoppable || resumable || deletable || canRefreshShutdown;

  return (
    <DropdownMenu modal open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild>
        <Button
          ref={triggerRef}
          variant="ghost"
          size="icon-sm"
          className="cursor-pointer h-11 w-11 md:h-7 md:w-7 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
          {...triggerProps}
          aria-label={t("task:sessionActions")}
        >
          <IconDotsVertical className="h-4 w-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        onClick={(e) => e.stopPropagation()}
        onCloseAutoFocus={(event) => {
          if (!pendingDelete.current) return;
          event.preventDefault();
          pendingDelete.current = false;
          onAskDelete();
        }}
      >
        <DropdownMenuItem
          className="cursor-pointer"
          onSelect={onSetPrimary}
          disabled={isPrimary || !canSetPrimary}
        >
          {t("task:setAsPrimary")}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        {stoppable && (
          <DropdownMenuItem className="cursor-pointer" onSelect={onStop} disabled={blocked}>
            {t("task:stop")}
          </DropdownMenuItem>
        )}
        {(isRestarting || stoppable) && (
          <DropdownMenuItem
            className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            onSelect={onRestart}
            disabled={blocked}
          >
            {t("task:restartSession")}
          </DropdownMenuItem>
        )}
        {resumable && (
          <DropdownMenuItem className="cursor-pointer" onSelect={onResume} disabled={blocked}>
            {t("task:resume")}
          </DropdownMenuItem>
        )}
        {deletable && (
          <DropdownMenuItem
            className="cursor-pointer text-destructive focus:text-destructive"
            disabled={blocked}
            onSelect={() => {
              if (isMobile) pendingDelete.current = true;
              else onAskDelete();
            }}
          >
            {t("task:delete")}
          </DropdownMenuItem>
        )}
        {canRefreshShutdown && (
          <DropdownMenuItem
            className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            onSelect={onRefreshShutdown}
          >
            {t("task:sessionShutdownRefresh")}
          </DropdownMenuItem>
        )}
        {hasLifecycleAction && <DropdownMenuSeparator />}
        <HandoffDropdownMenuSub taskId={taskId} onSelectProfile={onHandoffProfile} />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
