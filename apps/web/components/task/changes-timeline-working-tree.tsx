"use client";

import { useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";
import { ChangesRootHeader, UnassignedPullRequests } from "./changes-root-header";
import { useMultiSelect } from "@/hooks/use-multi-select";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { useAppStore } from "@/components/state-provider";
import type { OpenDiffOptions } from "@/lib/state/diff-target-types";
import { FileRow, BulkActionTargetBar } from "./changes-panel-file-row";
import { FileSectionActions } from "./changes-panel-repo-groups";
import { splitChangesFilePath } from "./changes-file-tree-model";
import { TreeDirRow } from "./changes-panel-tree";
import { IgnoredDirectoryRow, IgnoredFileRow } from "./changes-panel-ignored-row";
import type { ChangesIgnoredItem } from "./changes-ignored-model";
import type { ChangedFile } from "./changes-panel-helpers";
import type { RootPullRequest } from "./changes-root-pull-requests";
import {
  buildChangesTimelineRows,
  changesDirectoryExpansionKey,
  changesRepositoryExpansionKey,
  type ChangesHistoryTimelineRow,
  type ChangesTimelineRow,
  type ChangesTimelineSectionInput,
  type WorkingFileView,
} from "./changes-timeline-model";
import {
  changedFileTargetsFromSelectionKeys,
  changesFileSelectionKey,
  type ChangedFileTarget,
  type ChangesFileSection,
} from "./changes-timeline-selection";
import {
  ChangesTimelineViewport,
  type ChangesTimelineFocusRequest,
  type ChangesTimelineGroup,
} from "./changes-timeline-viewport";
import { estimateChangesTimelineRowSize } from "./changes-timeline-row-sizes";

const SECTION_DOT_COLORS: Record<ChangesFileSection, string> = {
  unstaged: "bg-yellow-500",
  staged: "bg-emerald-500",
};

type ChangesWorkingTreeProps = {
  view?: WorkingFileView;
  rootLinks?: ReadonlyMap<string | null, RootPullRequest[]>;
  rootOrder?: string[];
  filtering?: boolean;
  hasUnstaged: boolean;
  hasStaged: boolean;
  unstagedFiles: ChangedFile[];
  stagedFiles: ChangedFile[];
  unstagedCount?: number;
  stagedCount?: number;
  unstagedRepositoryCounts?: Record<string, number>;
  stagedRepositoryCounts?: Record<string, number>;
  pendingStageFiles: Set<string>;
  onOpenDiff: (path: string, options?: OpenDiffOptions) => void;
  onEditFile: (path: string, repo?: string) => void;
  onStage: (path: string, repo?: string) => void;
  onUnstage: (path: string, repo?: string) => void;
  onDiscard: (path: string, repo?: string, anchor?: HTMLElement) => void;
  onBulkStage: (files: ChangedFileTarget[]) => void;
  onBulkUnstage: (files: ChangedFileTarget[]) => void;
  onBulkDiscard: (files: ChangedFileTarget[], anchor?: HTMLElement) => void;
  onRepoStageAll?: (repositoryName: string) => void;
  onRepoUnstageAll?: (repositoryName: string) => void;
  onRepoCommit?: (repositoryName: string) => void;
  repoDisplayName?: (repositoryName: string) => string | undefined;
  isLoading: boolean;
  scrollElement: HTMLDivElement | null;
  beforeLayoutKey: string;
  contextKey?: string;
  focusRequest?: ChangesTimelineFocusRequest;
  historyRows?: ChangesHistoryTimelineRow[];
  /** Loaded and already filtered ignored rows. */
  ignoredItems?: ChangesIgnoredItem[];
  onToggleIgnored?: (item: ChangesIgnoredItem) => void;
  renderHistoryRow?: (row: ChangesHistoryTimelineRow) => React.ReactNode;
};

export function ChangesWorkingTree(props: ChangesWorkingTreeProps) {
  return <ChangesWorkingTreeContext key={props.contextKey ?? ""} props={props} />;
}

function ChangesWorkingTreeContext({ props }: { props: ChangesWorkingTreeProps }) {
  const { t } = useTranslation();
  const layout = useAppStore((state) => state.userSettings.changesPanelLayout);
  const activeFilePath = useDockviewStore((state) => state.activeFilePath);
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touchMode = isMobile || !isFinePointer;
  const disclosure = useWorkingTreeDisclosureState();
  const selection = useWorkingTreeSelection(props);
  const rows = useWorkingTreeRows(props, layout, disclosure, selection, isMobile);
  const groupByRoot = rows[0]?.kind === "repository";
  const unassigned = props.filtering ? undefined : props.rootLinks?.get(null);
  const { focusRequest, historyRows } = props;
  const targetRoot = focusRequest
    ? historyRows?.find((row) => row.key === focusRequest.rowKey)?.rootName
    : undefined;
  const { revealRepository } = disclosure;
  useLayoutEffect(() => {
    if (!focusRequest) return;
    revealRepository(changesRepositoryExpansionKey(targetRoot ?? ""));
  }, [focusRequest, revealRepository, targetRoot]);
  const { anchorRef, scrollMargin } = useWorkingTreeScrollMargin(props, !!unassigned?.length);
  const clearSelectionOnEscape = useCallback(
    (event: React.KeyboardEvent<HTMLDivElement>) => {
      if (event.key !== "Escape") return;
      selection.unstagedSelection.clearSelection();
      selection.stagedSelection.clearSelection();
    },
    [selection.stagedSelection, selection.unstagedSelection],
  );
  const estimateSize = useCallback(
    (row: ChangesTimelineRow) => estimateChangesTimelineRowSize(row, touchMode),
    [touchMode],
  );

  return (
    <div className="min-w-0" data-grouped-by-root={groupByRoot} onKeyDown={clearSelectionOnEscape}>
      {unassigned?.length ? <UnassignedPullRequests links={unassigned} /> : null}
      <div ref={anchorRef} />
      <ChangesTimelineViewport
        rows={rows}
        scrollElement={props.scrollElement}
        contextKey={props.contextKey}
        focusRequest={props.focusRequest}
        scrollMargin={scrollMargin}
        // A trailing repository header is collapsed; the next group header follows it flush.
        bottomPadding={rows.at(-1)?.kind === "repository" ? 0 : 12}
        estimateSize={estimateSize}
        getGroups={(row) => getTimelineGroups(row, groupByRoot)}
        renderRow={(row) =>
          renderChangesTimelineRow({
            row,
            props,
            activeFilePath,
            touchMode,
            t,
            ...selection,
            ...disclosure,
            renderHistoryRow: props.renderHistoryRow,
            toggleIgnoredFolder: props.onToggleIgnored,
          })
        }
      />
    </div>
  );
}

type WorkingTreeDisclosureState = {
  collapsedSections: Set<string>;
  collapsedRepositories: Set<string>;
  collapsedDirectories: Set<string>;
  revealRepository: (key: string) => void;
  toggleSection: (variant: string) => void;
  toggleRepository: (key: string) => void;
  toggleDirectory: (key: string) => void;
};

function useWorkingTreeDisclosureState(): WorkingTreeDisclosureState {
  const [collapsedSections, setCollapsedSections] = useState<Set<string>>(() => new Set());
  const [collapsedRepositories, setCollapsedRepositories] = useState<Set<string>>(() => new Set());
  const [collapsedDirectories, setCollapsedDirectories] = useState<Set<string>>(() => new Set());
  const toggleSection = useCallback((variant: string) => {
    setCollapsedSections((current) => toggleSetValue(current, variant));
  }, []);
  const toggleRepository = useCallback((key: string) => {
    setCollapsedRepositories((current) => toggleSetValue(current, key));
  }, []);
  const toggleDirectory = useCallback((key: string) => {
    setCollapsedDirectories((current) => toggleSetValue(current, key));
  }, []);

  const revealRepository = useCallback(
    (key: string) =>
      setCollapsedRepositories((current) =>
        current.has(key) ? toggleSetValue(current, key) : current,
      ),
    [],
  );
  return {
    revealRepository,
    collapsedSections,
    collapsedRepositories,
    collapsedDirectories,
    toggleSection,
    toggleRepository,
    toggleDirectory,
  };
}

type WorkingTreeSelectionState = {
  unstagedSelection: ReturnType<typeof useMultiSelect>;
  stagedSelection: ReturnType<typeof useMultiSelect>;
  unstagedSelectedKeys: string[];
  stagedSelectedKeys: string[];
};

function useWorkingTreeSelection(props: ChangesWorkingTreeProps): WorkingTreeSelectionState {
  const unstagedSelectionItems = useMemo(
    () => props.unstagedFiles.map((file) => changesFileSelectionKey("unstaged", file)),
    [props.unstagedFiles],
  );
  const stagedSelectionItems = useMemo(
    () => props.stagedFiles.map((file) => changesFileSelectionKey("staged", file)),
    [props.stagedFiles],
  );
  const unstagedSelection = useMultiSelect({ items: unstagedSelectionItems });
  const stagedSelection = useMultiSelect({ items: stagedSelectionItems });
  const unstagedSelectedKeys = useMemo(
    () => [...unstagedSelection.selectedPaths],
    [unstagedSelection.selectedPaths],
  );
  const stagedSelectedKeys = useMemo(
    () => [...stagedSelection.selectedPaths],
    [stagedSelection.selectedPaths],
  );
  return { unstagedSelection, stagedSelection, unstagedSelectedKeys, stagedSelectedKeys };
}

function buildWorkingTreeSections(
  props: ChangesWorkingTreeProps,
  selection: Pick<WorkingTreeSelectionState, "unstagedSelectedKeys" | "stagedSelectedKeys">,
): ChangesTimelineSectionInput[] {
  const ignored = props.ignoredItems ?? [];
  const sections: ChangesTimelineSectionInput[] = [];
  if (props.hasStaged) {
    sections.push({
      variant: "staged",
      viewKey: props.view?.key,
      groupsByRepository: props.view?.staged,
      files: props.stagedFiles,
      count: props.stagedCount,
      repositoryCounts: props.stagedRepositoryCounts,
      collapsed: false,
      selectedKeys: selection.stagedSelectedKeys,
    });
  }
  if (props.hasUnstaged || ignored.length) {
    sections.push({
      variant: "unstaged",
      viewKey: props.view?.key,
      groupsByRepository: props.view?.unstaged,
      files: props.unstagedFiles,
      count: props.unstagedCount,
      repositoryCounts: props.unstagedRepositoryCounts,
      collapsed: false,
      selectedKeys: selection.unstagedSelectedKeys,
      ignored,
    });
  }
  return sections;
}

function useWorkingTreeRows(
  props: ChangesWorkingTreeProps,
  layout: string,
  disclosure: WorkingTreeDisclosureState,
  selection: WorkingTreeSelectionState,
  compactFolders: boolean,
): ChangesTimelineRow[] {
  return useMemo(
    () =>
      buildChangesTimelineRows({
        compactFolders,
        layout: layout === "tree" ? "tree" : "flat",
        sections: buildWorkingTreeSections(props, selection),
        collapsedSections: disclosure.collapsedSections,
        history: props.historyRows ?? [],
        links: props.rootLinks,
        rootOrder: props.rootOrder,
        filtering: props.filtering,
        collapsedRepositories: disclosure.collapsedRepositories,
        collapsedDirectories: disclosure.collapsedDirectories,
      }),
    [
      layout,
      compactFolders,
      props.historyRows,
      props.view,
      props.rootLinks,
      props.rootOrder,
      props.filtering,
      props.hasUnstaged,
      props.unstagedFiles,
      props.unstagedCount,
      props.unstagedRepositoryCounts,
      props.hasStaged,
      props.stagedFiles,
      props.stagedCount,
      props.stagedRepositoryCounts,
      disclosure.collapsedSections,
      disclosure.collapsedRepositories,
      disclosure.collapsedDirectories,
      selection.unstagedSelectedKeys,
      selection.stagedSelectedKeys,
      props.ignoredItems,
    ],
  );
}

function useWorkingTreeScrollMargin(props: ChangesWorkingTreeProps, hasUnassigned: boolean) {
  const [scrollMargin, setScrollMargin] = useState(0);
  const anchorRef = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const anchor = anchorRef.current;
    const scrollElement = props.scrollElement;
    if (!anchor || !scrollElement) return;

    const updateScrollMargin = () => {
      const top =
        anchor.getBoundingClientRect().top -
        scrollElement.getBoundingClientRect().top +
        scrollElement.scrollTop;
      const next = Math.max(0, Math.round(top));
      setScrollMargin((current) => (current === next ? current : next));
    };
    const observer = new ResizeObserver(updateScrollMargin);
    observer.observe(scrollElement);
    let previous = anchor.previousElementSibling;
    while (previous) {
      observer.observe(previous);
      previous = previous.previousElementSibling;
    }
    window.addEventListener("resize", updateScrollMargin);
    updateScrollMargin();
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", updateScrollMargin);
    };
  }, [props.scrollElement, props.beforeLayoutKey, hasUnassigned]);
  return { anchorRef, scrollMargin };
}

