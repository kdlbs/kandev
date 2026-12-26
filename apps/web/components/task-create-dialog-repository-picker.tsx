"use client";

import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useTaskRepositoryOrder } from "./task-repository-order-context";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { IconFolderPlus, IconPlus, IconRefresh } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useTaskCreateDialogPopoverContainer } from "@/hooks/use-task-create-dialog-popover-container";
import {
  isPlainEnter,
  movePickerFocus,
  RepositoryPickerResultsViewport,
} from "@/components/picker-controls";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import type { TaskRepoRow } from "./task-create-dialog-types";
import type { Branch, LocalRepository, Repository } from "@/lib/types/http";
import { useOptionalAppStore, useOptionalAppStoreApi } from "@/components/state-provider";
import {
  ensureRepositoryRecentUseLoaded,
  type RepositoryRecentUseState,
} from "@/lib/repository-recent-use";
import {
  useRepositoryCloneSource,
  type RepositoryCloneSourceState,
} from "@/hooks/domains/repositories/use-repository-clone-source";
import { repositoryErrorState } from "./task-create-dialog-repository-picker-errors";
import type {
  RemoteRepository,
  RemoteRepositoryProvider,
  UseRemoteRepositoriesResult,
} from "@/hooks/domains/integrations/use-remote-repositories";
import {
  looksLikeURL,
  looksLikeSupportedRemoteURL,
} from "@/components/workspace-source-picker/remote-url";
import { parseGitHubAnyUrl } from "@/hooks/domains/github/use-pr-info-by-url";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";
import {
  RepositorySourceUnavailableNotice,
  RepositorySourceTabs,
  SourceFilter,
  useRepositoryPickerSource,
  type RepositorySource,
} from "@/components/task-create-dialog-repository-picker-source";
import {
  LocalChoiceList,
  RemoteChoiceList,
  UnifiedChoiceList,
  SourceErrors,
  type RepositoryPickerLocalChoice,
} from "@/components/task-create-dialog-repository-picker-results";
import {
  rankRepositoryPickerChoices,
  type RepositoryPickerChoice,
} from "./task-create-dialog-repository-picker-ranking";

export type LocalRepositoryChoice = {
  repositoryId?: string;
  localPath?: string;
  defaultBranch?: string;
  checkoutSource?: "remote_origin";
  expectedOrigin?: string;
  remoteBranches?: Branch[];
};

function repositoryPickerClassName(fillHeight?: boolean) {
  return cn("flex min-h-0 min-w-0 flex-col", fillHeight && "flex-1");
}

const EMPTY_REPOSITORY_RECENT_USE: RepositoryRecentUseState = { records: {}, loaded: false };

export type RepositoryPickerProps = {
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  selectedLocalRows?: TaskRepoRow[];
  accessible: UseRemoteRepositoriesResult;
  workspaceId?: string | null;
  remoteOriginMode?: boolean;
  /** Fills a flex-constrained sheet so only the results viewport scrolls. */
  fillHeight?: boolean;
  /** Workspace or task scope used to remember the last eligible source tab. */
  scopeKey?: string;
  combinedSources?: boolean;
  onSelectLocal: (choice: LocalRepositoryChoice) => void;
  onSelectRemote: (repository: RemoteRepository) => void;
  onPasteRemote: (url: string) => void;
  onRefresh: () => void;
  refreshing?: boolean;
  onCreateRepository?: () => void;
};

/**
 * Source picker shared by desktop popovers and the phone repository drawer.
 * Task creation combines eligible sources. Standalone pickers retain scoped tabs.
 */
