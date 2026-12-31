"use client";

import type { ReactNode } from "react";
import { IconSearch } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { PanelHeaderBarSplit } from "./panel-primitives";
import { PanelSearchHeader } from "./panel-search-header";
import { PanelToolbarIconButton } from "./panel-toolbar-icon-button";
import { PanelSettingsMenu } from "./panel-settings-menu";
import type { ChangesViewSettings } from "./use-changes-ignored";
import type { ChangesFileFilter } from "./changes-panel-file-filter";
import type { GitCredentialDisplay } from "./changes-git-credential-display";
import type { RemoteContributionRelation } from "@/hooks/domains/session/remote-contribution-relation";
import type { ContributionHistoryExplanationTarget } from "@/hooks/domains/session/use-contribution-history-explanation";
import {
  type RemoteContributionResolutionTarget,
  type useRemoteContributionResolution,
} from "./use-remote-contribution-resolution";
import { RemoteContributionHeaderActions } from "./remote-contribution-header-actions";
import { buildBranchRows, type PerRepoStatus } from "./changes-panel-branch-rows";
import {
  BranchHoverCard,
  ChangesPanelHeaderLeft,
  ChangesPanelHeaderMenuActions,
  PullDropdown,
} from "./changes-panel-header-actions";
import type { RenameBranchResult } from "./changes-panel-header-actions";
import type { ChangesPanelRefreshStatus } from "./changes-panel-refresh-status";

export { PullDropdown } from "./changes-panel-header-actions";

export type { PerRepoStatus } from "./changes-panel-branch-rows";

function buildHeaderBranchRows(props: ChangesPanelHeaderProps) {
  return buildBranchRows(
    props.perRepoStatus,
    props.baseBranchByRepo,
    props.baseBranchDisplay,
    props.repoDisplayName,
  );
}

const VIEW_SETTINGS_TEST_ID = "changes-view-settings";
/** Below this width the full set of 44px phone targets does not fit on one row. */
const PHONE_OVERFLOW_WIDTH = 370;

type ChangesPanelHeaderProps = {
  refreshStatus: ChangesPanelRefreshStatus;
  hasPriorData: boolean;
  failedRepositories: string[];
  hasChanges: boolean;
  hasCommits: boolean;
  hasPRFiles?: boolean;
  hasPRCommits?: boolean;
  displayBranch: string | null;
  baseBranchDisplay: string;
  /** Per-repo merge target, keyed by repository_name. Undefined entries fall
   *  back to baseBranchDisplay. Empty/missing for single-repo workspaces. */
  baseBranchByRepo?: Record<string, string>;
  behindCount: number;
  pullDisabled?: boolean;
  pullDisabledReason?: string;
  isLoading: boolean;
  loadingOperation: string | null;
  onOpenDiffAll?: () => void;
  onOpenReview?: () => void;
  onRequestWalkthrough?: () => void;
  requestWalkthroughDisabled?: boolean;
  /** Always non-empty (single-repo includes the empty-name entry). */
  repoNames: string[];
  perRepoStatus: PerRepoStatus[];
  onRepoPull: (repo: string) => void;
  onRepoRebase: (repo: string) => void;
  onRepoMerge: (repo: string) => void;
  onRenameBranch?: (newName: string, repo: string) => Promise<RenameBranchResult>;
  credentialDisplay: GitCredentialDisplay | null;
  comparisonTargets: string[];
  repoDisplayName?: (repositoryName: string) => string | undefined;
  /** Active task id; piped into the base-branch picker so it can resolve
   *  the right task_repositories row to PATCH. Null while task data is
   *  hydrating — the picker falls back to a static label. */
  taskId: string | null;
  relation?: RemoteContributionRelation;
  contributionHistoryTarget?: ContributionHistoryExplanationTarget | null;
  resolution?: ReturnType<typeof useRemoteContributionResolution>;
  resolutionTarget?: RemoteContributionResolutionTarget | null;
  remoteContributionUrl?: string;
  remoteContributionNumber?: number;
  fileFilter?: ChangesFileFilter;
  viewSettings: ChangesViewSettings;
};

function isSearchAvailable(
  showSearch: boolean,
  fileFilter: ChangesFileFilter | undefined,
): boolean {
  return Boolean(fileFilter) && (showSearch || Boolean(fileFilter?.hasOpened));
}

