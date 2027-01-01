"use client";

import { useState } from "react";
import { IconPlayerPause, IconPlayerPlay, IconPlayerStop } from "@tabler/icons-react";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { refreshChatCard } from "@/lib/plugins/chat-card";
import type { ChatCardRefresh } from "@/lib/plugins/chat-card-types";

export function ChatCardRefreshMenuItems({
  id,
  refresh,
  disabled,
  touch,
}: {
  id?: string;
  refresh?: ChatCardRefresh;
  disabled: boolean;
  touch: boolean;
}) {
  const { t } = useTranslation("plugins");
  const [pending, setPending] = useState(false);
  if (!id || !refresh) return null;

  const itemClass = touch ? "min-h-[44px]" : "min-h-8";
  const itemDisabled = disabled || pending;
  const chatGone = refresh.pauseReason === "chat_gone";
  const paused = refresh.paused;
  const action = paused ? "resume" : "pause";
  const runAction = async (selected: "pause" | "resume" | "stop") => {
    setPending(true);
    try {
      if (!(await refreshChatCard(id, selected))) toast.error(t("chatCardRefreshActionFailed"));
    } catch {
      toast.error(t("chatCardRefreshActionFailed"));
    } finally {
      setPending(false);
    }
  };

  return (
    <>
      <DropdownMenuSeparator />
      {!chatGone ? (
        <DropdownMenuItem
          className={itemClass}
          disabled={itemDisabled}
          onSelect={() => void runAction(action)}
        >
          {paused ? (
            <IconPlayerPlay className="h-4 w-4" aria-hidden="true" />
          ) : (
            <IconPlayerPause className="h-4 w-4" aria-hidden="true" />
          )}
          {t(paused ? "chatCardRefreshResume" : "chatCardRefreshPause")}
        </DropdownMenuItem>
      ) : null}
      <DropdownMenuItem
        variant="destructive"
        className={itemClass}
        disabled={itemDisabled}
        onSelect={() => void runAction("stop")}
      >
        <IconPlayerStop className="h-4 w-4" aria-hidden="true" />
        {t("chatCardRefreshStop")}
      </DropdownMenuItem>
      <DropdownMenuSeparator />
    </>
  );
}
