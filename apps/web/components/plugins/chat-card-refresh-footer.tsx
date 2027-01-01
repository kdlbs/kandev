"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { refreshChatCard } from "@/lib/plugins/chat-card";
import type { ChatCardRefresh } from "@/lib/plugins/chat-card-types";
import { useTouchTargets } from "./use-touch-targets";

export type ChatCardRefreshFooterProps = {
  id?: string;
  refresh?: ChatCardRefresh;
  offline?: boolean;
};

function formatTime(value: string): string {
  return new Intl.DateTimeFormat(undefined, {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(new Date(value));
}

function getRefreshStatus(refresh: ChatCardRefresh, t: ReturnType<typeof useTranslation>["t"]) {
  const updated = refresh.updatedAt
    ? t("chatCardRefreshLastUpdated", { time: formatTime(refresh.updatedAt) })
    : t("chatCardRefreshNotUpdated");
  const primary = refresh.running ? t("chatCardRefreshUpdating") : updated;

  if (!refresh.paused && !refresh.error) return { primary, secondary: null };

  let secondary: string;
  if (refresh.pauseReason === "chat_gone") {
    secondary = t("chatCardRefreshChatGone");
  } else if (refresh.pauseReason === "failures") {
    secondary = t("chatCardRefreshPausedAfterFailures");
  } else if (refresh.paused) {
    secondary = t("chatCardRefreshPaused");
  } else {
    secondary = t("chatCardRefreshFailed");
  }
  return { primary, secondary };
}

export function ChatCardRefreshFooter({
  id,
  refresh,
  offline = false,
}: ChatCardRefreshFooterProps) {
  const { t } = useTranslation("plugins");
  const touch = useTouchTargets();
  const [pending, setPending] = useState(false);
  if (!id || !refresh) return null;

  const nextTime = formatTime(refresh.nextAt);
  const frequency = refresh.dailyAt
    ? t("chatCardRefreshDaily", { time: nextTime })
    : t("chatCardRefreshEvery", { count: refresh.everyMinutes ?? 0 });
  const status = getRefreshStatus(refresh, t);
  const disabled = pending || offline;
  const actionClass = touch ? "min-h-11" : undefined;
  const runAction = async (action: "pause" | "resume" | "stop") => {
    if (disabled) return;
    setPending(true);
    try {
      await refreshChatCard(id, action);
    } catch {
      // The card controller handles API failures by publishing the latest state.
    } finally {
      setPending(false);
    }
  };

  return (
    <div className="flex min-w-0 flex-col gap-2 border-t pt-2 text-xs text-muted-foreground">
      <div className="flex min-w-0 flex-wrap gap-x-3 gap-y-1 break-words">
        <span>{frequency}</span>
        <span>{status.primary}</span>
        <span>{t("chatCardRefreshNext", { time: nextTime })}</span>
      </div>
      {status.secondary ? <p className="min-w-0 break-words">{status.secondary}</p> : null}
      <div className="flex flex-wrap items-center gap-1">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={actionClass}
          disabled={disabled}
          onClick={() => void runAction(refresh.paused ? "resume" : "pause")}
        >
          {refresh.paused ? t("chatCardRefreshResume") : t("chatCardRefreshPause")}
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={actionClass}
          disabled={disabled}
          onClick={() => void runAction("stop")}
        >
          {t("chatCardRefreshStop")}
        </Button>
      </div>
    </div>
  );
}