function toggleSetValue<T>(current: Set<T>, value: T): Set<T> {
  const next = new Set(current);
  if (next.has(value)) next.delete(value);
  else next.add(value);
  return next;
}

type ChangesTimelineRowRenderArgs = {
  row: ChangesTimelineRow;
  props: ChangesWorkingTreeProps;
  activeFilePath: string | null;
  touchMode: boolean;
  t: ReturnType<typeof useTranslation>["t"];
  unstagedSelection: WorkingTreeSelectionState["unstagedSelection"];
  stagedSelection: WorkingTreeSelectionState["stagedSelection"];
  toggleSection: WorkingTreeDisclosureState["toggleSection"];
  toggleRepository: WorkingTreeDisclosureState["toggleRepository"];
  toggleDirectory: WorkingTreeDisclosureState["toggleDirectory"];
  renderHistoryRow?: (row: ChangesHistoryTimelineRow) => React.ReactNode;
  toggleIgnoredFolder?: (item: ChangesIgnoredItem) => void;
};

function renderChangesTimelineRow(args: ChangesTimelineRowRenderArgs) {
  const { row } = args;
  if ("groups" in row) return args.renderHistoryRow?.(row) ?? null;
  switch (row.kind) {
    case "view-group":
      return (
        <h4 className="flex h-6 items-end px-2 pb-0.5 text-xs font-medium text-muted-foreground max-md:h-8 [@media(pointer:coarse)]:h-8">
          <span className="truncate" title={row.label}>
            {row.label}
          </span>
        </h4>
      );
    case "section":
      return renderSectionTimelineRow(row, args);
    case "repository":
      return renderRepositoryTimelineRow(row, args);
    case "directory":
      return renderDirectoryTimelineRow(row, args);
    case "file":
      return renderFileTimelineRow(row, args);
    case "ignored-directory":
      return (
        <IgnoredDirectoryRow
          {...row}
          touchMode={args.touchMode}
          onToggle={args.toggleIgnoredFolder ?? (() => {})}
        />
      );
    case "ignored-file":
      return <IgnoredFileRow {...row} touchMode={args.touchMode} onOpen={args.props.onEditFile} />;
    case "selection":
      return renderSelectionTimelineRow(row, args.props);
  }
}