function useRepositoryChoices(
  {
    accessible,
    repositories,
    discoveredRepositories,
    selectedLocalRows,
    onRefresh: refreshSources,
    workspaceId,
    remoteOriginMode,
  }: RepositoryPickerProps,
  query: string,
  activeSource: RepositorySource,
  providerIds: RemoteRepositoryProvider[],
) {
  const { order, refresh, sortMenu } = useTaskRepositoryOrder();
  const onRefresh = () => {
    refresh();
    refreshSources();
  };
  const { search } = accessible;

  useEffect(() => {
    search(query);
  }, [query, search]);

  const store = useOptionalAppStoreApi();
  const recentUse = useOptionalAppStore(
    (state) => state.repositoryRecentUse,
    EMPTY_REPOSITORY_RECENT_USE,
  );
  useEffect(() => {
    if (store && workspaceId) void ensureRepositoryRecentUseLoaded(store);
  }, [store, workspaceId]);
  const rankedChoices = useMemo(
    () =>
      rankRepositoryPickerChoices({
        order,
        repositories,
        discoveredRepositories,
        remoteRepositories: accessible.repos,
        activeSource,
        readyProviderIds: providerIds,
        query,
        userRecentRepositoryIds: workspaceId
          ? recentUse.records[workspaceId]?.repositoryIds
          : undefined,
        selectedLocalRows,
      }),
    [
      accessible.repos,
      activeSource,
      discoveredRepositories,
      providerIds,
      order,
      query,
      recentUse.records,
      repositories,
      selectedLocalRows,
      workspaceId,
    ],
  );
  const localChoices = rankedChoices.filter(
    (choice): choice is Extract<RepositoryPickerChoice, { kind: "local" }> =>
      choice.kind === "local",
  );
  const remoteChoices = rankedChoices.flatMap((choice) =>
    choice.kind === "remote" ? [choice.repository] : [],
  );
  const cloneSourceCandidates = useMemo(
    () =>
      localChoices.map((choice) => ({
        key: choice.key,
        repositoryId: choice.choice.repositoryId,
        localPath: choice.choice.localPath,
      })),
    [localChoices],
  );
  const cloneSources = useRepositoryCloneSource(
    workspaceId ?? null,
    cloneSourceCandidates,
    Boolean(remoteOriginMode && (!activeSource || activeSource === "local")),
  );
  return { localChoices, remoteChoices, rankedChoices, cloneSources, sortMenu, onRefresh };
}

function usePickerResultFocus(
  inputRef: React.RefObject<HTMLInputElement | null>,
  resultsRef: React.RefObject<HTMLDivElement | null>,
) {
  const focused = useRef<HTMLElement | null>(null);
  useLayoutEffect(() => {
    const row = focused.current;
    if (row && document.activeElement === document.body) {
      (row.isConnected ? row : inputRef.current)?.focus();
    }
  });
  return {
    onFocus(event: React.FocusEvent<HTMLDivElement>) {
      focused.current = resultsRef.current?.contains(event.target) ? event.target : null;
    },
    onBlur(event: React.FocusEvent<HTMLDivElement>) {
      if (event.relatedTarget) focused.current = null;
    },
  };
}