function ChangesPanelHeaderRight({
  props,
  branchRows,
  showSearch,
  children,
}: {
  children?: ReactNode;
  props: ChangesPanelHeaderProps;
  branchRows: ReturnType<typeof buildHeaderBranchRows>;
  showSearch: boolean;
}) {
  const { t } = useTranslation();
  const {
    displayBranch,
    baseBranchDisplay,
    taskId,
    onRenameBranch,
    loadingOperation,
    credentialDisplay,
    comparisonTargets,
    relation,
    contributionHistoryTarget,
    resolution,
    resolutionTarget,
    remoteContributionUrl,
    remoteContributionNumber,
    behindCount,
    pullDisabled,
    pullDisabledReason,
    isLoading,
    repoNames,
    perRepoStatus,
    onRepoPull,
    onRepoRebase,
    onRepoMerge,
    repoDisplayName,
  } = props;
  return (
    <>
      {(displayBranch || branchRows.length > 0) && (
        <BranchHoverCard
          displayBranch={displayBranch ?? ""}
          baseBranchDisplay={baseBranchDisplay}
          rows={branchRows}
          taskId={taskId}
          onRenameBranch={onRenameBranch}
          isRenaming={loadingOperation === "rename_branch"}
          credentialDisplay={credentialDisplay}
          comparisonTargets={comparisonTargets}
        />
      )}
      <RemoteContributionHeaderActions
        relation={relation}
        contributionHistoryTarget={contributionHistoryTarget}
        resolution={resolution}
        resolutionTarget={resolutionTarget}
        prUrl={remoteContributionUrl}
        prNumber={remoteContributionNumber}
      />
      <PullDropdown
        behindCount={behindCount}
        pullDisabled={pullDisabled}
        pullDisabledReason={pullDisabledReason}
        isLoading={isLoading}
        loadingOperation={loadingOperation}
        repoNames={repoNames}
        perRepoStatus={perRepoStatus}
        onRepoPull={onRepoPull}
        onRepoRebase={onRepoRebase}
        onRepoMerge={onRepoMerge}
        repoDisplayName={repoDisplayName}
      />
      {props.fileFilter && isSearchAvailable(showSearch, props.fileFilter) ? (
        <PanelToolbarIconButton
          ref={props.fileFilter.searchButtonRef}
          onClick={props.fileFilter.open}
          label={t("task:searchFiles")}
          icon={<IconSearch className="h-3.5 w-3.5" />}
        />
      ) : null}
      {children}
    </>
  );
}

export function ChangesPanelHeader(props: ChangesPanelHeaderProps) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const {
    hasChanges,
    hasCommits,
    hasPRFiles,
    hasPRCommits,
    onOpenDiffAll,
    onOpenReview,
    onRequestWalkthrough,
    requestWalkthroughDisabled,
    fileFilter,
  } = props;
  if (fileFilter?.active) {
    return (
      <PanelSearchHeader
        query={fileFilter.query}
        searchInputRef={fileFilter.searchInputRef}
        onQueryChange={fileFilter.onQueryChange}
        onClose={fileFilter.close}
        placeholder={t("task:searchFiles2")}
        closeLabel={t("task:closeSearch")}
      />
    );
  }
  const branchRows = buildHeaderBranchRows(props);
  const showDiffReview = hasChanges || hasCommits || !!hasPRFiles || !!hasPRCommits;
  // Listed ignored files are searchable even when there is nothing to review.
  const showSearch = showDiffReview || props.viewSettings.showIgnored;
  return (
    <PanelHeaderBarSplit
      className="max-md:px-2"
      data-testid="changes-panel-toolbar"
      leftClassName="shrink-0"
      left={
        <ChangesPanelHeaderLeft
          refreshStatus={props.refreshStatus}
          hasPriorData={props.hasPriorData}
          failedRepositories={props.failedRepositories}
          showDiffReview={showDiffReview}
          primaryOnly
          onOpenDiffAll={onOpenDiffAll}
          onOpenReview={onOpenReview}
          onRequestWalkthrough={onRequestWalkthrough}
          requestWalkthroughDisabled={requestWalkthroughDisabled}
        />
      }
      right={
        <ChangesPanelHeaderRight props={props} branchRows={branchRows} showSearch={showSearch}>
          <PanelSettingsMenu testId={VIEW_SETTINGS_TEST_ID} {...props.viewSettings} />
        </ChangesPanelHeaderRight>
      }
      rightWhenOverflow={
        <ChangesPanelHeaderRight props={props} branchRows={branchRows} showSearch={showSearch} />
      }
      overflow={
        <PanelSettingsMenu
          testId={VIEW_SETTINGS_TEST_ID}
          {...props.viewSettings}
          actions={
            showDiffReview ? (
              <ChangesPanelHeaderMenuActions
                onOpenDiffAll={onOpenDiffAll}
                onRequestWalkthrough={onRequestWalkthrough}
                requestWalkthroughDisabled={requestWalkthroughDisabled}
              />
            ) : undefined
          }
        />
      }
      overflowAt={isMobile ? PHONE_OVERFLOW_WIDTH : 350}
    />
  );
}
