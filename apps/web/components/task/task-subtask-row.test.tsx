import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { makeTestPR } from "@/components/github/pr-status-chip.test-fixtures";
import type { TaskSubtask } from "@/hooks/domains/kanban/use-task-subtasks";
import { TaskSubtaskRow } from "./task-subtask-row";

afterEach(() => cleanup());

// @covers AC-INTEGRATIONS-GITHUB-MULTI-PR-STATUS-001.1
describe("TaskSubtaskRow multi-PR status", () => {
  it("renders the active running PR glyph despite a conflicted draft sibling", () => {
    render(
      <StateProvider
        initialState={{
          workspaces: { items: [], activeId: "workspace-1" },
          taskPRs: {
            byTaskId: {
              "subtask-1": [
                makeTestPR({
                  id: "draft-conflict",
                  task_id: "subtask-1",
                  pr_number: 3920,
                  mergeable_state: "draft",
                  has_merge_conflicts: true,
                }),
                makeTestPR({
                  id: "active-running",
                  task_id: "subtask-1",
                  pr_number: 5953,
                  head_sha: "head-a",
                  check_summary: {
                    head_sha: "head-a",
                    observed: 2,
                    skipped: 0,
                    display: { state: "pending", observed_at: "2026-12-04T12:00:00Z" },
                  },
                }),
              ],
            },
          },
        }}
      >
        <TaskSubtaskRow
          subtask={
            {
              id: "subtask-1",
              title: "Child task",
              state: "IN_PROGRESS",
              position: 0,
              createdAt: "",
            } as TaskSubtask
          }
        />
      </StateProvider>,
    );

    expect(screen.queryByTestId("pr-merge-conflict-warning")).toBeNull();
    expect(screen.getByTestId("pr-ci-progress-ring")).not.toBeNull();
  });
});
