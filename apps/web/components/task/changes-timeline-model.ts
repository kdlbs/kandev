import { groupByRepositoryName } from "@/lib/group-by-repo";
import type { VisibleRow } from "@/hooks/use-tree";
import { changedFileTargetFromSelectionKey } from "./changes-timeline-selection";
import type { ChangesViewGroup } from "./changes-view-projection";
import type { ChangedFile } from "./changes-panel-helpers";
import type { RootPullRequest } from "./changes-root-pull-requests";
import {
  buildChangesTree,
  flattenChangesTree,
  splitChangesFilePath,
  type ChangesTreeNode,
} from "./changes-file-tree-model";
import {
  insertIgnoredNodes,
  orderFlatIgnored,
  type ChangesIgnoredItem,
} from "./changes-ignored-model";
import type { ChangesFileSection } from "./changes-timeline-selection";
import type { ChangesHistoryTimelineRow } from "./changes-timeline-history-model";

export {
  buildChangesHistoryTimelineRows,
  changesCommitExpansionKey,
  changesHistoryRepositoryExpansionKey,
  changesHistorySectionRowKey,
  changesInlineDirectoryExpansionKey,
} from "./changes-timeline-history-model";
export type {
  ChangesHistoryCommitInput,
  ChangesHistoryPRFileInput,
  ChangesHistorySectionInput,
  ChangesHistoryTimelineRow,
  ChangesTimelineGroupDescriptor,
} from "./changes-timeline-history-model";

type ChangesLayout = "flat" | "tree";

export type WorkingFileView = {
  key: string;
  staged: ReadonlyMap<string, ChangesViewGroup[]>;
  unstaged: ReadonlyMap<string, ChangesViewGroup[]>;
};

export type ChangesTimelineRow =
  | {
      kind: "view-group";
      key: string;
      variant: ChangesFileSection;
      repositoryName: string;
      label: string;
      skipFocus: true;
    }
  | {
      kind: "section";
      inlineFile?: ChangedFile;
      key: string;
      variant: ChangesFileSection;
      count: number;
      collapsed: boolean;
      repositoryName: string;
    }
  | {
      kind: "repository";
      key: string;
      links: RootPullRequest[];
      count: number;
      repositoryName: string;
      collapsed: boolean;
    }
  | {
      kind: "directory";
      key: string;
      variant: ChangesFileSection;
      repositoryName: string;
      row: VisibleRow<ChangesTreeNode>;
      nested: boolean;
      inlineFile?: ChangedFile;
    }
  | {
      kind: "file";
      key: string;
      variant: ChangesFileSection;
      file: ChangedFile;
      repositoryName: string;
      treeMode: boolean;
      indentPx: number;
    }
  | {
      kind: "ignored-directory" | "ignored-file";
      key: string;
      variant: ChangesFileSection;
      repositoryName: string;
      item: ChangesIgnoredItem;
      displayName: string;
      depth: number;
      baseIndentPx: number;
    }
  | {
      kind: "selection";
      repositoryName: string;
      key: string;
      variant: ChangesFileSection;
      selectedKeys: string[];
    }
  | ChangesHistoryTimelineRow;

export type ChangesTimelineSectionInput = {
  viewKey?: string;
  groupsByRepository?: ReadonlyMap<string, ChangesViewGroup[]>;
  variant: ChangesFileSection;
  files: ChangedFile[];
  /** Complete section size; defaults to the filtered file count when absent. */
  count?: number;
  /** Complete per-repository sizes; filtered counts are used when absent. */
  repositoryCounts?: Record<string, number>;
  collapsed: boolean;
  selectedKeys: string[];
  /** Ignored entries shown inline. They never contribute to counts or actions. */
  ignored?: ChangesIgnoredItem[];
};

const CHANGES_KEY_PREFIX = "changes";

export function changesRepositoryExpansionKey(repositoryName: string): string {
  return JSON.stringify([CHANGES_KEY_PREFIX, "repository", repositoryName]);
}

export function changesDirectoryExpansionKey(
  variant: ChangesFileSection,
  repositoryName: string,
  path: string,
): string {
  return JSON.stringify([CHANGES_KEY_PREFIX, "directory", variant, repositoryName, path]);
}

function rowKey(...parts: unknown[]): string {
  return JSON.stringify([CHANGES_KEY_PREFIX, ...parts]);
}

