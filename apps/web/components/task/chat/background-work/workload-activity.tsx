"use client";

import { useMemo } from "react";
import { IconRefresh } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { GridSpinner } from "@/components/grid-spinner";
import { useAppStore } from "@/components/state-provider";
import { MessageRenderer } from "@/components/task/chat/message-renderer";
import { useWorkloadActivityHistory } from "@/hooks/domains/session/use-workload-activity-history";
import {
  buildChildrenByParentToolCallId,
  buildPermissionsByToolCallId,
} from "@/hooks/processed-message-filtering";
import type { Message } from "@/lib/types/http";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { getSessionWorkspacePath } from "@/lib/session-workspace-path";
import { cn } from "@/lib/utils";

const EMPTY_MESSAGES: Message[] = [];

export function WorkloadActivity({
  sessionId,
  workload,
  touchTargets = false,
}: {
  sessionId: string | null;
  workload: WorkloadRunObservation;
  touchTargets?: boolean;
}) {
  const sourceCallId = workload.source_call_id;
  if (
    !sessionId ||
    !sourceCallId ||
    workload.kind !== "subagent" ||
    !workload.capabilities.transcript
  ) {
    return null;
  }
  return (
    <WorkloadActivityContent
      key={`${sessionId}:${sourceCallId}`}
      sessionId={sessionId}
      sourceCallId={sourceCallId}
      isActive={workload.state === "running" || workload.state === "waiting"}
      touchTargets={touchTargets}
    />
  );
}

function ActivityStatusNotice({
  showError,
  showLoading,
  touchTargets,
  onRetry,
}: {
  showError: boolean;
  showLoading: boolean;
  touchTargets: boolean;
  onRetry: () => void;
}) {
  const { t } = useTranslation();

  if (showError) {
    return (
      <div
        className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground"
        data-testid="background-work-activity-error"
        role="status"
      >
        <span>{t("task:sessionHistoryUnavailable")}</span>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onRetry}
          className={cn("cursor-pointer px-2 text-xs", touchTargets ? "min-h-11" : "h-7")}
          data-testid="background-work-activity-retry"
        >
          <IconRefresh className="mr-1 h-3 w-3" aria-hidden="true" />
          {t("task:retry")}
        </Button>
      </div>
    );
  }

  if (showLoading) {
    return (
      <div
        className="flex items-center gap-2 text-xs text-muted-foreground"
        data-testid="background-work-activity-loading"
        role="status"
      >
        <GridSpinner className="shrink-0 text-primary" />
        <span>{t("task:loadingConversation")}</span>
      </div>
    );
  }

  return null;
}

function LoadOlderActivityButton({
  isLoadingMore,
  touchTargets,
  onLoadOlder,
}: {
  isLoadingMore: boolean;
  touchTargets: boolean;
  onLoadOlder: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        disabled={isLoadingMore}
        onClick={onLoadOlder}
        className={cn(
          "cursor-pointer px-2 text-xs text-muted-foreground",
          touchTargets ? "min-h-11" : "h-7",
        )}
        data-testid="background-work-activity-load-older"
      >
        {isLoadingMore ? t("task:loadingOlderMessages") : t("task:loadOlderMessages")}
      </Button>
    </div>
  );
}

function WorkloadActivityContent({
  sessionId,
  sourceCallId,
  isActive,
  touchTargets,
}: {
  sessionId: string;
  sourceCallId: string;
  isActive: boolean;
  touchTargets: boolean;
}) {
  const { t } = useTranslation();
  const { messages, sourceCardLoaded, hasOlder, loading, failed, loadOlder, retry } =
    useWorkloadActivityHistory(sessionId, sourceCallId);
  const worktreePath = useAppStore((state) =>
    getSessionWorkspacePath(state.taskSessions.items[sessionId]),
  );

  const childrenByParentToolCallId = useMemo(
    () => buildChildrenByParentToolCallId(messages),
    [messages],
  );
  const permissionsByToolCallId = useMemo(() => buildPermissionsByToolCallId(messages), [messages]);
  const childMessages = childrenByParentToolCallId.get(sourceCallId) ?? EMPTY_MESSAGES;
  const canLoadOlder = !sourceCardLoaded && hasOlder;
  const showLoading = loading && !sourceCardLoaded && !canLoadOlder && !childMessages.length;
  if (!childMessages.length && !canLoadOlder && !showLoading && !failed) return null;

  return (
    <section
      className="min-w-0 space-y-2 overflow-x-clip border-b border-border bg-background p-3"
      data-testid="background-work-activity"
      aria-label={t("task:activity")}
    >
      <h3 className="text-[11px] font-medium text-muted-foreground">{t("task:activity")}</h3>
      <ActivityStatusNotice
        showError={failed}
        showLoading={showLoading}
        touchTargets={touchTargets}
        onRetry={retry}
      />
      {canLoadOlder && !failed && (
        <LoadOlderActivityButton
          isLoadingMore={loading}
          touchTargets={touchTargets}
          onLoadOlder={loadOlder}
        />
      )}
      {childMessages.length > 0 && (
        <div className="min-w-0 space-y-2">
          {childMessages.map((child) => (
            <MessageRenderer
              key={child.id}
              comment={child}
              isTaskDescription={false}
              taskId={child.task_id}
              sessionId={sessionId}
              worktreePath={worktreePath}
              permissionsByToolCallId={permissionsByToolCallId}
              childrenByParentToolCallId={childrenByParentToolCallId}
              isContainingTurnActive={isActive}
            />
          ))}
        </div>
      )}
    </section>
  );
}
