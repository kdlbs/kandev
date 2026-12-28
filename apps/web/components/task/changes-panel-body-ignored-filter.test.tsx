import { Fragment, type ReactNode } from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { OwnedChangesPanelBody, panelProps } from "./changes-panel-body-test-helpers";

const mocks = vi.hoisted(() => ({ requestTree: vi.fn() }));

vi.mock("./file-browser-ignored", () => ({ requestFilesTree: mocks.requestTree }));
vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: () => ({ on: () => () => {} }) }));
vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: vi.fn() }) }));
vi.mock("./changes-panel-dialogs", () => ({
  DiscardDialog: () => null,
  AmendDialog: () => null,
  ResetDialog: () => null,
}));
vi.mock("./changes-panel-timeline", () => ({ ReviewProgressBar: () => null }));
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

const ignored = {
  sessionId: "session",
  listing: {
    version: 1,
    entries: [{ repository_name: "", path: "out", tree_path: "out", is_dir: true }],
  },
};

function panel(fileQuery: string) {
  return (
    <StateProvider>
      <TooltipProvider>
        <OwnedChangesPanelBody
          {...panelProps()}
          hasAnything={false}
          hasCommits={false}
          commits={[]}
          fileQuery={fileQuery}
          ignored={ignored}
        />
      </TooltipProvider>
    </StateProvider>
  );
}

afterEach(cleanup);

// @covers AC-UI-IGNORED-FILES-VISIBILITY-002.8
describe("Changes file filter over loaded ignored folders", () => {
  it("shows a matching loaded child without the no-match message or new reads", async () => {
    mocks.requestTree.mockResolvedValue({
      root: {
        name: "out",
        path: "out",
        is_dir: true,
        children: [{ name: "shot.png", path: "out/shot.png", is_dir: false }],
      },
    });
    const view = render(panel(""));
    fireEvent.click(screen.getByTestId("ignored-dir-out"));
    await screen.findByTestId("ignored-file-out-shot.png");

    view.rerender(panel("shot"));

    expect(screen.getByTestId("ignored-file-out-shot.png")).toBeTruthy();
    expect(screen.queryByTestId("changes-filter-no-matches")).toBeNull();
    expect(mocks.requestTree).toHaveBeenCalledOnce();
  });
});