/** A section that only holds ignored entries has nothing to stage or commit. */
function sectionAction(row: { count: number }, action: ((repo: string) => void) | undefined) {
  return row.count > 0 ? action : undefined;
}

function renderSectionTimelineRow(
  row: Extract<ChangesTimelineRow, { kind: "section" }>,
  args: ChangesTimelineRowRenderArgs,
) {
  const isUnstaged = row.variant === "unstaged";
  const folder = row.inlineFile && splitChangesFilePath(row.inlineFile.path).folder;
  const file = row.collapsed ? undefined : row.inlineFile;
  const label = args.t(isUnstaged ? "task:unstagedFiles" : "task:stagedFiles");
  return (
    <div className="relative flex gap-2.5">
      <div className="flex flex-col items-center justify-center">
        <div
          className={`relative z-10 size-1.5 shrink-0 rounded-full ${SECTION_DOT_COLORS[row.variant]}`}
        />
      </div>
      <div className="flex-1 min-w-0">
        <div className="flex items-center justify-between gap-2">
          <button
            type="button"
            className={cn(
              "flex min-h-7 min-w-0 items-center gap-1 text-[11px] font-medium uppercase tracking-wider text-foreground/70 cursor-pointer hover:text-foreground/90 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11",
              row.inlineFile && "w-[31%] min-w-11",
            )}
            onClick={() => args.toggleSection(row.key)}
            aria-expanded={!row.collapsed}
            data-testid={`${row.variant}-files-section-collapse-toggle`}
            data-changes-row-focus
          >
            <span className="flex min-w-0 flex-col items-start">
              <span className="flex max-w-full items-center gap-1">
                <span className="min-w-0 [overflow-wrap:anywhere]">{label}</span>
                <span className="text-muted-foreground/50 font-normal">({row.count})</span>
                {row.collapsed ? (
                  <IconChevronRight className="h-3 w-3 text-muted-foreground/50" />
                ) : (
                  <IconChevronDown className="h-3 w-3 text-muted-foreground/50" />
                )}
              </span>
              {folder && (
                <span
                  className={cn(
                    "max-w-full truncate text-left normal-case tracking-normal font-normal text-muted-foreground",
                    row.repositoryName && "ml-2 max-w-[calc(100%-0.5rem)]",
                  )}
                  title={folder}
                >
                  {folder}
                </span>
              )}
            </span>
          </button>
          {file && (
            <div className="min-w-0 flex-1">{renderInlineFile(row.variant, file, args)}</div>
          )}
          <FileSectionActions
            touchMode={args.touchMode}
            repositoryName={row.repositoryName}
            primaryLabel={isUnstaged ? args.t("task:stageAll") : args.t("task:commit")}
            secondaryLabel={isUnstaged ? undefined : args.t("task:unstageAll")}
            onAction={sectionAction(
              row,
              isUnstaged ? args.props.onRepoStageAll : args.props.onRepoCommit,
            )}
            onSecondaryAction={isUnstaged || file ? undefined : args.props.onRepoUnstageAll}
            disabled={args.props.isLoading}
          />
        </div>
      </div>
    </div>
  );
}

