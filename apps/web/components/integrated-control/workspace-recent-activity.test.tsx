import { useState } from "react";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { WorkspaceRecentActivity } from "./workspace-recent-activity";

const read = vi.hoisted(() => vi.fn());
vi.mock("@/lib/api/domains/workspace-activity-api", () => ({ readWorkspaceActivity: read }));

afterEach(cleanup);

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

  function Picker() {
    const [selected, onSelect] = useState("");
    return (
      <WorkspaceRecentActivity
        selected={selected}
        onSelect={onSelect}
        revision={0}
        workspaces={[
          { id: "alpha", name: "Alpha" },
          { id: "beta", name: "Beta" },
        ]}
      />
    );
  }
  render(<Picker />);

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

it("ignores an earlier workspace response after switching", async () => {
  let finish!: (value: unknown) => void;
  read
    .mockReset()
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    )
    .mockResolvedValueOnce({ events: [], next_cursor: "" });
  const workspaces = [
    { id: "a", name: "A" },
    { id: "b", name: "B" },
  ];
  const props = { workspaces, revision: 0, onSelect: vi.fn() };
  const screenView = render(<WorkspaceRecentActivity {...props} selected="a" />);
  screenView.rerender(<WorkspaceRecentActivity {...props} selected="b" />);
  await screen.findByText("No activity in the past 24 hours.");
  await act(async () =>
    finish({
      events: [
        { id: "old", kind: "task_created", title: "Old task", occurred_at: "2026-12-04T12:00:00Z" },
      ],
      next_cursor: "",
    }),
  );
  expect(screen.queryByText("Old task")).toBeNull();
});