export function RepositoryPicker(props: RepositoryPickerProps) {
  const {
    accessible,
    remoteOriginMode,
    scopeKey,
    combinedSources = false,
    onSelectLocal,
    onSelectRemote,
    onPasteRemote,
    refreshing = false,
    onCreateRepository,
  } = props;
  const mobile = useTouchDrawer();
  const [query, setQuery] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  const resultsRef = useRef<HTMLDivElement>(null);
  const { onFocus, onBlur } = usePickerResultFocus(inputRef, resultsRef);
  const providerIds = useReadyProviderIds(accessible);
  const { activeSource, unavailableProvider, selectSource } = useRepositoryPickerSource(
    providerIds,
    scopeKey,
    combinedSources,
  );
  const matchesURL = accessible.matchesURL ?? looksLikeSupportedRemoteURL;
  const { localChoices, remoteChoices, rankedChoices, cloneSources, sortMenu, onRefresh } =
    useRepositoryChoices(props, query, activeSource, providerIds);
  const errorState = repositoryErrorState(activeSource, accessible.sourceErrors, providerIds);
  const isRefreshing = refreshing || accessible.loading;
  const commitURL = () => commitRemoteURL(query, matchesURL, onPasteRemote, () => setQuery(""));
  const sourceFilter = combinedSources ? (
    <SourceFilter
      sheet={props.fillHeight}
      source={activeSource}
      providers={providerIds}
      onSelect={selectSource}
    />
  ) : undefined;
  const refreshRepositories = () => refreshRepositoryPicker(cloneSources.refresh, onRefresh);
  return (
    <div
      className={repositoryPickerClassName(props.fillHeight)}
      data-testid="task-repository-picker"
      onFocus={onFocus}
      onBlur={onBlur}
      onKeyDown={movePickerFocus}
    >
      {unavailableProvider ? <RepositorySourceUnavailableNotice onRefresh={onRefresh} /> : null}
      {!combinedSources && (
        <RepositorySourceTabs
          activeSource={activeSource}
          providerIds={providerIds}
          onSelect={selectSource}
        />
      )}
      <RepositoryPickerSearch
        sortMenu={sortMenu}
        sourceFilter={sourceFilter}
        activeSource={activeSource}
        query={query}
        inputRef={inputRef}
        matchesURL={matchesURL}
        isRefreshing={isRefreshing}
        onQueryChange={setQuery}
        onCommitURL={commitURL}
        onRefresh={onRefresh}
        onCreateRepository={onCreateRepository}
      />
      {!activeSource && (
        <SourceErrors
          errors={accessible.sourceErrors}
          providers={providerIds}
          onRetry={onRefresh}
        />
      )}
      <RepositoryPickerResults
        resultsRef={resultsRef}
        activeSource={activeSource}
        combinedSources={combinedSources}
        mobile={mobile}
        fillHeight={Boolean(props.fillHeight)}
        rankedChoices={rankedChoices}
        localChoices={localChoices}
        cloneSourceStates={cloneSources.states}
        remoteOriginMode={remoteOriginMode}
        remoteChoices={remoteChoices}
        loading={activeSource !== "local" && accessible.loading}
        error={errorState.activeError}
        sourceFailed={errorState.sourceFailed}
        onSelectLocal={onSelectLocal}
        onSelectRemote={onSelectRemote}
        onRefresh={refreshRepositories}
      />
      {combinedSources && onCreateRepository && (
        <CreateRepositoryAction onClick={onCreateRepository} />
      )}
    </div>
  );
}

function CreateRepositoryAction({ onClick }: { onClick: () => void }) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      className="flex min-h-11 cursor-pointer items-center gap-2 border-t px-3 text-xs hover:bg-muted sm:min-h-9 [@media(pointer:coarse)]:!min-h-11"
      onClick={onClick}
      data-testid="create-local-repository-button"
    >
      <IconFolderPlus className="size-4" />
      {t("task:createNewRepository")}
    </button>
  );
}

type RepositoryPickerSearchProps = {
  activeSource: RepositorySource;
  sortMenu: React.ReactNode;
  sourceFilter?: React.ReactNode;
  query: string;
  inputRef: React.RefObject<HTMLInputElement | null>;
  matchesURL: (url: string) => boolean;
  isRefreshing: boolean;
  onQueryChange: (value: string) => void;
  onCommitURL: () => boolean;
  onRefresh: () => void;
  onCreateRepository?: () => void;
};