function renderRepositoryTimelineRow(
  row: Extract<ChangesTimelineRow, { kind: "repository" }>,
  args: ChangesTimelineRowRenderArgs,
) {
  const { props } = args;
  return (
    <ChangesRootHeader
      row={row}
      displayName={
        props.repoDisplayName?.(row.repositoryName) ||
        row.repositoryName ||
        args.t("common:repository")
      }
      touchMode={args.touchMode}
      onToggle={() => args.toggleRepository(row.key)}
    />
  );
}

function renderDirectoryTimelineRow(
  row: Extract<ChangesTimelineRow, { kind: "directory" }>,
  args: ChangesTimelineRowRenderArgs,
) {
  const { touchMode, toggleDirectory } = args;
  const folder = (
    <TreeDirRow
      row={row.row}
      baseIndentPx={row.nested ? 12 : 0}
      touchMode={touchMode}
      onToggle={() =>
        toggleDirectory(changesDirectoryExpansionKey(row.variant, row.repositoryName, row.row.path))
      }
    />
  );
  if (!row.inlineFile) return folder;
  return (
    <div className="flex items-center gap-2">
      <div className="min-w-11 max-w-[34%]">{folder}</div>
      <div className="min-w-0 flex-1">{renderInlineFile(row.variant, row.inlineFile, args)}</div>
    </div>
  );
}

