"use client";

import { memo, useCallback, useState, useEffect, useRef } from "react";
import { PanelRoot } from "../panel-primitives";
import {
  ChangesPanelBody,
  useChangesPanelData,
  buildChangesPanelBodyProps,
} from "../changes-panel";
import { ChangesPanelHeader } from "../changes-panel-header";
import { useChangesFileFilter } from "../changes-panel-file-filter";
import { useChangesIgnored } from "../use-changes-ignored";
import { MobileDiffSheet } from "./mobile-diff-sheet";
import { useReviewSources } from "@/hooks/domains/session/use-review-sources";
import { useAppStore } from "@/components/state-provider";
import { useSessionGitRefresh } from "@/hooks/domains/session/use-session-git-refresh";
import { useRequestChangesWalkthrough } from "@/hooks/domains/session/use-request-changes-walkthrough";
import {
  consumeContributionComparisonRequest,
  useContributionComparisonRequest,
} from "../remote-contribution-comparison";
import { contributionHistoryExplanationKey } from "@/hooks/domains/session/use-contribution-history-explanation";
import type { SelectedDiff } from "../task-layout";
import type {
  CommitFileNavigationRequest,
  OpenDiffOptions,
  DiffSheetMode,
} from "@/lib/state/diff-target-types";
import type { HistoricalTurnDiffTarget } from "@/lib/state/diff-target-types";

type MobileChangesPanelProps = {
  selectedDiff: SelectedDiff | null;
  onClearSelected: () => void;
  onOpenFile?: (filePath: string, repo?: string) => void;
  onCloseHistoricalDiff?: (target: HistoricalTurnDiffTarget) => void;
};

function buildContributionHeaderProps(data: ReturnType<typeof useChangesPanelData>) {
  return {
    relation: data.relation,
    contributionHistoryTarget: data.contributionHistoryTarget,
    resolution: data.resolution,
    resolutionTarget: data.resolutionTarget,
    remoteContributionUrl: data.selectedPR?.pr_url ?? data.existingPrUrl,
    remoteContributionNumber: data.selectedPR?.pr_number,
  };
}

function buildMobileHeaderProps(
  data: ReturnType<typeof useChangesPanelData>,
  requestWalkthrough: ReturnType<typeof useRequestChangesWalkthrough>,
  handlers: { onOpenDiffAll: () => void; onOpenReview: () => void },
  fileFilter: ReturnType<typeof useChangesFileFilter>,
) {
  return {
    refreshStatus: data.refreshStatus,
    hasPriorData: data.gitStatusPresentation.hasPriorData,
    failedRepositories: data.gitStatusPresentation.failedRepositories,
    hasChanges: data.git.hasChanges,
    hasCommits: data.git.hasCommits,
    hasPRFiles: data.hasPRFiles,
    hasPRCommits: data.hasPRCommits,
    displayBranch: data.git.branch,
    baseBranchDisplay: data.baseBranchDisplay,
    baseBranchByRepo: data.baseBranchByRepo,
    behindCount: data.git.pullBehind,
    pullDisabled: data.pullDisabled,
    pullDisabledReason: data.pullDisabledReason,
    isLoading: data.git.isLoading,
    loadingOperation: data.git.loadingOperation,
    onOpenDiffAll: handlers.onOpenDiffAll,
    onOpenReview: handlers.onOpenReview,
    onRequestWalkthrough: requestWalkthrough,
    requestWalkthroughDisabled: !data.walkthroughRequestReady,
    repoNames: data.git.repoNames,
    perRepoStatus: data.git.perRepoStatus,
    onRepoPull: data.repoCallbacks.onRepoPull,
    onRepoRebase: data.repoCallbacks.onRepoRebase,
    onRepoMerge: data.repoCallbacks.onRepoMerge,
    onRenameBranch: data.git.renameBranch,
    repoDisplayName: data.repoDisplayName,
    taskId: data.activeTaskId,
    credentialDisplay: data.gitCredentialDisplay,
    comparisonTargets: data.git.comparisonTargets,
    fileFilter,
  };
}

function useContributionComparisonRequestToken(
  target: Parameters<typeof contributionHistoryExplanationKey>[0],
): number | undefined {
  const comparisonRequest = useContributionComparisonRequest();
  const contributionKey = contributionHistoryExplanationKey(target);
  const comparisonRequestToken =
    comparisonRequest?.key === contributionKey ? comparisonRequest.token : undefined;

  useEffect(() => {
    if (comparisonRequestToken === undefined) return;
    // Let the targeted disclosure schedule its focus before consuming the
    // one-shot request. The second frame also lets the Drawer finish its
    // focus bookkeeping on touch browsers.
    let consumeFrame = 0;
    const settleFrame = requestAnimationFrame(() => {
      consumeFrame = requestAnimationFrame(() => {
        consumeContributionComparisonRequest(comparisonRequestToken);
      });
    });
    return () => {
      cancelAnimationFrame(settleFrame);
      if (consumeFrame) cancelAnimationFrame(consumeFrame);
    };
  }, [comparisonRequestToken]);

  return comparisonRequestToken;
}