type TimelineInput = {
  compactFolders?: boolean;
  layout: ChangesLayout;
  sections: ChangesTimelineSectionInput[];
  collapsedRepositories: ReadonlySet<string>;
  collapsedSections?: ReadonlySet<string>;
  collapsedDirectories: ReadonlySet<string>;
  history?: ChangesHistoryTimelineRow[];
  links?: ReadonlyMap<string | null, RootPullRequest[]>;
  rootOrder?: string[];
  filtering?: boolean;
};

function splitLocalSections(sections: ChangesTimelineSectionInput[]) {
  const byRoot = new Map<string, ChangesTimelineSectionInput[]>();
  for (const section of sections) {
    const groups = new Map(
      groupByRepositoryName(section.files, (file) => file.repositoryName).map((group) => [
        group.repositoryName,
        group.items,
      ]),
    );
    for (const item of section.ignored ?? []) {
      if (!groups.has(item.repositoryName)) groups.set(item.repositoryName, []);
    }
    for (const [repositoryName, items] of groups) {
      const scoped = byRoot.get(repositoryName) ?? [];
      scoped.push({
        ...section,
        files: items,
        ignored: section.ignored?.filter((item) => item.repositoryName === repositoryName),
        count:
          section.repositoryCounts?.[repositoryName] ??
          (groups.size === 1 ? section.count : undefined) ??
          items.length,
        selectedKeys: section.selectedKeys.filter(
          (key) =>
            (changedFileTargetFromSelectionKey(key)?.repositoryName ?? "") === repositoryName,
        ),
      });
      byRoot.set(repositoryName, scoped);
    }
  }
  return byRoot;
}

function groupTimelineInputs(args: TimelineInput) {
  const local = splitLocalSections(args.sections);
  const history = new Map<string, ChangesHistoryTimelineRow[]>();
  for (const row of args.history ?? []) {
    const name = row.rootName ?? "";
    const bucket = history.get(name) ?? [];
    bucket.push(row);
    history.set(name, bucket);
  }
  const names = new Set([...(args.rootOrder ?? []), ...local.keys(), ...history.keys()]);
  for (const name of args.links?.keys() ?? [])
    if (!args.filtering && name !== null) names.add(name);
  return { local, history, names, showHeaders: names.size > 1 || !names.has("") };
}

export function buildChangesTimelineRows(args: TimelineInput): ChangesTimelineRow[] {
  const rows: ChangesTimelineRow[] = [];
  const { local, history, names, showHeaders } = groupTimelineInputs(args);
  for (const name of names) {
    const sections = local.get(name) ?? [];
    const links = args.links?.get(name) ?? [];
    if (!sections.length && !history.has(name) && (!links.length || args.filtering)) continue;
    const key = changesRepositoryExpansionKey(name);
    const collapsed = args.collapsedRepositories.has(key);
    if (showHeaders || links.length) {
      rows.push({
        kind: "repository",
        key,
        repositoryName: name,
        collapsed,
        links,
        count: sections.reduce(
          (total, section) => total + (section.count ?? section.files.length),
          0,
        ),
      });
      if (collapsed) continue;
    }
    for (const section of sections) appendWorkingTreeSectionRows(rows, section, args, name);
    for (const row of history.get(name) ?? []) rows.push(row);
  }
  return rows;
}

function sectionInlineFile(
  section: ChangesTimelineSectionInput,
  options: TimelineInput,
  count: number,
): ChangedFile | undefined {
  if (!options.compactFolders || options.layout !== "tree" || section.ignored?.length) return;
  return count === 1 && section.files.length === 1 ? section.files[0] : undefined;
}

/** Ignored entries are not working files, so they follow the plugin groups. */
function appendViewGroups(
  rows: ChangesTimelineRow[],
  section: ChangesTimelineSectionInput,
  repositoryName: string,
  groups: ChangesViewGroup[],
): void {
  for (const group of groups) {
    rows.push({
      kind: "view-group",
      key: rowKey("view-group", section.viewKey, repositoryName, section.variant, group.id),
      variant: section.variant,
      repositoryName,
      label: group.label,
      skipFocus: true,
    });
    appendFlatFiles(rows, section.variant, repositoryName, group.files);
  }
  appendFlatIgnored(rows, section);
}

