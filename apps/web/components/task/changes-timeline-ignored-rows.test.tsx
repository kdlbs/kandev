import { Fragment, type ReactNode } from "react";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type { WorkspaceIgnoredListing } from "@/lib/types/workspace-files";
import { ChangesWorkingTree } from "./changes-timeline-working-tree";
import { useIgnoredFolders } from "./use-ignored-folders";

const mocks = vi.hoisted(() => ({ requestTree: vi.fn() }));

vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: () => ({}) }));
vi.mock("@/lib/ws/workspace-files", () => ({ requestFileTree: mocks.requestTree }));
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
vi.mock("./changes-timeline-viewport", () => ({
  ChangesTimelineViewport: ({
    rows,
    renderRow,
  }: {
    rows: Array<{ key: string }>;
    renderRow: (row: { key: string }) => ReactNode;
  }) => (
    <div>
      {rows.map((row) => (
        <Fragment key={row.key}>{renderRow(row)}</Fragment>
      ))}
    </div>
  ),
}));

const listing = (version: number): WorkspaceIgnoredListing => ({
  version,
  entries: [{ repository_name: "repo", path: "out", tree_path: "repo/out", is_dir: true }],
});
const folder = (...names: string[]) => ({
  root: {
    name: "out",
    path: "repo/out",
    is_dir: true,
    children: names.map((name) => ({ name, path: `repo/out/${name}`, is_dir: false })),
  },
});

const ARIA_EXPANDED = "aria-expanded";

function Tree({ version, onOpen }: { version: number; onOpen: () => void }) {
  const noop = () => {};
  const folders = useIgnoredFolders({ sessionId: "session", listing: listing(version) });
  return (
    <TooltipProvider>
      <ChangesWorkingTree
        hasUnstaged={false}
        hasStaged={false}
        unstagedFiles={[]}
        stagedFiles={[]}
        ignoredItems={folders.items}
        onToggleIgnored={folders.toggle}
        pendingStageFiles={new Set()}
        onOpenDiff={noop}
        onEditFile={onOpen}
        onStage={noop}
        onUnstage={noop}
        onDiscard={noop}
        onBulkStage={noop}
        onBulkUnstage={noop}
        onBulkDiscard={noop}
        onRepoStageAll={noop}
        isLoading={false}
        scrollElement={null}
        beforeLayoutKey="layout"
      />
    </TooltipProvider>
  );
}

afterEach(cleanup);

// @covers AC-UI-IGNORED-FILES-VISIBILITY-002.3, 002.4, 004.2, 004.5
describe("ignored folders in Changes", () => {
  it("retries a failed load, opens a file, and reloads when the listing changes", async () => {
    mocks.requestTree.mockRejectedValueOnce(new Error("offline"));
    mocks.requestTree.mockResolvedValueOnce(folder("shot.png"));
    const onOpen = vi.fn();
    const view = render(<Tree version={1} onOpen={onOpen} />);
    const toggle = () => screen.getByTestId("ignored-dir-out");
    expect(toggle().getAttribute(ARIA_EXPANDED)).toBe("false");
    expect(screen.queryByTestId("repo-group-action")).toBeNull();

    fireEvent.click(toggle());
    await screen.findByRole("alert");
    expect(toggle().getAttribute(ARIA_EXPANDED)).toBe("false");
    fireEvent.click(toggle());
    expect(toggle().getAttribute(ARIA_EXPANDED)).toBe("true");
    fireEvent.click(await screen.findByTestId("ignored-file-out-shot.png"));
    expect(onOpen).toHaveBeenCalledWith("out/shot.png", "repo");

    mocks.requestTree.mockResolvedValueOnce(folder("next.png"));
    view.rerender(<Tree version={2} onOpen={onOpen} />);
    await screen.findByTestId("ignored-file-out-next.png");
    await waitFor(() => expect(screen.queryByTestId("ignored-file-out-shot.png")).toBeNull());
  });

  it("ignores a superseded success when the newer first read fails", async () => {
    let resolveFirst!: (value: ReturnType<typeof folder>) => void;
    let rejectSecond!: (error: Error) => void;
    mocks.requestTree.mockReturnValueOnce(new Promise((resolve) => (resolveFirst = resolve)));
    mocks.requestTree.mockReturnValueOnce(new Promise((_, reject) => (rejectSecond = reject)));
    render(<Tree version={1} onOpen={vi.fn()} />);
    const toggle = () => screen.getByTestId("ignored-dir-out");

    fireEvent.click(toggle());
    fireEvent.click(toggle());
    fireEvent.click(toggle());
    await act(async () => resolveFirst(folder("stale.png")));
    await act(async () => rejectSecond(new Error("offline")));

    expect(toggle().getAttribute(ARIA_EXPANDED)).toBe("false");
    expect(screen.getByRole("alert")).toBeTruthy();
    expect(screen.queryByTestId("ignored-file-out-stale.png")).toBeNull();
  });
});