function useOpenSelectedDiff(
  selectedDiff: SelectedDiff | null,
  onClearSelected: () => void,
  setDiffSheet: (mode: DiffSheetMode | null) => void,
) {
  const prevSelectedDiffRef = useRef<SelectedDiff | null>(null);

  useEffect(() => {
    if (!selectedDiff || (!selectedDiff.path && !selectedDiff.historical)) {
      prevSelectedDiffRef.current = selectedDiff;
      return;
    }

    const prevPath = prevSelectedDiffRef.current?.path;
    prevSelectedDiffRef.current = selectedDiff;
    if (selectedDiff.historical) {
      queueMicrotask(() => {
        setDiffSheet({ kind: "historical", target: selectedDiff.historical! });
        onClearSelected();
      });
      return;
    }
    if (prevPath === selectedDiff.path) return;

    // queueMicrotask satisfies react-hooks/set-state-in-effect; executes before next paint.
    queueMicrotask(() => {
      setDiffSheet({ kind: "file", path: selectedDiff.path });
      onClearSelected();
    });
  }, [selectedDiff, onClearSelected, setDiffSheet]);
}

/**
 * Mobile Changes panel — renders the same timeline summary surface as desktop.
 * Reuses ChangesPanelBody + ChangesPanelHeader from desktop.
 * Wires [Diff] / [Review] / row taps into mobile overlays (Drawer/Sheet).
 */
export const MobileChangesPanel = memo(function MobileChangesPanel({
  selectedDiff,
  onClearSelected,
  onOpenFile,
  onCloseHistoricalDiff,
}: MobileChangesPanelProps) {
  const data = useChangesPanelData();
  const activeSessionId = useAppStore((s) => s.tasks.activeSessionId);
  const { sourceCounts } = useReviewSources(activeSessionId);
  const [diffSheet, setDiffSheet] = useState<DiffSheetMode | null>(null);

  useSessionGitRefresh(data.activeSessionId, true);

  const requestWalkthrough = useRequestChangesWalkthrough({
    taskId: data.activeTaskId,
    sessionId: data.activeSessionId,
    ready: data.walkthroughRequestReady,
  });
  const comparisonRequestToken = useContributionComparisonRequestToken(
    data.contributionHistoryTarget,
  );
  const fileFilter = useChangesFileFilter(data.contextKey);
  useOpenSelectedDiff(selectedDiff, onClearSelected, setDiffSheet);
  const { viewSettings, ignored } = useChangesIgnored(data.activeSessionId);

  const handleOpenDiffAll = useCallback(() => {
    setDiffSheet({ kind: "all" });
  }, []);

  const handleOpenReview = useCallback(() => {
    window.dispatchEvent(new CustomEvent("open-review-dialog"));
  }, []);

  const handleOpenDiffFile = useCallback((path: string, options?: OpenDiffOptions) => {
    setDiffSheet({
      kind: "file",
      path,
      sourceFilter: options?.source ?? "all",
      repositoryName: options?.repositoryName || undefined,
      prKey: options?.prKey,
      changeLayer: options?.changeLayer,
    });
  }, []);

  const handleCloseDiffSheet = useCallback(() => {
    const closedMode = diffSheet;
    setDiffSheet(null);
    if (closedMode?.kind === "historical") onCloseHistoricalDiff?.(closedMode.target);
  }, [diffSheet, onCloseHistoricalDiff]);

  const bodyProps = buildChangesPanelBodyProps(data, {
    onOpenDiffFile: handleOpenDiffFile,
    onEditFile: onOpenFile ?? (() => {}),
    onOpenCommitDetail: (target, fileNavigation?: CommitFileNavigationRequest) => {
      setDiffSheet({ kind: "commit", target, fileNavigation });
    },
    onOpenReview: handleOpenReview,
  });

  const headerProps = buildMobileHeaderProps(
    data,
    requestWalkthrough,
    { onOpenDiffAll: handleOpenDiffAll, onOpenReview: handleOpenReview },
    fileFilter,
  );

  return (
    <>
      <PanelRoot className="@container/changes-panel" data-testid="mobile-changes-panel">
        <ChangesPanelHeader
          {...headerProps}
          {...buildContributionHeaderProps(data)}
          viewSettings={viewSettings}
        />
        <ChangesPanelBody
          {...bodyProps}
          fileQuery={fileFilter.deferredQuery}
          ignored={ignored}
          comparisonRequestToken={comparisonRequestToken}
        />
      </PanelRoot>

      <MobileDiffSheet
        mode={diffSheet}
        onClose={handleCloseDiffSheet}
        onOpenFile={onOpenFile}
        selectedDiff={selectedDiff}
        onClearSelected={onClearSelected}
        sourceCounts={sourceCounts}
      />
    </>
  );
});
