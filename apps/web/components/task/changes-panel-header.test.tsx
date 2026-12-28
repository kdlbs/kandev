import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ChangesPanelHeader, PullDropdown } from "./changes-panel-header";
import {
  ChangesPanelHeaderLeft,
  ChangesPanelHeaderMenuActions,
} from "./changes-panel-header-actions";
import { useChangesFileFilter } from "./changes-panel-file-filter";

vi.mock("@kandev/ui/button", () => ({
  Button: ({ children, ...props }: React.ButtonHTMLAttributes<HTMLButtonElement>) => (
    <button {...props}>{children}</button>
  ),
}));

vi.mock("@kandev/ui/dropdown-menu", () => ({
  DropdownMenu: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DropdownMenuContent: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  DropdownMenuLabel: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DropdownMenuSeparator: () => <hr />,
  DropdownMenuCheckboxItem: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DropdownMenuItem: ({
    children,
    onSelect,
    ...props
  }: {
    children: React.ReactNode;
    onSelect?: () => void;
  }) => (
    <div role="menuitem" onClick={onSelect} {...props}>
      {children}
    </div>
  ),
}));

vi.mock("@kandev/ui/tooltip", () => ({
  Tooltip: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  TooltipContent: ({ children }: { children: React.ReactNode }) => (
    <div data-testid="tooltip-content">{children}</div>
  ),
  TooltipTrigger: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("./panel-primitives", () => ({
  PanelHeaderBarSplit: ({
    left,
    right,
    overflow,
  }: {
    left?: ReactNode;
    right?: ReactNode;
    overflow?: ReactNode;
  }) => (
    <div>
      <div data-testid="header-left">{left}</div>
      <div data-testid="header-right">{right}</div>
      <div data-testid="header-overflow">{overflow}</div>
    </div>
  ),
  PanelHeaderBar: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  PanelHeaderOverflowMenu: ({ children }: { children: ReactNode }) => <div>{children}</div>,
}));

vi.mock("./changes-panel-per-repo-menu", () => ({
  PerRepoPullMenu: () => null,
}));

vi.mock("./remote-contribution-header-actions", () => ({
  RemoteContributionHeaderActions: () => null,
}));

const VIEW_SETTINGS = { showIgnored: false, saving: false, onShowIgnoredChange: () => {} };

afterEach(cleanup);

describe("PullDropdown remote safety", () => {
  it("keeps the configured-upstream reason reachable while Pull is disabled", () => {
    render(
      <PullDropdown
        behindCount={0}
        pullDisabled
        pullDisabledReason="Pull requires a configured upstream for this checkout."
        isLoading={false}
        loadingOperation={null}
        repoNames={[""]}
        perRepoStatus={[]}
        onRepoPull={vi.fn()}
        onRepoRebase={vi.fn()}
        onRepoMerge={vi.fn()}
      />,
    );

    const pullButton = screen.getByRole("button", { name: /Pull/ });
    expect(pullButton).toHaveProperty("disabled", true);
    expect(pullButton.parentElement?.getAttribute("tabindex")).toBe("0");
    expect(screen.getByText("Pull requires a configured upstream for this checkout.")).toBeTruthy();
    expect(
      screen.queryByText(
        "Current PR history is unavailable. The checkout history is shown without assuming a rewrite.",
      ),
    ).toBeNull();
  });
});

describe("ChangesPanelHeaderMenuActions", () => {
  it("offers Diff for the narrow settings menu", () => {
    const onOpenDiffAll = vi.fn();
    render(<ChangesPanelHeaderMenuActions onOpenDiffAll={onOpenDiffAll} />);
    fireEvent.click(screen.getByRole("menuitem", { name: "Diff" }));
    expect(onOpenDiffAll).toHaveBeenCalledOnce();
  });
});

describe("ChangesPanelHeaderLeft feedback", () => {
  it("keeps initial loading visible when review actions are unavailable", () => {
    const { container } = render(
      <ChangesPanelHeaderLeft
        showDiffReview={false}
        refreshStatus="loading"
        hasPriorData={false}
        failedRepositories={[]}
      />,
    );

    expect(screen.getByRole("status").textContent).toContain("Loading changes...");
    expect(container.querySelector("[data-testid='changes-refresh-status']")).not.toBeNull();
    expect(screen.queryByRole("button", { name: "Review" })).toBeNull();
  });

  it("places refresh status after Review and shows a localized Review tooltip", () => {
    const onOpenReview = vi.fn();
    render(
      <ChangesPanelHeaderLeft
        showDiffReview
        primaryOnly
        onOpenReview={onOpenReview}
        refreshStatus="loading"
        hasPriorData
        failedRepositories={[]}
      />,
    );

    const review = screen.getByRole("button", { name: "Review" });
    const status = screen.getByTestId("changes-refresh-status");
    expect(review.compareDocumentPosition(status) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(
      screen.getAllByTestId("tooltip-content").some((item) => item.textContent === "Review"),
    ).toBe(true);
    fireEvent.click(review);
    expect(onOpenReview).toHaveBeenCalledTimes(1);
  });
});

type HeaderProps = React.ComponentProps<typeof ChangesPanelHeader>;

function headerProps(overrides: Partial<HeaderProps> = {}): HeaderProps {
  return {
    refreshStatus: null,
    hasPriorData: false,
    failedRepositories: [],
    hasChanges: true,
    hasCommits: true,
    hasPRFiles: false,
    hasPRCommits: false,
    displayBranch: "feature/x",
    baseBranchDisplay: "main",
    behindCount: 0,
    isLoading: false,
    loadingOperation: null,
    repoNames: [""],
    perRepoStatus: [],
    onRepoPull: vi.fn(),
    onRepoRebase: vi.fn(),
    onRepoMerge: vi.fn(),
    credentialDisplay: null,
    comparisonTargets: [],
    taskId: null,
    viewSettings: VIEW_SETTINGS,
    ...overrides,
  };
}

function ChangesHeaderWithFilter({
  hasChanges = true,
  hasCommits = true,
  hasPRFiles = false,
  hasPRCommits = false,
  showIgnored = false,
}: {
  hasChanges?: boolean;
  hasCommits?: boolean;
  hasPRFiles?: boolean;
  hasPRCommits?: boolean;
  showIgnored?: boolean;
} = {}) {
  const fileFilter = useChangesFileFilter("task/session/environment");
  return (
    <ChangesPanelHeader
      {...headerProps({
        fileFilter,
        hasChanges,
        hasCommits,
        hasPRFiles,
        hasPRCommits,
        viewSettings: { ...VIEW_SETTINGS, showIgnored },
      })}
    />
  );
}

const SEARCH_FILES = "Search files";
const SEARCH_FILES_PLACEHOLDER = "Search files...";
const CLOSE_SEARCH = "Close search";

describe("ChangesPanelHeader file search", () => {
  it("shows search then view settings as the last right-side actions", () => {
    render(<ChangesHeaderWithFilter />);

    const right = screen.getByTestId("header-right");
    const searchButton = within(right).getByRole("button", { name: SEARCH_FILES });
    const rightButtons = within(right).getAllByRole("button");
    expect(rightButtons.at(-2)).toBe(searchButton);
    expect(rightButtons.at(-1)).toBe(within(right).getByRole("button", { name: "View settings" }));
    expect(
      screen.getAllByTestId("tooltip-content").some((item) => item.textContent === SEARCH_FILES),
    ).toBe(true);
    expect(
      within(screen.getByTestId("header-overflow")).queryByRole("button", {
        name: SEARCH_FILES,
      }),
    ).toBeNull();
  });

  it("offers search when only provider commits are present", () => {
    render(<ChangesHeaderWithFilter hasChanges={false} hasCommits={false} hasPRCommits />);

    expect(screen.getByRole("button", { name: SEARCH_FILES })).toBeTruthy();
  });

  it("offers search on a clean branch while ignored files are shown", () => {
    render(<ChangesHeaderWithFilter hasChanges={false} hasCommits={false} showIgnored />);

    expect(screen.getByRole("button", { name: SEARCH_FILES })).toBeTruthy();
  });

  it("keeps the search button available when live changes disappear while open", async () => {
    const view = render(<ChangesHeaderWithFilter />);

    fireEvent.click(screen.getByRole("button", { name: SEARCH_FILES }));
    const input = screen.getByPlaceholderText(SEARCH_FILES_PLACEHOLDER);
    await waitFor(() => expect(document.activeElement).toBe(input));

    view.rerender(<ChangesHeaderWithFilter hasChanges={false} hasCommits={false} />);
    fireEvent.keyDown(input, { key: "Escape" });

    await waitFor(() => expect(screen.queryByPlaceholderText(SEARCH_FILES_PLACEHOLDER)).toBeNull());
    const searchButton = screen.getByRole("button", { name: SEARCH_FILES });
    expect(searchButton).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(searchButton));
  });

  it("hides the search button when the panel has no reviewable content", () => {
    render(
      <ChangesPanelHeader
        {...headerProps({
          hasChanges: false,
          hasCommits: false,
          hasPRFiles: false,
          fileFilter: undefined,
        })}
      />,
    );

    expect(screen.queryByRole("button", { name: SEARCH_FILES })).toBeNull();
  });

  it("replaces the header with a focused search bar and closes on Escape", async () => {
    render(<ChangesHeaderWithFilter />);

    fireEvent.click(screen.getByRole("button", { name: SEARCH_FILES }));
    const input = screen.getByPlaceholderText(SEARCH_FILES_PLACEHOLDER);
    await waitFor(() => expect(document.activeElement).toBe(input));
    expect(screen.queryByTestId("header-left")).toBeNull();
    expect(screen.queryByTestId("header-right")).toBeNull();

    fireEvent.change(input, { target: { value: "button" } });
    expect((input as HTMLInputElement).value).toBe("button");

    fireEvent.keyDown(input, { key: "Escape" });

    await waitFor(() => expect(screen.queryByPlaceholderText(SEARCH_FILES_PLACEHOLDER)).toBeNull());
    expect(screen.getByTestId("header-right")).toBeTruthy();
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole("button", { name: SEARCH_FILES })),
    );
  });

  it("closes search with the labelled close button and clears the query", async () => {
    render(<ChangesHeaderWithFilter />);

    fireEvent.click(screen.getByRole("button", { name: SEARCH_FILES }));
    const input = screen.getByPlaceholderText(SEARCH_FILES_PLACEHOLDER);
    fireEvent.change(input, { target: { value: "button" } });
    fireEvent.click(screen.getByRole("button", { name: CLOSE_SEARCH }));

    await waitFor(() => expect(screen.queryByPlaceholderText(SEARCH_FILES_PLACEHOLDER)).toBeNull());
    fireEvent.click(screen.getByRole("button", { name: SEARCH_FILES }));
    expect((screen.getByPlaceholderText(SEARCH_FILES_PLACEHOLDER) as HTMLInputElement).value).toBe(
      "",
    );
  });
});
