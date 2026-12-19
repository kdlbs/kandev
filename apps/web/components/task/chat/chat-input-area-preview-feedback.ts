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
