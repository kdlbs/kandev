import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { ArchivePreflightResult } from "@/hooks/use-archive-preflight";
import { TaskArchiveImpact } from "./task-archive-impact";

afterEach(cleanup);

const ARCHIVE_IMPACT_TEST_ID = "task-archive-impact";

const response = {
  repositories: [
    {
      repository_id: "repo-web",
      name: "web",
      branch: "feature/login",
      state: "dirty" as const,
      changed_files: 3,
    },
    { repository_id: "repo-web", name: "web", state: "unknown" as const, changed_files: 0 },
    { repository_id: "repo-api", name: "api", state: "dirty" as const, changed_files: 1 },
  ],
  blocked_subtasks: 1,
};

describe("TaskArchiveImpact", () => {
  it("shows one line per affected worktree and the blocked subtask explanation", () => {
    const preflight: ArchivePreflightResult = { status: "resolved", data: response };
    render(<TaskArchiveImpact preflight={preflight} showBlockedSubtasks />);

    expect(screen.getByText("Uncommitted files in this task")).toBeTruthy();
    expect(screen.getByText("web (feature/login): 3 files")).toBeTruthy();
    expect(screen.getByText("web: could not be checked")).toBeTruthy();
    expect(screen.getByText("api: 1 file")).toBeTruthy();
    expect(
      screen.getByText(
        "1 subtask uses this workspace and has not started. It cannot start while this task is archived.",
      ),
    ).toBeTruthy();
  });

  it("uses only markup that is valid inside a confirmation paragraph", () => {
    const preflight: ArchivePreflightResult = { status: "resolved", data: response };
    render(<TaskArchiveImpact preflight={preflight} showBlockedSubtasks />);

    const impact = screen.getByTestId(ARCHIVE_IMPACT_TEST_ID);
    expect(impact.matches("span")).toBe(true);
    expect(impact.querySelectorAll("div, p, ul, li")).toHaveLength(0);
    expect(screen.getAllByRole("listitem")).toHaveLength(3);
  });

  it("hides only the blocked subtask text when cascade is selected", () => {
    const preflight: ArchivePreflightResult = { status: "resolved", data: response };
    render(<TaskArchiveImpact preflight={preflight} showBlockedSubtasks={false} />);

    expect(screen.getByText("web (feature/login): 3 files")).toBeTruthy();
    expect(screen.queryByText(/cannot start while this task is archived/)).toBeNull();
  });

  it.each([{ status: "idle" }, { status: "loading" }, { status: "error" }] as const)(
    "renders nothing while preflight is $status",
    (preflight) => {
      render(<TaskArchiveImpact preflight={preflight} showBlockedSubtasks />);
      expect(screen.queryByTestId(ARCHIVE_IMPACT_TEST_ID)).toBeNull();
    },
  );

  it("renders nothing for a resolved empty response", () => {
    const preflight: ArchivePreflightResult = {
      status: "resolved",
      data: { repositories: [], blocked_subtasks: 0 },
    };
    render(<TaskArchiveImpact preflight={preflight} showBlockedSubtasks />);
    expect(screen.queryByTestId(ARCHIVE_IMPACT_TEST_ID)).toBeNull();
  });

  it("shows blocked subtasks when no repositories need a warning", () => {
    const preflight: ArchivePreflightResult = {
      status: "resolved",
      data: { repositories: [], blocked_subtasks: 2 },
    };
    render(<TaskArchiveImpact preflight={preflight} showBlockedSubtasks />);

    expect(screen.getByTestId(ARCHIVE_IMPACT_TEST_ID)).toBeTruthy();
    expect(screen.getByText(/2 subtasks use this workspace/)).toBeTruthy();
  });
});
