import { Fragment, type ReactNode } from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type { ChangedFile } from "./changes-panel-helpers";
import { ChangesWorkingTree } from "./changes-timeline-working-tree";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: { userSettings: { changesPanelLayout: string } }) => unknown) =>
    selector({ userSettings: { changesPanelLayout: "tree" } }),
}));

vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: (selector: (state: { activeFilePath: string | null }) => unknown) =>
    selector({ activeFilePath: null }),
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: true }),
}));

vi.mock("@/hooks/use-copy-repository-path", () => ({
  useCopyRepositoryPath: () => vi.fn(),
}));

vi.mock("./changes-timeline-viewport", () => ({
  ChangesTimelineViewport: ({
    rows,
    renderRow,
  }: {
    rows: Array<{ key: string }>;
    renderRow: (row: { key: string }, index: number) => ReactNode;
  }) => (
    <div data-testid="mock-timeline-viewport">
      {rows.map((row, index) => (
        <Fragment key={row.key}>{renderRow(row, index)}</Fragment>
      ))}
    </div>
  ),
}));

afterEach(cleanup);

const ARIA_EXPANDED = "aria-expanded";
const TRUE_ATTRIBUTE = "true";
const NOT_SELECTED = "false";
const TASK_A_ENV_A = JSON.stringify(["task-a", "session-a", "environment-a"]);
const TASK_B_ENV_B = JSON.stringify(["task-b", "session-b", "environment-b"]);
const TASK_A_ENV_B = JSON.stringify(["task-a", "session-a", "environment-b"]);
const FRONTEND_FILE_TEST_ID = "file-row-src-shared.ts";
const DATA_SELECTED = "data-selected";

const sharedFiles: ChangedFile[] = [
  {
    path: "src/shared.ts",
    status: "modified",
    staged: false,
    plus: 1,
    minus: 0,
    oldPath: undefined,
    repositoryName: "frontend",
  },
  {
    path: "lib/shared.ts",
    status: "modified",
    staged: false,
    plus: 1,
    minus: 0,
    oldPath: undefined,
    repositoryName: "backend",
  },
];

function WorkingTreeOwner({
  contextKey,
  files = sharedFiles,
  view,
}: {
  contextKey: string;
  files?: ChangedFile[];
  view?: React.ComponentProps<typeof ChangesWorkingTree>["view"];
}) {
  const noop = () => {};
  return (
    <TooltipProvider>
      <ChangesWorkingTree
        rootLinks={
          new Map([
            [
              "frontend",
              [
                {
                  repository_id: "frontend",
                  pr_url: "https://github.com/sample/core/pull/42",
                  pr_number: 42,
                  state: "merged",
                },
              ],
            ],
          ])
        }
        hasUnstaged
        hasStaged={false}
        unstagedFiles={files}
        view={view}
        stagedFiles={[]}
        pendingStageFiles={new Set()}
        onOpenDiff={noop}
        onEditFile={noop}
        onStage={noop}
        onUnstage={noop}
        onDiscard={noop}
        onBulkStage={noop}
        onBulkUnstage={noop}
        onBulkDiscard={noop}
        repoDisplayName={(repositoryName) => repositoryName}
        isLoading={false}
        scrollElement={null}
        beforeLayoutKey="stable-layout"
        contextKey={contextKey}
      />
    </TooltipProvider>
  );
}

function repositoryToggle(repositoryName: string): HTMLElement {
  const toggle = screen
    .getAllByTestId("changes-repo-header")
    .find((element) => element.textContent?.includes(repositoryName));
  if (!toggle) throw new Error(`Missing ${repositoryName} repository toggle`);
  return toggle;
}

function expectFreshWorkingTree() {
  expect(
    screen.getAllByTestId("unstaged-files-section-collapse-toggle")[0].getAttribute(ARIA_EXPANDED),
  ).toBe(TRUE_ATTRIBUTE);
  for (const repository of screen.getAllByTestId("changes-repo-header")) {
    expect(repository.getAttribute(ARIA_EXPANDED)).toBe(TRUE_ATTRIBUTE);
  }
  expect(screen.getByTestId("tree-dir-src").getAttribute(ARIA_EXPANDED)).toBe(TRUE_ATTRIBUTE);
  expect(screen.getByTestId(FRONTEND_FILE_TEST_ID).getAttribute(DATA_SELECTED)).toBe(NOT_SELECTED);
}