function RepositoryPickerSearch({
  sortMenu,
  sourceFilter,
  activeSource,
  query,
  inputRef,
  matchesURL,
  isRefreshing,
  onQueryChange,
  onCommitURL,
  onRefresh,
  onCreateRepository,
}: RepositoryPickerSearchProps) {
  const { t } = useTranslation();
  const supportsURL = isSupportedRemoteURL(query.trim(), matchesURL);
  return (
    <>
      <div className="repository-search flex items-center gap-2 px-2 pt-2">
        <input
          ref={inputRef}
          autoFocus
          value={query}
          onChange={(event) => onQueryChange(event.target.value)}
          onPaste={(event) => {
            const pasted = event.clipboardData.getData("text");
            if (isSupportedRemoteURL(pasted.trim(), matchesURL)) {
              event.preventDefault();
              onQueryChange(pasted);
            }
          }}
          onKeyDown={(event) => {
            if (isPlainEnter(event) && (onCommitURL() || looksLikeURL(query.trim()))) {
              event.preventDefault();
            }
          }}
          placeholder={
            sourceFilter || activeSource === "local"
              ? t("task:searchRepositoriesOrPasteURL")
              : t("task:searchRepositoriesOrPasteARemote")
          }
          aria-label={t("task:repositoryPickerSearch")}
          data-testid="task-repository-picker-input"
          data-picker-input=""
          className={controlSizingClassName(
            "standard",
            "min-w-0 flex-1 text-ellipsis rounded-md border border-border/60 bg-muted/30 px-2 text-xs outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/35",
          )}
        />
        {sourceFilter}
        {sortMenu}
        <Button
          type="button"
          variant="ghost"
          size="icon"
          onClick={() => {
            if (!isRefreshing) onRefresh();
          }}
          aria-disabled={isRefreshing || undefined}
          aria-label={t("task:refreshRepositories")}
          data-testid="task-repository-picker-refresh"
          className="aria-disabled:opacity-50"
        >
          <IconRefresh className={cn("size-3.5", isRefreshing && "animate-spin")} />
        </Button>
        {onCreateRepository && !sourceFilter ? (
          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={onCreateRepository}
            aria-label={t("task:createNewRepository")}
            data-testid="create-local-repository-button"
          >
            <IconFolderPlus className="size-3.5" />
          </Button>
        ) : null}
      </div>
      {supportsURL ? (
        <button
          type="button"
          onClick={onCommitURL}
          data-testid="task-repository-paste-url"
          className="mx-2 mt-1 min-h-11 rounded-md px-2 text-left text-xs text-primary hover:bg-muted sm:min-h-8"
        >
          {t("task:pasteRepositoryUrl")}
        </button>
      ) : null}
    </>
  );
}

function repositoryPickerResultsClassName(mobile: boolean, fillHeight: boolean) {
  if (fillHeight) return "flex-1 py-0";
  return mobile
    ? "shrink max-h-[45dvh]"
    : "shrink min-h-[140px] max-h-[min(360px,calc(100vh-16rem))]";
}

function RepositoryPickerResults({
  resultsRef,
  activeSource,
  combinedSources,
  mobile,
  fillHeight,
  rankedChoices,
  localChoices,
  cloneSourceStates,
  remoteOriginMode,
  remoteChoices,
  loading,
  error,
  sourceFailed,
  onSelectLocal,
  onSelectRemote,
  onRefresh,
}: {
  resultsRef: React.RefObject<HTMLDivElement | null>;
  activeSource: RepositorySource;
  combinedSources: boolean;
  mobile: boolean;
  fillHeight: boolean;
  rankedChoices: RepositoryPickerChoice[];
  localChoices: RepositoryPickerLocalChoice[];
  cloneSourceStates: Record<string, RepositoryCloneSourceState>;
  remoteOriginMode?: boolean;
  remoteChoices: RemoteRepository[];
  loading: boolean;
  error?: Error;
  sourceFailed: boolean;
  onSelectLocal: (choice: LocalRepositoryChoice) => void;
  onSelectRemote: (repository: RemoteRepository) => void;
  onRefresh: () => void;
}) {
  return (
    <RepositoryPickerResultsViewport
      viewportRef={resultsRef}
      className={repositoryPickerResultsClassName(mobile, fillHeight)}
      testId="task-repository-picker-results"
    >
      {combinedSources ? (
        <UnifiedChoiceList
          choices={rankedChoices}
          cloneSourceStates={cloneSourceStates}
          remoteOriginMode={remoteOriginMode}
          loading={loading}
          error={error}
          sourceFailed={sourceFailed}
          onSelectLocal={onSelectLocal}
          onSelectRemote={onSelectRemote}
          onRetry={onRefresh}
        />
      ) : (
        <>
          {(activeSource === "local" || (!activeSource && localChoices.length > 0)) && (
            <LocalChoiceList
              choices={localChoices}
              cloneSourceStates={cloneSourceStates}
              remoteOriginMode={remoteOriginMode}
              onSelect={onSelectLocal}
            />
          )}
          {activeSource !== "local" &&
          (activeSource || remoteChoices.length || !localChoices.length || loading) ? (
            <RemoteChoiceList
              repositories={remoteChoices}
              loading={loading}
              error={error}
              onPick={onSelectRemote}
              onRetry={onRefresh}
            />
          ) : null}
        </>
      )}
    </RepositoryPickerResultsViewport>
  );
}