function renderInlineFile(
  variant: ChangesFileSection,
  file: ChangedFile,
  args: ChangesTimelineRowRenderArgs,
) {
  return renderFileTimelineRow({ variant, file, treeMode: true, indentPx: 0 }, args);
}

function renderFileTimelineRow(
  row: Pick<
    Extract<ChangesTimelineRow, { kind: "file" }>,
    "variant" | "file" | "treeMode" | "indentPx"
  >,
  args: ChangesTimelineRowRenderArgs,
) {
  const selection = row.variant === "unstaged" ? args.unstagedSelection : args.stagedSelection;
  const selectionKey = changesFileSelectionKey(row.variant, row.file);
  return (
    <FileRow
      file={row.file}
      isPending={args.props.pendingStageFiles.has(
        `${row.file.repositoryName ?? ""}::${row.file.path}`,
      )}
      isSelected={selection.isSelected(selectionKey)}
      isActive={row.file.path === args.activeFilePath}
      onSelect={(_path, event) => selection.handleClick(selectionKey, event)}
      onOpenDiff={args.props.onOpenDiff}
      keyboardNavigable
      onStage={args.props.onStage}
      onUnstage={args.props.onUnstage}
      onDiscard={args.props.onDiscard}
      onEditFile={args.props.onEditFile}
      treeMode={row.treeMode}
      indentPx={row.indentPx}
    />
  );
}

function renderSelectionTimelineRow(
  row: Extract<ChangesTimelineRow, { kind: "selection" }>,
  props: ChangesWorkingTreeProps,
) {
  const targets = changedFileTargetsFromSelectionKeys(row.selectedKeys);
  return (
    <div className="mt-1.5 flex items-center gap-1.5">
      <BulkActionTargetBar
        variant={row.variant}
        selectionCount={targets.length}
        selectedFiles={targets}
        onBulkStage={props.onBulkStage}
        onBulkUnstage={props.onBulkUnstage}
        onBulkDiscard={props.onBulkDiscard}
      />
    </div>
  );
}

function getTimelineGroups(row: ChangesTimelineRow, groupByRoot: boolean): ChangesTimelineGroup[] {
  const name = "groups" in row ? row.rootName : row.repositoryName;
  const groups: ChangesTimelineGroup[] = groupByRoot
    ? [
        {
          key: changesRepositoryExpansionKey(name ?? ""),
          testId: "changes-repo-group",
          attributes: { "data-repository-name": name ?? "" },
        },
      ]
    : [];
  if ("groups" in row) return [...groups, ...row.groups];
  if (row.kind !== "repository")
    groups.push({
      key: JSON.stringify(["changes-section", name, row.variant]),
      testId: `${row.variant}-files-section`,
    });
  return groups;
}
