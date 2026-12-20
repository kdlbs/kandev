"use client";

import { useState } from "react";
import { PreviewFeedbackCollectionSurface } from "@/components/task/inspector/preview-feedback-collection";
import type { ChatPanelState } from "./use-chat-panel-state";
import { shouldHideChatInputForLaunchError, shouldRenderStoppedSessionBanner } from "./types";

export function shouldShowPreviewFeedbackFallback(args: {
  taskId: string | null;
  resolvedSessionId: string | null;
  itemCount: number;
  isFailed: boolean;
  isCompleted: boolean;
  executorUnavailable: boolean;
  launchErrorOwned?: boolean;
}) {
  if (!args.taskId || args.itemCount === 0) return false;
  return (
    !args.resolvedSessionId ||
    shouldHideChatInputForLaunchError({
      isFailed: args.isFailed,
      launchErrorOwned: args.launchErrorOwned,
    }) ||
    shouldRenderStoppedSessionBanner({
      isFailed: args.isFailed,
      isCompleted: args.isCompleted,
      executorUnavailable: args.executorUnavailable,
      launchErrorOwned: args.launchErrorOwned,
    })
  );
}

export function PreviewFeedbackFallbackSurface({
  panelState,
  taskId,
  executorUnavailable,
  launchErrorOwned,
}: {
  panelState: ChatPanelState;
  taskId: string | null;
  executorUnavailable: boolean;
  launchErrorOwned?: boolean;
}) {
  const [fallbackOpen, setFallbackOpen] = useState(false);
  const collection = panelState.previewFeedbackState;
  const showTrigger = shouldShowPreviewFeedbackFallback({
    taskId,
    resolvedSessionId: panelState.resolvedSessionId,
    itemCount: panelState.previewFeedback?.length ?? 0,
    isFailed: panelState.isFailed,
    isCompleted: panelState.isCompleted,
    executorUnavailable,
    launchErrorOwned,
  });
  if (!collection || !taskId || (panelState.previewFeedback?.length ?? 0) === 0) return null;
  return (
    <PreviewFeedbackCollectionSurface
      taskId={taskId}
      collection={collection}
      open={panelState.previewFeedbackOpen ?? fallbackOpen}
      onOpenChange={panelState.setPreviewFeedbackOpen ?? setFallbackOpen}
      showTrigger={showTrigger}
    />
  );
}