export type AddRepositoryPickerProps = RepositoryPickerProps & {
  onClose?: () => void;
  onOpen?: () => void;
};

/** Opens the same repository picker as a desktop popover or a phone drawer. */
export function AddRepositoryPicker({ onClose, onOpen, ...props }: AddRepositoryPickerProps) {
  const { t } = useTranslation();
  const mobile = useTouchDrawer();
  const [open, setOpen] = useState(false);
  const portalContainer = useTaskCreateDialogPopoverContainer();
  const close = () => {
    setOpen(false);
    onClose?.();
  };
  const picker = (
    <RepositoryPicker
      {...props}
      onSelectLocal={(choice) => {
        props.onSelectLocal(choice);
        close();
      }}
      onSelectRemote={(repository) => {
        props.onSelectRemote(repository);
        close();
      }}
      onPasteRemote={(url) => {
        props.onPasteRemote(url);
        close();
      }}
      onCreateRepository={
        props.onCreateRepository
          ? () => {
              props.onCreateRepository?.();
              close();
            }
          : undefined
      }
    />
  );
  const trigger = (
    <button
      type="button"
      onClick={() => {
        onOpen?.();
        setOpen(true);
      }}
      aria-label={t("task:addRepository")}
      data-testid="add-repository"
      className="inline-flex min-h-11 items-center justify-center gap-1.5 rounded-md px-2 text-xs text-muted-foreground hover:bg-muted hover:text-foreground sm:min-h-7 sm:px-2 sm:text-[11px]"
    >
      <IconPlus className="size-3.5" />
      <span>{t("task:addRepository")}</span>
    </button>
  );
  if (mobile) {
    return (
      <>
        {trigger}
        <MobilePickerSheet
          open={open}
          onOpenChange={(nextOpen) => (nextOpen ? setOpen(true) : close())}
          title={t("task:addRepository")}
          contentTestId="task-repository-picker-sheet-content"
        >
          {picker}
        </MobilePickerSheet>
      </>
    );
  }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent
        align="start"
        className="w-[400px] max-w-[calc(100vw-2rem)] overflow-hidden p-0"
        data-testid="task-repository-picker-popover"
        portalContainer={portalContainer}
      >
        {picker}
      </PopoverContent>
    </Popover>
  );
}

function useReadyProviderIds(accessible: UseRemoteRepositoriesResult): RemoteRepositoryProvider[] {
  return useMemo(() => {
    if (accessible.providerCatalog) {
      return accessible.providerCatalog
        .filter((entry) => entry.readiness === "ready")
        .map((entry) => entry.provider);
    }
    return accessible.availableProviders;
  }, [accessible.availableProviders, accessible.providerCatalog]);
}

function isSupportedRemoteURL(value: string, matchesURL: (url: string) => boolean): boolean {
  return Boolean(value && (parseGitHubAnyUrl(value) || matchesURL(value)));
}

function commitRemoteURL(
  query: string,
  matchesURL: (url: string) => boolean,
  onPasteRemote: (url: string) => void,
  clearQuery: () => void,
): boolean {
  const trimmed = query.trim();
  if (!isSupportedRemoteURL(trimmed, matchesURL)) return false;
  onPasteRemote(trimmed);
  clearQuery();
  return true;
}

function refreshRepositoryPicker(cloneRefresh: () => void, onRefresh: () => void) {
  cloneRefresh();
  onRefresh();
}