function appendWorkingTreeSectionRows(
  rows: ChangesTimelineRow[],
  section: ChangesTimelineSectionInput,
  options: TimelineInput,
  repositoryName: string,
): void {
  const key = rowKey("section", repositoryName, section.variant);
  const collapsed = options.collapsedSections?.has(key) ?? section.collapsed;
  const count = section.count ?? section.files.length;
  const groups = section.groupsByRepository?.get(repositoryName);
  const inlineFile = groups ? undefined : sectionInlineFile(section, options, count);
  rows.push({
    kind: "section",
    inlineFile,
    key,
    variant: section.variant,
    repositoryName,
    count,
    collapsed,
  });
  if (collapsed) return;
  if (groups) {
    appendViewGroups(rows, section, repositoryName, groups);
  } else if (!inlineFile)
    appendWorkingTreeFiles({
      rows,
      section,
      files: section.files,
      layout: options.layout,
      compactFolders: options.compactFolders,
      collapsedDirectories: options.collapsedDirectories,
      repositoryName,
      nested: !!repositoryName,
    });
  if (section.selectedKeys.length)
    rows.push({
      kind: "selection",
      key: rowKey("selection", repositoryName, section.variant),
      repositoryName,
      variant: section.variant,
      selectedKeys: section.selectedKeys,
    });
}

function appendWorkingTreeFiles(options: {
  compactFolders?: boolean;
  rows: ChangesTimelineRow[];
  section: ChangesTimelineSectionInput;
  files: ChangedFile[];
  layout: ChangesLayout;
  collapsedDirectories: ReadonlySet<string>;
  repositoryName: string;
  nested: boolean;
}): void {
  const { rows, section, files, layout, collapsedDirectories, repositoryName, nested } = options;
  if (layout !== "tree") {
    appendFlatFiles(rows, section.variant, repositoryName, files);
    appendFlatIgnored(rows, section);
    return;
  }

  const ignored = section.ignored ?? [];
  const closedIgnored = new Set(ignored.filter((i) => i.isDir && !i.expanded).map((i) => i.path));
  const tree = insertIgnoredNodes(buildChangesTree(files), ignored);
  const visibleRows = flattenChangesTree(
    tree,
    (path) =>
      closedIgnored.has(path) ||
      collapsedDirectories.has(changesDirectoryExpansionKey(section.variant, repositoryName, path)),
  );
  for (let index = 0; index < visibleRows.length; index++) {
    const treeRow = visibleRows[index];
    if (treeRow.node.ignored) {
      const { ignored: item } = treeRow.node;
      rows.push(
        ignoredRow(section.variant, item, treeRow.displayName, treeRow.depth, nested ? 12 : 0),
      );
      continue;
    }
    if (treeRow.isDir) {
      const inlineFile = options.compactFolders ? inlineChildFile(treeRow) : undefined;
      // The expanded leaf shares the directory's virtual row and its measurement.
      if (inlineFile) index++;
      rows.push({
        kind: "directory",
        key: rowKey("directory", section.variant, repositoryName, treeRow.path),
        variant: section.variant,
        repositoryName,
        row: treeRow,
        inlineFile,
        nested,
      });
      continue;
    }
    const file = treeRow.node.file;
    if (!file) continue;
    rows.push({
      kind: "file",
      key: rowKey("file", section.variant, repositoryName, file.changeLayer ?? "", file.path),
      variant: section.variant,
      file,
      repositoryName,
      treeMode: true,
      indentPx: (nested ? 12 : 0) + treeRow.depth * 12,
    });
  }
}

function appendFlatFiles(
  rows: ChangesTimelineRow[],
  variant: ChangesFileSection,
  repositoryName: string,
  files: ChangedFile[],
) {
  for (const file of files) {
    rows.push({
      kind: "file",
      key: rowKey("file", variant, repositoryName, file.changeLayer ?? "", file.path),
      variant,
      file,
      repositoryName,
      treeMode: false,
      indentPx: 0,
    });
  }
}

/** Flat rows for ignored entries. They follow the section's listed files. */
function appendFlatIgnored(rows: ChangesTimelineRow[], section: ChangesTimelineSectionInput): void {
  for (const { item, depth } of orderFlatIgnored(section.ignored ?? [])) {
    const name = depth ? splitChangesFilePath(item.path).name : item.path;
    rows.push(ignoredRow(section.variant, item, name, depth, 0));
  }
}

function inlineChildFile(treeRow: VisibleRow<ChangesTreeNode>): ChangedFile | undefined {
  if (treeRow.depth !== 0 || !treeRow.isExpanded || treeRow.node.children?.length !== 1) return;
  return treeRow.node.children[0].file;
}

function ignoredRow(
  variant: ChangesFileSection,
  item: ChangesIgnoredItem,
  displayName: string,
  depth: number,
  baseIndentPx: number,
): ChangesTimelineRow {
  return {
    kind: item.isDir ? "ignored-directory" : "ignored-file",
    key: rowKey("ignored", item.repositoryName, item.path),
    variant,
    repositoryName: item.repositoryName,
    item,
    displayName,
    depth,
    baseIndentPx,
  };
}
