"use client";

import { useCallback, useEffect, useRef, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { TabsContent } from "@kandev/ui/tabs";
import { PageShell } from "@/components/page-shell";
import { useAppStore } from "@/components/state-provider";
import { usePathname, useRouter, useSearchParams } from "@/lib/routing/client-router";
import {
  selectAttentionCount,
  hasPRAttentionProblem,
  selectAttentionTruncated,
  selectPRAttention,
} from "@/lib/needs-you-inbox/attention-count";
import {
  selectInboxHiddenCount,
  selectInboxHiddenItems,
  selectInboxHiddenSources,
  selectInboxHiddenStatus,
  selectInboxItems,
  selectInboxLastAppliedOk,
  selectInboxSources,
  selectInboxStatus,
} from "@/lib/state/slices/inbox/selectors";
import {
  selectInboxHistoryBundles,
  selectInboxHistoryCount,
  selectInboxHistoryHasMore,
  selectInboxHistoryIsLoadingMore,
  selectInboxHistoryLoadMoreError,
  selectInboxHistoryStatus,
} from "@/lib/state/slices/inbox-history/selectors";
import {
  useInboxHistoryController,
  type InboxHistoryController,
} from "@/hooks/domains/inbox-history/use-inbox-history-controller";
import { useInboxUpdatesController } from "@/hooks/domains/inbox/use-inbox-updates-controller";
import { InboxHistoryList } from "@/components/inbox-history/inbox-history-list";
import { InboxHistoryEmptyState } from "@/components/inbox-history/inbox-history-empty-state";
import { InboxHistoryErrorState } from "@/components/inbox-history/inbox-history-error-state";
import { InboxItemRows } from "@/components/needs-you-inbox/inbox-item-rows";
import { InboxMessage } from "@/components/needs-you-inbox/inbox-message";
import { InboxUpdatesPanel } from "@/components/needs-you-inbox/inbox-updates-panel";
import { InboxTabStrip } from "@/components/needs-you-inbox/inbox-tab-strip";
import { NeedsYouInboxErrorState } from "@/components/needs-you-inbox/needs-you-inbox-error-state";
import { PRAttentionStatusNotice } from "@/components/needs-you-inbox/pr-attention-status-notice";
import { hasScope, SCOPE } from "@/lib/types/team-access";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { buildInboxTabHref, resolveInboxTab, type InboxTab } from "@/lib/failed-inbox/inbox-tab";
import type { InboxUpdateItem } from "@/lib/types/inbox";

type ViewMode = "error" | "loading" | "empty" | "list";

function resolveViewMode(
  status: string,
  count: number,
  hasMore: boolean,
  lastAppliedOk: boolean,
  hasWorkspace: boolean,
): ViewMode {
  if (!hasWorkspace) return "empty";
  if ((status === "loading" || status === "idle") && !lastAppliedOk) return "loading";
  if (status === "error" || (count === 0 && hasMore)) return "error";
  return count === 0 ? "empty" : "list";
}

function resolveHistoryViewMode(status: string, count: number, hasMore: boolean): ViewMode {
  if (status === "error" || (count === 0 && hasMore)) return "error";
  if (status === "loading" && count === 0) return "loading";
  return count === 0 ? "empty" : "list";
}

function sourceNotices(sources: Record<string, { status: string }>, t: (key: string) => string) {
  return Object.entries(sources)
    .filter(([, source]) => source.status !== "ok")
    .map(([source]) => t(`needsYouInbox:sources.${source}`));
}

function SourceNotices({
  sources,
  onRetry,
}: {
  sources: Record<string, { status: string }>;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  const names = sourceNotices(sources, t);
  if (names.length === 0) return null;
  return (
    <div
      className="flex flex-wrap items-center gap-x-2 px-2.5 text-xs text-muted-foreground"
      data-testid="inbox-source-status"
    >
      <div role="status">
        {names.map((name) => (
          <p key={name}>{t("needsYouInbox:sourceUnavailable", { source: name })}</p>
        ))}
      </div>
      <RetryButton onRetry={onRetry} />
    </div>
  );
}

/** One read failed while the rows of the other read stay usable. */
function PartialFailureNotice({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation();
  return (
    <div
      className="flex flex-wrap items-center gap-x-2 px-2.5 text-xs text-muted-foreground"
      data-testid="inbox-partial-failure"
    >
      <p role="status">{t("needsYouInbox:partialLoadFailed")}</p>
      <RetryButton onRetry={onRetry} />
    </div>
  );
}

function RetryButton({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation();
  return (
    <Button type="button" variant="outline" className="cursor-pointer" onClick={onRetry}>
      {t("needsYouInbox:retry")}
    </Button>
  );
}

function InboxEmptyState({ snoozedCount }: { snoozedCount: number }) {
  const { t } = useTranslation();
  return (
    <InboxMessage testId="inbox-empty">
      {snoozedCount > 0
        ? t("needsYouInbox:emptyWithSnoozed", { count: snoozedCount })
        : t("needsYouInbox:emptyAllClear")}
    </InboxMessage>
  );
}

function InboxLoading() {
  const { t } = useTranslation();
  return (
    <p className="px-2.5 text-sm text-muted-foreground" role="status" aria-live="polite">
      {t("common:loading")}
    </p>
  );
}

function InboxHistoryTabContent({ controller }: { controller: InboxHistoryController }) {
  const status = useAppStore(selectInboxHistoryStatus);
  const bundles = useAppStore(selectInboxHistoryBundles);
  const hasMore = useAppStore(selectInboxHistoryHasMore);
  const isLoadingMore = useAppStore(selectInboxHistoryIsLoadingMore);
  const loadMoreError = useAppStore(selectInboxHistoryLoadMoreError);
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const viewMode = resolveHistoryViewMode(status, bundles.length, hasMore);
  const retry = useCallback(() => {
    if (workspaceId) void controller.refresh(workspaceId);
  }, [controller, workspaceId]);
  const loadNextPage = useCallback(() => {
    if (workspaceId) void controller.loadMore(workspaceId);
  }, [controller, workspaceId]);

  if (viewMode === "error") return <InboxHistoryErrorState onRetry={retry} />;
  if (viewMode === "loading") return <InboxLoading />;
  if (viewMode === "empty") return <InboxHistoryEmptyState />;
  return (
    <InboxHistoryList
      bundles={bundles}
      hasMore={hasMore}
      isLoadingMore={isLoadingMore}
      loadMoreError={loadMoreError}
      onLoadMore={loadNextPage}
    />
  );
}

function PRStatus({ workspaceId }: { workspaceId: string | null }) {
  const pr = useAppStore(selectPRAttention);
  const identity = useAppStore((s) => `${s.auth.mode}|${s.auth.user?.id ?? ""}`);
  const canManage = useAppStore((s) =>
    hasScope(
      s.workspaces.items.find((w) => w.id === s.workspaces.activeId)?.scopes,
      SCOPE.workspaceManage,
    ),
  );
  const retry = useAppStore((s) => s.requestPRAttentionRetry);
  if (!workspaceId || !hasPRAttentionProblem(pr)) return null;
  return (
    <PRAttentionStatusNotice
      entry={pr}
      identity={identity}
      workspaceId={workspaceId}
      canManage={canManage}
      onRetry={retry}
    />
  );
}

/** Never claims an empty Inbox while a source failed or its status is unknown. */
function NeedsYouEmptyContent({
  sourcesRead,
  hasWorkspace,
  snoozedCount,
}: {
  sourcesRead: boolean;
  hasWorkspace: boolean;
  snoozedCount: number;
}) {
  const { t } = useTranslation();
  const pr = useAppStore(selectPRAttention);
  if (!hasWorkspace) return <InboxEmptyState snoozedCount={snoozedCount} />;
  if (!sourcesRead || hasPRAttentionProblem(pr)) return null;
  if (pr.complete) return <InboxEmptyState snoozedCount={snoozedCount} />;
  const firstRead = pr.status === "idle" || (pr.status === "loading" && pr.generation <= 1);
  if (firstRead) return <InboxLoading />;
  return (
    <InboxMessage testId="inbox-status-unknown">{t("needsYouInbox:emptyUnknown")}</InboxMessage>
  );
}

function NeedsYouTabContent({
  items,
  sources,
  status,
  lastAppliedOk,
  hasMore,
  snoozedCount,
  retry,
  onChanged,
  allocationRef,
}: {
  items: ReturnType<typeof selectInboxItems>;
  sources: ReturnType<typeof selectInboxSources>;
  status: string;
  lastAppliedOk: boolean;
  hasMore: boolean;
  snoozedCount: number;
  retry: () => void;
  onChanged: () => void;
  allocationRef: RefObject<HTMLDivElement | null>;
}) {
  const { t } = useTranslation();
  const activeWorkspace = useAppStore((state) => state.workspaces.activeId !== null);
  const pr = useAppStore(selectPRAttention);
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const requestMore = useAppStore((state) => state.requestPRAttentionLoadMore);
  const count = items.length + pr.tasks.length;
  const viewMode = resolveViewMode(
    status,
    count,
    hasMore || pr.hasMore,
    lastAppliedOk,
    activeWorkspace,
  );
  return (
    <div className="space-y-4">
      <SourceNotices sources={sources} onRetry={retry} />
      <PRStatus workspaceId={activeWorkspaceId} />
      {viewMode === "error" &&
        (count > 0 ? (
          <PartialFailureNotice onRetry={retry} />
        ) : (
          <NeedsYouInboxErrorState onRetry={retry} />
        ))}
      {viewMode === "loading" && <InboxLoading />}
      {viewMode === "empty" && (
        <NeedsYouEmptyContent
          sourcesRead={Object.values(sources).every((source) => source.status === "ok")}
          hasWorkspace={activeWorkspace}
          snoozedCount={snoozedCount}
        />
      )}
      {count > 0 && (
        <InboxItemRows
          items={items}
          prTasks={pr.tasks}
          allocationRef={allocationRef}
          onChanged={onChanged}
        />
      )}
      {pr.loadMoreError && (
        <p role="alert" className="px-2.5 text-xs text-destructive">
          {t("needsYouInbox:pr.loadMoreError")}
        </p>
      )}
      {pr.hasMore && (
        <Button
          type="button"
          variant="outline"
          className={controlSizingClassName("standard", "cursor-pointer")}
          disabled={pr.loadingMore}
          onClick={requestMore}
        >
          {t("needsYouInbox:pr.loadMore")}
        </Button>
      )}
    </div>
  );
}

function SnoozedTabContent({
  items,
  prTasks,
  sources,
  status,
  onRetry,
  onChanged,
}: {
  items: ReturnType<typeof selectInboxHiddenItems>;
  prTasks: ReturnType<typeof selectPRAttention>["hiddenTasks"];
  sources: ReturnType<typeof selectInboxHiddenSources>;
  status: string;
  onRetry: () => void;
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  const prStatus = useAppStore(
    (state) =>
      state.prAttention.byWorkspaceId[state.workspaces.activeId ?? ""]?.hiddenStatus ?? "idle",
  );
  const prHasMore = useAppStore(
    (state) =>
      state.prAttention.byWorkspaceId[state.workspaces.activeId ?? ""]?.hiddenHasMore ?? false,
  );
  const prLoadingMore = useAppStore(
    (state) =>
      state.prAttention.byWorkspaceId[state.workspaces.activeId ?? ""]?.hiddenLoadingMore ?? false,
  );
  const prLoadMoreError = useAppStore(
    (state) =>
      state.prAttention.byWorkspaceId[state.workspaces.activeId ?? ""]?.hiddenLoadMoreError ??
      false,
  );
  const requestMore = useAppStore((state) => state.requestPRAttentionHiddenLoadMore);
  const count = items.length + prTasks.length;
  const failed = status === "error" || prStatus === "error";
  const loading = [status, prStatus].some((read) => read === "idle" || read === "loading");
  if (failed && count === 0) {
    return (
      <div className="flex flex-wrap items-center gap-2 px-2.5">
        <p className="text-sm text-destructive" role="alert">
          {t("needsYouInbox:snoozedLoadFailed")}
        </p>
        <RetryButton onRetry={onRetry} />
      </div>
    );
  }
  if (loading && count === 0) return <InboxLoading />;
  return (
    <div className="space-y-4">
      {failed && <PartialFailureNotice onRetry={onRetry} />}
      <SourceNotices sources={sources} onRetry={onRetry} />
      {count === 0 && !prHasMore ? (
        <InboxMessage testId="inbox-snoozed-empty">{t("needsYouInbox:snoozedEmpty")}</InboxMessage>
      ) : (
        <InboxItemRows items={items} prTasks={prTasks} hidden onChanged={onChanged} />
      )}
      {prLoadMoreError && (
        <p role="alert" className="px-2.5 text-xs text-destructive">
          {t("needsYouInbox:pr.loadMoreError")}
        </p>
      )}
      {prHasMore && (
        <Button
          type="button"
          variant="outline"
          className={controlSizingClassName("standard", "cursor-pointer")}
          disabled={prLoadingMore}
          onClick={requestMore}
          data-testid="pr-attention-hidden-load-more"
        >
          {t("needsYouInbox:pr.loadMore")}
        </Button>
      )}
    </div>
  );
}

function useInboxPageActions(selectedTab: InboxTab) {
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const router = useRouter();
  const retryInbox = useAppStore((state) => state.requestInboxRetry);
  const retryPR = useAppStore((state) => state.requestPRAttentionRetry);
  const refreshInbox = useAppStore((state) => state.bumpInboxRefreshTick);
  const refreshPR = useAppStore((state) => state.bumpPRAttentionRefreshTick);
  const refreshHidden = useAppStore((state) => state.requestHiddenInboxRefresh);
  const refreshHiddenPR = useAppStore((state) => state.requestPRAttentionHiddenRefresh);

  const retryHidden = useCallback(() => {
    refreshHidden();
    refreshHiddenPR();
  }, [refreshHidden, refreshHiddenPR]);
  useEffect(() => {
    if (selectedTab === "snoozed") retryHidden();
  }, [selectedTab, retryHidden]);

  const retry = useCallback(() => {
    retryInbox();
    retryPR();
  }, [retryInbox, retryPR]);
  const onChanged = useCallback(() => {
    refreshInbox();
    refreshPR();
    retryHidden();
  }, [retryHidden, refreshInbox, refreshPR]);
  const selectTab = useCallback(
    (tab: InboxTab) => router.replace(buildInboxTabHref(pathname, tab, searchParams)),
    [router, pathname, searchParams],
  );
  return { retry, retryHidden, onChanged, selectTab };
}

type InboxUpdatesController = ReturnType<typeof useInboxUpdatesController>;

function InboxUpdatesActions({
  items,
  controller,
}: {
  items: InboxUpdateItem[];
  controller: InboxUpdatesController;
}) {
  const { t } = useTranslation();
  if (controller.status !== "ready" || items.length === 0) return undefined;
  return (
    <Button
      type="button"
      variant="outline"
      className={controlSizingClassName("standard", "ml-auto cursor-pointer")}
      disabled={controller.actionPending}
      onClick={() => void controller.markRead(items)}
      data-testid="inbox-updates-mark-all"
    >
      {t("needsYouInbox:updatesMarkAllRead")}
    </Button>
  );
}

function InboxUpdatesTabContent({
  items,
  activeWorkspaceId,
  controller,
}: {
  items: InboxUpdateItem[];
  activeWorkspaceId: string | null;
  controller: InboxUpdatesController;
}) {
  return (
    <InboxUpdatesPanel
      items={items}
      status={controller.status}
      actionPending={controller.actionPending}
      actionError={controller.actionError}
      onRetry={() => {
        if (activeWorkspaceId) void controller.refresh(activeWorkspaceId);
      }}
      onMarkRead={(updates) => void controller.markRead(updates)}
    />
  );
}

export function NeedsYouInboxPageClient() {
  const { t } = useTranslation();
  const contentRef = useRef<HTMLDivElement>(null);
  const searchParams = useSearchParams();
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const selectedTab = resolveInboxTab(searchParams);
  const inboxItems = useAppStore(selectInboxItems);
  const hiddenItems = useAppStore(selectInboxHiddenItems);
  const inboxSources = useAppStore(selectInboxSources);
  const hiddenSources = useAppStore(selectInboxHiddenSources);
  const inboxStatus = useAppStore(selectInboxStatus);
  const hiddenStatus = useAppStore(selectInboxHiddenStatus);
  const lastAppliedOk = useAppStore(selectInboxLastAppliedOk);
  const taskHiddenCount = useAppStore(selectInboxHiddenCount);
  const historyCount = useAppStore(selectInboxHistoryCount);
  const pr = useAppStore(selectPRAttention);
  const historyController = useInboxHistoryController();
  const updatesController = useInboxUpdatesController();
  const attentionCount = useAppStore(selectAttentionCount);
  const attentionTruncated = useAppStore(selectAttentionTruncated);
  const snoozedCount = taskHiddenCount + pr.hiddenTotal;
  const snoozedTruncated =
    Object.values(hiddenSources).some((source) => source.has_more) || pr.hiddenHasMore;
  const prTaskIDs = new Set(pr.tasks.map((task) => task.task_id));
  const updateItems = (updatesController.page?.items ?? []).filter(
    (item) => !prTaskIDs.has(item.task_id),
  );
  const updatesCount = updatesController.status === "ready" ? updateItems.length : undefined;
  const { retry, retryHidden, onChanged, selectTab } = useInboxPageActions(selectedTab);

  return (
    <PageShell
      title={t("sidebar:inbox")}
      contentClassName="px-2 py-3 md:px-6 md:py-5"
      contentRef={contentRef}
    >
      <div className="mx-auto w-full max-w-[880px]">
        <InboxTabStrip
          selectedTab={selectedTab}
          onSelectTab={selectTab}
          needsYouCount={attentionCount}
          needsYouHasMore={attentionTruncated}
          snoozedCount={snoozedCount}
          snoozedTruncated={snoozedTruncated}
          historyCount={historyCount}
          updatesCount={updatesCount}
          updatesHasMore={updatesController.page?.has_more ?? false}
          updatesStatus={updatesController.status}
          updatesActions={
            <InboxUpdatesActions items={updateItems} controller={updatesController} />
          }
        >
          <TabsContent value="needs-you">
            <NeedsYouTabContent
              items={inboxItems}
              sources={inboxSources}
              status={inboxStatus}
              lastAppliedOk={lastAppliedOk}
              hasMore={Object.values(inboxSources).some((source) => source.has_more)}
              snoozedCount={snoozedCount}
              retry={retry}
              onChanged={onChanged}
              allocationRef={contentRef}
            />
          </TabsContent>
          <TabsContent value="snoozed">
            <SnoozedTabContent
              items={hiddenItems}
              prTasks={pr.hiddenTasks}
              sources={hiddenSources}
              status={hiddenStatus}
              onRetry={retryHidden}
              onChanged={onChanged}
            />
          </TabsContent>
          <TabsContent value="history">
            <InboxHistoryTabContent controller={historyController} />
          </TabsContent>
          <InboxUpdatesTabContent
            items={updateItems}
            activeWorkspaceId={activeWorkspaceId}
            controller={updatesController}
          />
        </InboxTabStrip>
      </div>
    </PageShell>
  );
}