describe("ChangesWorkingTree context ownership", () => {
  it("resets selection anchors and every working-tree disclosure for task and environment changes", () => {
    const view = render(<WorkingTreeOwner contextKey={TASK_A_ENV_A} />);

    fireEvent.click(screen.getByTestId(FRONTEND_FILE_TEST_ID), { ctrlKey: true });
    expect(screen.getByTestId(FRONTEND_FILE_TEST_ID).getAttribute(DATA_SELECTED)).toBe(
      TRUE_ATTRIBUTE,
    );
    fireEvent.click(screen.getByTestId("tree-dir-src"));
    fireEvent.click(repositoryToggle("frontend"));
    fireEvent.click(screen.getAllByTestId("unstaged-files-section-collapse-toggle")[0]);

    view.rerender(<WorkingTreeOwner contextKey={TASK_B_ENV_B} />);
    expectFreshWorkingTree();

    fireEvent.click(screen.getByTestId("file-row-lib-shared.ts"), { shiftKey: true });
    expect(screen.getByTestId("file-row-lib-shared.ts").getAttribute(DATA_SELECTED)).toBe(
      TRUE_ATTRIBUTE,
    );
    expect(screen.getByTestId(FRONTEND_FILE_TEST_ID).getAttribute(DATA_SELECTED)).toBe(
      NOT_SELECTED,
    );

    view.rerender(<WorkingTreeOwner contextKey={TASK_A_ENV_A} />);
    expectFreshWorkingTree();

    fireEvent.click(screen.getByTestId(FRONTEND_FILE_TEST_ID), { ctrlKey: true });
    fireEvent.click(screen.getAllByTestId("unstaged-files-section-collapse-toggle")[0]);
    view.rerender(<WorkingTreeOwner contextKey={TASK_A_ENV_B} />);
    expectFreshWorkingTree();
  });
});

it("opens PRs without toggling the repository", () => {
  render(<WorkingTreeOwner contextKey={TASK_A_ENV_A} />);
  const link = screen.getByRole("link", { name: /42.*merged/i });
  expect(link.textContent).toBe("#42");
  expect(link.getAttribute("href")).toBe("https://github.com/sample/core/pull/42");
  expect(link.getAttribute("target")).toBe("_blank");
  fireEvent.click(link);
  expect(repositoryToggle("frontend").getAttribute(ARIA_EXPANDED)).toBe("true");
});

// @covers AC-PLUGINS-CHANGES-VIEWS-001.3 AC-PLUGINS-CHANGES-VIEWS-001.5
it("targets the displayed range after replacement", () => {
  const files = ["a", "b", "c"].map((path) => ({ ...sharedFiles[0], path }));
  const mounted = render(<WorkingTreeOwner contextKey={TASK_A_ENV_A} files={files} />);
  const row = (name: string) => screen.getByTestId("file-row-" + name);
  fireEvent.click(row("a"), { ctrlKey: true });
  const sorted = [files[0], files[2], files[1]];
  const view = {
    key: "layer",
    unstaged: new Map([
      [
        "frontend",
        [
          { id: "first", label: "First", files: sorted.slice(0, 2) },
          { id: "last", label: "Last", files: sorted.slice(2) },
        ],
      ],
    ]),
    staged: new Map(),
  };
  mounted.rerender(<WorkingTreeOwner contextKey={TASK_A_ENV_A} files={sorted} view={view} />);
  expect(row("a").getAttribute(DATA_SELECTED)).toBe(TRUE_ATTRIBUTE);
  expect(screen.getAllByRole("heading").map((el) => el.textContent)).toEqual(["First", "Last"]);
  fireEvent.click(row("c"), { shiftKey: true });
  expect(row("a").getAttribute(DATA_SELECTED)).toBe(TRUE_ATTRIBUTE);
  expect(row("c").getAttribute(DATA_SELECTED)).toBe(TRUE_ATTRIBUTE);
  expect(row("b").getAttribute(DATA_SELECTED)).toBe(NOT_SELECTED);
});

// @covers AC-PLUGINS-CHANGES-VIEWS-001.3
it("selects only the matching repository when grouped rows share a path", () => {
  const files = sharedFiles.map((file) => ({ ...file, path: "same.ts" }));
  const view = {
    key: "layer",
    unstaged: new Map(
      files.map((file) => [file.repositoryName!, [{ id: "g", label: "Group", files: [file] }]]),
    ),
    staged: new Map(),
  };
  render(<WorkingTreeOwner contextKey={TASK_A_ENV_A} files={files} view={view} />);
  const [first, second] = screen.getAllByTestId("file-row-same.ts");
  fireEvent.click(second, { ctrlKey: true });
  expect(first.getAttribute(DATA_SELECTED)).toBe(NOT_SELECTED);
  expect(second.getAttribute(DATA_SELECTED)).toBe(TRUE_ATTRIBUTE);
});
