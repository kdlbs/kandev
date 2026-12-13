import type { ChangesPanelBodyProps } from "./changes-panel-data";

export type ChangesPanelTimelineContentProps = Pick<
  ChangesPanelBodyProps,
  | "hasAnything"
  | "hasUnstaged"
  | "hasStaged"
  | "hasCommits"
  | "hasPRFiles"
  | "hasPRCommits"
  | "relation"
  | "resolution"
  | "resolutionTarget"
  | "providerPRNumber"
  | "pushDisabled"
  | "pullDisabled"
  | "canPush"
  | "canCreatePR"
  | "existingPrUrl"
  | "unstagedFiles"
  | "stagedFiles"
  | "prFiles"
  | "prCommits"
  | "commits"
  | "pendingStageFiles"
  | "aheadCount"
  | "isLoading"
  | "loadingOperation"
  | "dialogs"
  | "onOpenDiffFile"
  | "onEditFile"
  | "onOpenCommitDetail"
  | "onRevertCommit"
  | "onStageAll"
  | "onUnstageAll"
  | "onStage"
  | "onUnstage"
  | "onBulkStage"
  | "onBulkUnstage"
  | "onBulkDiscard"
  | "onPush"
  | "onForcePush"
  | "onRepoStageAll"
  | "onRepoUnstageAll"
  | "onRepoCommit"
  | "onRepoPush"
  | "onRepoCreatePR"
  | "repoDisplayName"
  | "perRepoStatus"
  | "prByRepo"
  | "comparisonRequestToken"
  | "inlineCommitDetails"
  | "inlineCommitDetailVersion"
  | "contextKey"
  | "fileQuery"
> & {
  scrollElement: HTMLDivElement | null;
  beforeLayoutKey: string;
  unstagedCount?: number;
  stagedCount?: number;
  prFileCount?: number;
  unstagedRepositoryCounts?: Record<string, number>;
  stagedRepositoryCounts?: Record<string, number>;
  prRepositoryCounts?: Record<string, number>;
};

export type WorkingTreeProps = Pick<
  ChangesPanelTimelineContentProps,
  | "hasUnstaged"
  | "hasStaged"
  | "unstagedFiles"
  | "stagedFiles"
  | "unstagedCount"
  | "stagedCount"
  | "unstagedRepositoryCounts"
  | "stagedRepositoryCounts"
  | "pendingStageFiles"
  | "isLoading"
  | "loadingOperation"
  | "dialogs"
  | "onOpenDiffFile"
  | "onEditFile"
  | "onStageAll"
  | "onUnstageAll"
  | "onStage"
  | "onUnstage"
  | "onBulkStage"
  | "onBulkUnstage"
  | "onBulkDiscard"
  | "onRepoStageAll"
  | "onRepoUnstageAll"
  | "onRepoCommit"
  | "repoDisplayName"
>;
