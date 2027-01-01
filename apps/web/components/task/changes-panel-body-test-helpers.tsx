import type { ChangesPanelBodyProps } from "./changes-panel-data";
import { ChangesPanelBody } from "./changes-panel-body";
import {
  useChangesInlineCommitDetails,
  useChangesPanelContextIdentity,
} from "./use-changes-inline-commit-details";

export type BodyTestProps = Omit<
  ChangesPanelBodyProps,
  "inlineCommitDetails" | "inlineCommitDetailVersion" | "contextKey"
>;

export function panelProps(): BodyTestProps {
  const noop = () => {};
  const commit = (sha: string, repository_name: string) => ({
    commit_sha: sha,
    commit_message: `Commit ${sha}`,
    insertions: 1,
    deletions: 0,
    repository_name,
  });
  return {
    hasAnything: true,
    hasUnstaged: false,
    hasStaged: false,
    hasCommits: true,
    commitsInitialLoading: false,
    hasPRFiles: false,
    hasPRCommits: false,
    relation: { presentation: "combined" } as unknown as ChangesPanelBodyProps["relation"],
    resolution: {} as ChangesPanelBodyProps["resolution"],
    resolutionTarget: null,
    providerPRNumber: undefined,
    pushDisabled: false,
    pullDisabled: false,
    canPush: false,
    canCreatePR: false,
    existingPrUrl: undefined,
    unstagedFiles: [],
    stagedFiles: [],
    prFiles: [],
    prCommits: [],
    commits: [commit("frontend-commit", "frontend"), commit("backend-commit", "backend")],
    pendingStageFiles: new Set(),
    reviewedCount: 0,
    totalFileCount: 0,
    aheadCount: 0,
    comparisonTargets: [],
    comparisonUnavailable: false,
    comparisonErrorCode: null,
    gitStatus: {
      hasPriorData: false,
      membershipReady: false,
      refreshPending: false,
      loading: false,
      unavailable: false,
      detailsPending: false,
      failedRepositories: [],
      showEmpty: false,
    },
    isLoading: false,
    loadingOperation: null,
    dialogs: {} as ChangesPanelBodyProps["dialogs"],
    onOpenDiffFile: noop,
    onEditFile: noop,
    onOpenCommitDetail: noop,
    onRevertCommit: noop,
    onStageAll: noop,
    onUnstageAll: noop,
    onStage: async () => {},
    onUnstage: async () => {},
    onBulkStage: noop,
    onBulkUnstage: noop,
    onBulkDiscard: noop,
    onPush: noop,
    onForcePush: noop,
    stagedFileCount: 0,
    stagedAdditions: 0,
    stagedDeletions: 0,
    repoDisplayName: (repositoryName) => repositoryName,
  };
}

export function OwnedChangesPanelBody(props: BodyTestProps) {
  const context = useChangesPanelContextIdentity();
  const details = useChangesInlineCommitDetails(context);
  return (
    <ChangesPanelBody
      {...props}
      inlineCommitDetails={details.state}
      inlineCommitDetailVersion={details.version}
      contextKey={context.contextKey}
    />
  );
}

export function changedFile(
  path: string,
  repositoryName?: string,
): ChangesPanelBodyProps["unstagedFiles"][number] {
  return {
    path,
    repositoryName,
    status: "modified",
    staged: false,
    plus: 1,
    minus: 0,
    oldPath: undefined,
  };
}
