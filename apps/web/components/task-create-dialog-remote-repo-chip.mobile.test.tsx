import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { selectionsFromLastUsedSources } from "./task-create-dialog-workspace-defaults";
import { RemoteRepoChip } from "./task-create-dialog-remote-repo-chip";
import {
  githubSite,
  makeAccessible,
  noopBranch,
  noopRemove,
  renderInProvider,
} from "./task-create-dialog-remote-repo-chip-test-support";

const touchDrawer = vi.hoisted(() => ({ enabled: false }));

vi.mock("@/hooks/use-compact-task-chrome", () => ({
  useTouchDrawer: () => touchDrawer.enabled,
}));

vi.mock("@/components/task/mobile/mobile-picker-sheet", () => ({
  MobilePickerSheet: ({
    open,
    title,
    contentTestId,
    trigger,
    children,
  }: {
    open: boolean;
    title: string;
    contentTestId?: string;
    trigger?: ReactNode;
    children: ReactNode;
  }) => (
    <>
      {trigger}
      {open ? (
        <div data-testid="mobile-picker-sheet">
          <h2>{title}</h2>
          <div data-testid={contentTestId}>{children}</div>
        </div>
      ) : null}
    </>
  ),
}));

afterEach(() => {
  cleanup();
  touchDrawer.enabled = false;
});

describe("RemoteRepoChip mobile picker", () => {
  it("uses sheet navigation and touch-sized repository and branch controls", () => {
    touchDrawer.enabled = true;
    const [restored] = selectionsFromLastUsedSources([
      { kind: "repository", github_url: "https://github.com/acme/site", base_branch: "main" },
    ]);
    if (restored?.kind !== "remote") throw new Error("Missing remote repository");
    renderInProvider(
      <RemoteRepoChip
        row={restored}
        branches={[{ name: "main", type: "remote" }]}
        branchesLoading={false}
        accessibleRepos={makeAccessible({ repos: [githubSite()] })}
        onURLChange={vi.fn()}
        onBranchChange={noopBranch}
        onRemove={noopRemove}
      />,
    );

    const repositoryTrigger = screen.getByTestId("remote-repo-chip-trigger");
    const branchTrigger = screen.getByTestId("remote-branch-chip-trigger");
    expect(repositoryTrigger.textContent).toBe("acme/site");
    expect(repositoryTrigger.querySelector(".tabler-icon-brand-github")).toBeTruthy();
    expect(repositoryTrigger.className).toContain("min-h-11");
    expect(branchTrigger.className).toContain("min-h-11");

    fireEvent.click(repositoryTrigger);
    expect(screen.getByTestId("mobile-picker-sheet")).toBeTruthy();
    expect(screen.getByTestId("remote-repo-popover-content")).toBeTruthy();
  });
});
