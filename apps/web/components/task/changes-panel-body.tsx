"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { useAppStore } from "@/components/state-provider";
import { useWorkspaceRootFiles } from "@/hooks/domains/session/use-workspace-root-files";
import { PanelBody } from "./panel-primitives";
import { DiscardDialog, AmendDialog, ResetDialog } from "./changes-panel-dialogs";
import { ReviewProgressBar } from "./changes-panel-timeline";
import type { ChangesPanelBodyProps } from "./changes-panel-data";
import { ChangesPanelTimelineContent } from "./changes-panel-timeline-content";
import type { ChangesPanelTimelineContentProps } from "./changes-panel-timeline-types";
import { WorkspaceUnavailable } from "./workspace-unavailable";
import { ROOT_FOCUS_EVENT } from "./root-context-menu";
import { ChangesPanelRootFiles } from "./changes-panel-root-files";
import { ChangesViewPicker, useChangesViewChoice } from "./changes-view-choice";
import { useFilteredTimelineProps } from "./changes-panel-file-filter";
import { filterIgnoredItems } from "./changes-ignored-model";
import { useIgnoredFolders } from "./use-ignored-folders";
import type { WorkspaceIgnoredListing } from "@/lib/types/workspace-files";

function ComparisonTargetNotice({
  comparisonTargets,
  comparisonUnavailable,
}: Pick<ChangesPanelBodyProps, "comparisonTargets" | "comparisonUnavailable">) {
  const { t } = useTranslation();
  if (!comparisonUnavailable) return null;

  const targetLabel = comparisonTargets.join(", ") || t("task:comparisonTargetUnknown");
  return (
    <div
      className="mx-3 mt-2 rounded-md border border-amber-500/30 bg-amber-500/10 px-2.5 py-2 text-xs"
      data-testid="comparison-target-notice"
      role="alert"
    >
      <div className="flex min-w-0 items-start gap-2">
        <IconAlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
        <div className="min-w-0">
          <p className="font-medium text-foreground">{t("task:comparisonTargetUnavailable")}</p>
          <p className="break-words text-muted-foreground">
            {t("task:comparisonTargetUnavailableDescription", { target: targetLabel })}
          </p>
        </div>
      </div>
    </div>
  );
}

function ChangesPanelDialogsSection({
  dialogs,
  isLoading,
  workspaceBlocked,
}: Pick<ChangesPanelBodyProps, "dialogs" | "isLoading"> & { workspaceBlocked: boolean }) {
  if (workspaceBlocked) return null;
  return (
    <>
      <DiscardDialog
        open={dialogs.showDiscardDialog}
        onOpenChange={dialogs.handleDiscardOpenChange}
        fileToDiscard={dialogs.fileToDiscard}
        filesToDiscard={dialogs.filesToDiscard}
        anchorRef={dialogs.discardAnchorRef}
        onConfirm={dialogs.handleDiscardConfirm}
      />
      <AmendDialog
        open={dialogs.amendDialogOpen}
        onOpenChange={dialogs.setAmendDialogOpen}
        amendMessage={dialogs.amendMessage}
        onAmendMessageChange={dialogs.setAmendMessage}
        onAmend={dialogs.handleAmend}
        isLoading={isLoading}
      />
      <ResetDialog
        open={dialogs.resetDialogOpen}
        onOpenChange={dialogs.setResetDialogOpen}
        commitSha={dialogs.resetCommitSha}
        onReset={dialogs.handleReset}
        isLoading={isLoading}
      />
    </>
  );
}

function EmptyChangesPanel({ loading = false }: { loading?: boolean }) {
  const { t } = useTranslation();
  return (
    <div
      role={loading ? "status" : undefined}
      className="flex items-center justify-center h-full text-muted-foreground text-xs"
    >
      {loading ? t("task:loadingChanges") : t("task:yourChangedFilesWillAppearHere")}
    </div>
  );
}

function NoMatchingFiles({ query }: { query: string }) {
  const { t } = useTranslation();
  return (
    <div
      role="status"
      aria-live="polite"
      className="flex h-full items-center justify-center px-4 text-center text-xs text-muted-foreground"
      data-testid="changes-filter-no-matches"
    >
      {t("task:changesFilterNoMatches", { query })}
    </div>
  );
}

function IgnoredListNotice({ listing }: { listing: WorkspaceIgnoredListing | undefined }) {
  const { t } = useTranslation();
  if (!listing?.truncated_repositories?.length) return null;
  return (
    <div role="status" className="px-1 pb-2 text-xs text-muted-foreground">
      {t("task:ignoredListTruncated")}
    </div>
  );
}

function NothingToShow(
  props: Pick<ChangesPanelBodyProps, "gitStatus" | "commitsInitialLoading"> & {
    hasWorkspaceRootFiles: boolean;
  },
) {
  if (props.hasWorkspaceRootFiles) return null;
  // Only the first commits result controls loading; diff retries keep their prior data.
  if (props.commitsInitialLoading) return <EmptyChangesPanel loading />;
  return props.gitStatus.membershipReady ? <EmptyChangesPanel /> : null;
}

