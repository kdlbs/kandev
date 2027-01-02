"use client";

import { useState } from "react";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import { toast } from "@/lib/toast/sonner";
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
          {t(paused ? "chatCardRefreshResume" : "chatCardRefreshPause")}
        </DropdownMenuItem>
      ) : null}
      <DropdownMenuItem
        className={itemClass}
        disabled={itemDisabled}
        onSelect={() => void runAction("stop")}
      >
        {t("chatCardRefreshStop")}
      </DropdownMenuItem>
      <DropdownMenuSeparator />
    </>
  );
}
