import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { WorkspaceRecentActivity } from "./workspace-recent-activity";

const read = vi.hoisted(() => vi.fn());
vi.mock("@/lib/api/domains/workspace-activity-api", () => ({ readWorkspaceActivity: read }));

it("pages through the selected workspace and links to the recorded task session", async () => {
  read
    .mockReset()
    .mockResolvedValueOnce({
      events: [
        {
          id: "start-s1",
          kind: "session_started",
          task_id: "task-1",
          session_id: "s1",
          title: "Build it",
          occurred_at: "2026-12-04T12:00:00Z",
        },
      ],
      next_cursor: "page-2",
    })
    .mockResolvedValueOnce({
      events: [
        {
          id: "finish-s1",
          kind: "session_finished",
          task_id: "task-2",
          title: "Finish it",
          occurred_at: "2026-12-04T11:00:00Z",
        },
      ],
      next_cursor: "",
    })
    .mockResolvedValueOnce({ events: [], next_cursor: "" });

  render(
    <WorkspaceRecentActivity
      revision={0}
      workspaces={[
        { id: "alpha", name: "Alpha" },
        { id: "beta", name: "Beta" },
      ]}
    />,
  );

  expect((await screen.findByRole("link", { name: "Build it" })).getAttribute("href")).toBe(
    "/t/task-1?sessionId=s1",
  );
  fireEvent.click(screen.getByRole("button", { name: "Show more" }));
  expect(await screen.findByRole("link", { name: "Finish it" })).toBeTruthy();
  expect(screen.getByRole("link", { name: "Build it" })).toBeTruthy();
  expect(read).toHaveBeenNthCalledWith(2, "alpha", "page-2", expect.any(AbortSignal));

  fireEvent.change(screen.getByRole("combobox", { name: "Workspace" }), {
    target: { value: "beta" },
  });
  await waitFor(() => expect(read).toHaveBeenNthCalledWith(3, "beta", "", expect.any(AbortSignal)));
  expect(await screen.findByText("No activity in the past 24 hours.")).toBeTruthy();
  expect(screen.queryByRole("link", { name: "Build it" })).toBeNull();
});
