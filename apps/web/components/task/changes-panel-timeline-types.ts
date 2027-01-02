import type { ChangesIgnoredItem } from "./changes-ignored-model";
import type { WorkingFileView } from "./changes-timeline-model";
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
  | "rootLinks"
  | "rootOrder"
  | "comparisonRequestToken"
  | "inlineCommitDetails"
  | "inlineCommitDetailVersion"
  | "contextKey"
  | "fileQuery"
  | "ignored"
> & {
  view?: WorkingFileView;
  scrollElement: HTMLDivElement | null;
  beforeLayoutKey: string;
  unstagedCount?: number;
  stagedCount?: number;
  prFileCount?: number;
  unstagedRepositoryCounts?: Record<string, number>;
  stagedRepositoryCounts?: Record<string, number>;
  prRepositoryCounts?: Record<string, number>;
  /** Loaded and already filtered ignored rows. */
  ignoredItems?: ChangesIgnoredItem[];
  onToggleIgnored?: (item: ChangesIgnoredItem) => void;
};

export type WorkingTreeProps = Pick<
  ChangesPanelTimelineContentProps,
  | "view"
  | "rootLinks"
  | "rootOrder"
  | "fileQuery"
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
  | "ignoredItems"
  | "onToggleIgnored"
>;
