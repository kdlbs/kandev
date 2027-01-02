"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "@/lib/toast/sonner";
import { Button } from "@kandev/ui/button";
import { refreshChatCard } from "@/lib/plugins/chat-card";
import { formatChatCardRefreshTime } from "@/lib/plugins/chat-card-refresh-time";
import { formatTime } from "@/lib/i18n/formats";
import type { ChatCardRefresh } from "@/lib/plugins/chat-card-types";
import { useTouchTargets } from "./use-touch-targets";

export type ChatCardRefreshFooterProps = {
  id?: string;
  refresh?: ChatCardRefresh;
  offline?: boolean;
};

type RefreshStatus = {
  parts: string[];
  canResume: boolean;
};

function getFrequency(refresh: ChatCardRefresh, t: ReturnType<typeof useTranslation>["t"]): string {
  if (refresh.dailyAt) {
    return t("chatCardRefreshDaily", { time: formatTime(refresh.nextAt) });
  }
  const minutes = refresh.everyMinutes ?? 0;
  if (minutes >= 60 && minutes % 60 === 0) {
    return t("chatCardRefreshEveryHours", { count: minutes / 60 });
  }
  return t("chatCardRefreshEvery", { count: minutes });
}

function getRefreshStatus(
  refresh: ChatCardRefresh,
  t: ReturnType<typeof useTranslation>["t"],
): RefreshStatus {
  if (refresh.pauseReason === "chat_gone") {
    return { parts: [t("chatCardRefreshChatGone")], canResume: false };
  }
  if (refresh.paused && refresh.pauseReason === "failures") {
    return { parts: [t("chatCardRefreshPausedAfterFailures")], canResume: true };
  }
  if (refresh.paused) return { parts: [t("chatCardRefreshPaused")], canResume: true };
  if (refresh.running) return { parts: [t("chatCardRefreshUpdating")], canResume: false };
  if (refresh.error) {
    return {
      parts: [
        t("chatCardRefreshFailed"),
        t("chatCardRefreshNextTry", { time: formatChatCardRefreshTime(refresh.nextAt) }),
      ],
      canResume: false,
    };
  }

  const updated = refresh.updatedAt
    ? t("chatCardRefreshUpdated", { time: formatChatCardRefreshTime(refresh.updatedAt) })
    : t("chatCardRefreshFirstUpdate", { time: formatChatCardRefreshTime(refresh.nextAt) });
  return { parts: [getFrequency(refresh, t), updated], canResume: false };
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

  const status = getRefreshStatus(refresh, t);
  const disabled = pending || offline;
  const runResume = async () => {
    if (disabled) return;
    setPending(true);
    try {
      if (!(await refreshChatCard(id, "resume"))) toast.error(t("chatCardRefreshActionFailed"));
    } catch {
      toast.error(t("chatCardRefreshActionFailed"));
    } finally {
      setPending(false);
    }
  };

  return (
    <div className="min-w-0 border-t pt-2 text-xs text-muted-foreground">
      <div
        role="status"
        className="flex min-w-0 flex-wrap items-center gap-x-1 gap-y-1 break-words"
      >
        {status.parts.map((part, index) => (
          <span key={`${index}-${part}`}>
            {index > 0 ? <span aria-hidden="true"> · </span> : null}
            {part}
          </span>
        ))}
        {status.canResume ? (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className={touch ? "min-h-[44px] px-2 py-0" : "min-h-7 px-1.5 py-0"}
            disabled={disabled}
            onClick={() => void runResume()}
          >
            {t("chatCardRefreshResumeInline")}
          </Button>
        ) : null}
      </div>
    </div>
  );
}
