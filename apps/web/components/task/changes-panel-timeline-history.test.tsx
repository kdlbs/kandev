import { renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { ChangesPanelTimelineContentProps } from "./changes-panel-timeline-types";
import { ChangesInlineCommitState } from "./changes-inline-commit-state";
import {
  useCommitSections,
  useHistoryRowRenderer,
  useHistoryRows,
  useHistorySections,
  type CommitSection,
  type HistoryExpansionState,
} from "./changes-panel-timeline-history";

const mocks = vi.hoisted(() => ({ t: vi.fn((key: string) => key) }));

vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: mocks.t }) }));

const noop = () => {};
const commits = [
  {
    commit_sha: "commit-1",
    commit_message: "First commit",
    insertions: 1,
    deletions: 0,
  },
];
const prCommits: ChangesPanelTimelineContentProps["prCommits"] = [];
const emptyCommitSections: CommitSection[] = [];
const dialogs = {
  handleOpenAmendDialog: noop,
  handleOpenResetDialog: noop,
};

function timelineProps(): ChangesPanelTimelineContentProps {
  return {
    relation: { presentation: "combined" },
    commits,
    prCommits,
    hasStaged: false,
    hasUnstaged: false,
    hasPRFiles: false,
    prFiles: [],
    providerPRNumber: undefined,
    dialogs,
    onOpenDiffFile: noop,
    onOpenCommitDetail: noop,
    onRevertCommit: noop,
    onRepoPush: noop,
    onRepoCreatePR: noop,
    repoDisplayName: (name: string) => name,
    perRepoStatus: [],
    prByRepo: {},
    pushDisabled: false,
  } as unknown as ChangesPanelTimelineContentProps;
}

function historyExpansion(): HistoryExpansionState {
  return {
    defaultCollapsedByKey: new Map(),
    sectionOverrides: new Map(),
    setSectionOverrides: vi.fn(),
    collapsedRepositories: new Set(),
    setCollapsedRepositories: vi.fn(),
    collapsedInlineDirectories: new Set(),
    setCollapsedInlineDirectories: vi.fn(),
  };
}

describe("Changes panel history file query", () => {
  it("passes the active file query into commit sections", () => {
    const props = { ...timelineProps(), fileQuery: "button" };
    const detailState = new ChangesInlineCommitState({
      contextKey: "task/session/environment",
      request: async () => ({}),
    });
    const commitSection: CommitSection = {
      sectionKey: "commits",
      label: "Commits",
      testId: "commits-section",
      commits: [],
      defaultCollapsed: false,
      showActions: true,
    };
    const hook = renderHook(() =>
      useHistorySections({
        props,
        commitSections: [commitSection],
        expansion: historyExpansion(),
        detailState,
        detailStateVersion: 0,
        layout: "flat",
      }),
    );

    expect(hook.result.current.find((section) => section.kind === "commits")).toMatchObject({
      fileQuery: "button",
    });
  });
});

describe("Changes panel history model memoization", () => {
  it("reuses commit sections when a parent rerenders with unchanged history inputs", () => {
    const props = timelineProps();
    const hook = renderHook(({ input }) => useCommitSections(input), {
      initialProps: { input: props },
    });
    const initialSections = hook.result.current;

    hook.rerender({ input: { ...props } });

    expect(initialSections).toHaveLength(1);
    expect(hook.result.current).toBe(initialSections);
  });

  it("keeps the row renderer stable when props identity changes but actions do not", () => {
    const props = timelineProps();
    const detailState = new ChangesInlineCommitState({
      contextKey: "task/session/environment",
      request: async () => ({}),
    });
    const expansion = historyExpansion();
    const hook = renderHook(
      ({ input }) => useHistoryRowRenderer(input, emptyCommitSections, detailState, expansion),
      { initialProps: { input: props } },
    );
    const initialRenderer = hook.result.current;

    hook.rerender({ input: { ...props } });

    expect(hook.result.current).toBe(initialRenderer);
  });
});

it("keeps a clean root's commits open when its sibling has local edits", () => {
  const props = {
    ...timelineProps(),
    hasStaged: true,
    stagedRepositoryCounts: { core: 1 },
    commits: [
      { ...commits[0], repository_name: "core" },
      { ...commits[0], repository_name: "plugin" },
    ],
  };
  const { result } = renderHook(() => useCommitSections(props));
  expect(result.current).toMatchObject([
    { rootName: "core", defaultCollapsed: true },
    { rootName: "plugin", defaultCollapsed: false },
  ]);
});

it("retains a file section for each linked PR", () => {
  const sections = ["first", "second"].map((sectionKey) => ({
    kind: "pr" as const,
    sectionKey,
    rootName: sectionKey,
    label: sectionKey,
    testId: "pr-files-section",
    collapsed: true,
    files: [],
    count: 1,
    collapsedRepositories: new Set<string>(),
  }));
  const { result } = renderHook(() => useHistoryRows(sections));
  expect(result.current.map((row) => row.sectionKey)).toEqual(["first", "second"]);
});
