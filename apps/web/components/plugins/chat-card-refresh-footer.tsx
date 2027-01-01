"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { refreshChatCard } from "@/lib/plugins/chat-card";
import { formatChatCardRefreshTime } from "@/lib/plugins/chat-card-refresh-time";
import type { ChatCardRefresh } from "@/lib/plugins/chat-card-types";
import { useTouchTargets } from "./use-touch-targets";

export type ChatCardRefreshFooterProps = {
  id?: string;
  refresh?: ChatCardRefresh;
  offline?: boolean;
};

function getRefreshStatus(refresh: ChatCardRefresh, t: ReturnType<typeof useTranslation>["t"]) {
  const updated = refresh.updatedAt
    ? t("chatCardRefreshLastUpdated", { time: formatChatCardRefreshTime(refresh.updatedAt) })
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

function getFrequency(refresh: ChatCardRefresh, t: ReturnType<typeof useTranslation>["t"]): string {
  if (refresh.dailyAt) {
    return t("chatCardRefreshDaily", { time: formatChatCardRefreshTime(refresh.nextAt) });
  }
  const minutes = refresh.everyMinutes ?? 0;
  if (minutes >= 60 && minutes % 60 === 0) {
    return t("chatCardRefreshEveryHours", { count: minutes / 60 });
  }
  return t("chatCardRefreshEvery", { count: minutes });
}

export function ChatCardRefreshFooter({
  id,
  refresh,
  offline = false,
}: ChatCardRefreshFooterProps) {
  const { t } = useTranslation("plugins");
  const touch = useTouchTargets();
  const [pending, setPending] = useState(false);
  const [actionFailed, setActionFailed] = useState(false);
  if (!id || !refresh) return null;

  const nextTime = formatChatCardRefreshTime(refresh.nextAt);
  const frequency = getFrequency(refresh, t);
  const status = getRefreshStatus(refresh, t);
  const disabled = pending || offline;
  const actionClass = touch ? "min-h-11" : undefined;
  const runAction = async (action: "pause" | "resume" | "stop") => {
    if (disabled) return;
    setPending(true);
    setActionFailed(false);
    try {
      if (!(await refreshChatCard(id, action))) setActionFailed(true);
    } catch {
      setActionFailed(true);
    } finally {
      setPending(false);
    }
  };

  return (
    <div className="flex min-w-0 flex-col gap-2 border-t pt-2 text-xs text-muted-foreground md:flex-row md:items-center md:justify-between">
      <div className="flex min-w-0 flex-1 flex-col gap-1 break-words">
        <div className="flex min-w-0 flex-wrap gap-x-3 gap-y-1">
          <span>{frequency}</span>
          <span>{status.primary}</span>
          {!refresh.paused && !refresh.dailyAt ? (
            <span>{t("chatCardRefreshNext", { time: nextTime })}</span>
          ) : null}
        </div>
        {status.secondary ? <p>{status.secondary}</p> : null}
        {actionFailed ? <p role="alert">{t("chatCardRefreshActionFailed")}</p> : null}
      </div>
      <div className="flex flex-wrap items-center gap-1 md:shrink-0">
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