function ChangesPanelTimeline(
  props: ChangesPanelTimelineContentProps &
    Pick<ChangesPanelBodyProps, "gitStatus" | "commitsInitialLoading"> & {
      hasWorkspaceRootFiles: boolean;
    },
) {
  const query = props.fileQuery?.trim() ?? "";
  // One filtered list drives both the rows and the empty state.
  const folders = useIgnoredFolders(props.ignored);
  const ignoredItems = filterIgnoredItems(folders.items, query);
  const hasAnything = props.hasAnything || folders.items.length > 0;
  const noMatches =
    Boolean(query) &&
    ignoredItems.length === 0 &&
    !props.hasUnstaged &&
    !props.hasStaged &&
    !props.hasPRFiles &&
    !props.hasCommits &&
    !props.hasPRCommits &&
    !props.commitsInitialLoading;
  if (!hasAnything && !noMatches) return <NothingToShow {...props} />;
  // Keep the disclosure owner mounted while the no-match status is shown so
  // closing search restores the user's collapsed sections and directories.
  return (
    <>
      <ChangesPanelTimelineContent
        {...props}
        ignoredItems={ignoredItems}
        onToggleIgnored={folders.toggle}
      />
      <IgnoredListNotice listing={props.ignored?.listing} />
      {noMatches ? <NoMatchingFiles query={query} /> : null}
    </>
  );
}

export function changesBeforeLayoutKey(
  props: ChangesPanelBodyProps,
  workspaceBlocked: boolean | null | undefined,
) {
  return [
    workspaceBlocked ? (props.workspaceRestoration?.status ?? "blocked") : "ready",
    props.hasPRFiles,
    props.prFiles.length,
    props.hasUnstaged,
    props.hasStaged,
    // Membership only changes what renders when there is nothing to list. Every git status
    // update toggles it, so keep it out of the key while the working tree is shown.
    props.hasAnything || props.gitStatus.membershipReady,
  ].join(":");
}

export function ChangesPanelBody(props: ChangesPanelBodyProps) {
  const [scrollElement, setScrollElement] = useState<HTMLDivElement | null>(null);
  const filteredTimelineProps = useFilteredTimelineProps(props, props.fileQuery ?? "");
  const choice = useChangesViewChoice(filteredTimelineProps, props.rootOrder, props.contextKey);
  const activeSessionId = useAppStore((state) => state.tasks.activeSessionId);
  const workspaceRootFiles = useWorkspaceRootFiles(activeSessionId);
  const hasWorkspaceRootFiles =
    Boolean(workspaceRootFiles?.supported) && (workspaceRootFiles?.files.length ?? 0) > 0;
  useEffect(() => {
    const handleRootFocus = (event: Event) => {
      const detail = (
        event as CustomEvent<{ surface?: string; repositoryName?: string; trackerName?: string }>
      ).detail;
      if (detail?.surface !== "changes") return;
      const groups = document.querySelectorAll("[data-repository-name]");
      const target =
        Array.from(groups).find(
          (group) =>
            group.getAttribute("data-repository-name") === detail.repositoryName ||
            group.getAttribute("data-repository-name") === detail.trackerName,
        ) ?? (groups.length === 1 ? groups[0] : null);
      target?.scrollIntoView({ block: "nearest" });
    };
    window.addEventListener(ROOT_FOCUS_EVENT, handleRootFocus);
    return () => window.removeEventListener(ROOT_FOCUS_EVENT, handleRootFocus);
  }, []);
  const workspaceBlocked =
    props.workspaceRestoration && props.workspaceRestoration.status !== "ready";
  const beforeLayoutKey = changesBeforeLayoutKey(props, workspaceBlocked);
  return (
    <PanelBody
      padding={false}
      scroll={false}
      className="flex flex-col overflow-hidden md:p-2.5 md:has-[[data-grouped-by-root=true]]:pt-0"
    >
      {choice.visible && <ChangesViewPicker choice={choice} fallbackFocus={scrollElement} />}
      <ComparisonTargetNotice
        comparisonTargets={props.comparisonTargets}
        comparisonUnavailable={props.comparisonUnavailable}
      />
      <div
        ref={setScrollElement}
        tabIndex={-1}
        className="flex-1 min-h-0 overflow-y-auto overflow-x-hidden [--changes-gutter:0.5rem] md:[--changes-gutter:0.625rem] md:-mx-2.5 px-[var(--changes-gutter)] max-md:pb-2"
        data-testid="changes-panel-scroll-owner"
      >
        {workspaceBlocked && !props.hasAnything ? (
          <WorkspaceUnavailable
            restoration={props.workspaceRestoration}
            onRetry={props.onRestoreWorkspace}
            retryDisabled={props.restoreWorkspaceDisabled}
            contentKind="changes"
          />
        ) : (
          <>
            {workspaceBlocked && (
              <WorkspaceUnavailable
                restoration={props.workspaceRestoration}
                onRetry={props.onRestoreWorkspace}
                retryDisabled={props.restoreWorkspaceDisabled}
                compact
                contentKind="changes"
              />
            )}
            <ChangesPanelTimeline
              key={props.contextKey}
              {...props}
              {...filteredTimelineProps}
              unstagedFiles={choice.unstagedFiles}
              stagedFiles={choice.stagedFiles}
              view={choice.view}
              hasWorkspaceRootFiles={hasWorkspaceRootFiles}
              isLoading={workspaceBlocked ? false : props.isLoading}
              scrollElement={scrollElement}
              beforeLayoutKey={beforeLayoutKey}
            />
            {!workspaceBlocked && (
              <ChangesPanelRootFiles
                contextKey={props.contextKey}
                listing={workspaceRootFiles}
                sessionId={activeSessionId}
                onEditFile={props.onEditFile}
              />
            )}
          </>
        )}
      </div>
      <ReviewProgressBar
        reviewedCount={props.reviewedCount}
        totalFileCount={props.totalFileCount}
        onOpenReview={props.onOpenReview}
      />
      <ChangesPanelDialogsSection
        dialogs={props.dialogs}
        isLoading={props.isLoading}
        workspaceBlocked={Boolean(workspaceBlocked)}
      />
    </PanelBody>
  );
}
