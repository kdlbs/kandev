import { TranscriptInspectionContext } from "./chat-motion";
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { createAppStore } from "@/lib/state/store";
import { SessionTimeline } from "@/hooks/domains/session/use-session-timeline";
import { sessionId, taskId, type Message } from "@/lib/types/http";
import type { ActivitySummary, TimelineWindow } from "@/lib/types/session-timeline";
import * as api from "@/lib/api/domains/session-api";
import { TimelineInspection, TimelineMembers } from "./timeline-inspection";
import { ActivityDisclosures, useActivityDisclosure } from "./messages/activity-disclosure";
import { createMessageHistorySelector } from "./message-history";
import { findUnreadDividerItemId } from "@/lib/session-unread-divider";
import type { RenderItem } from "@/hooks/use-processed-messages";
import { ApiError } from "@/lib/api/client";

const summary: ActivitySummary = {
  count: 300,
  tool_count: 300,
  epoch: "epoch",
  last_id: "last",
  latest_action: "tool_read",
  running: true,
  failed: false,
  cancelled: false,
  fold_eligible: false,
  revision: "1",
};
function page(id: string): TimelineWindow {
  const message: Message = {
    id,
    session_id: sessionId("s"),
    task_id: taskId("t"),
    turn_id: "turn",
    author_type: "user",
    type: "message",
    content: "repeat",
    created_at: "2026-12-23T12:00:00Z",
  };
  return {
    projection: "timeline_v1",
    rows: [{ type: "message", id, turn_id: "turn", message }],
    has_more: false,
    turns: [],
    pending_actions: [],
    context: {},
  };
}
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const LOAD_OLDER = "Load older messages";

function activityGroup(view: SessionTimeline, header: ActivitySummary) {
  return (
    <TimelineInspection.Provider value={{ view, rows: [] }}>
      <TimelineMembers kind="activity" owner="run" summary={header}>
        {(rows) => <div>{rows.map((r) => r.id).join(",")}</div>}
      </TimelineMembers>
    </TimelineInspection.Provider>
  );
}

it("live paging loads just the opened owner and retries inline", async () => {
  const view = new SessionTimeline(createAppStore(), "s");
  const fetch = vi
    .spyOn(api, "readTimelineMembers")
    .mockRejectedValueOnce(new Error("offline"))
    .mockResolvedValueOnce({ ...page("b"), before: "b" })
    .mockResolvedValueOnce(page("a"));
  render(
    <TimelineInspection.Provider value={{ view, rows: [] }}>
      <TimelineMembers kind="activity" owner="run" summary={summary}>
        {(rows) => <div>{rows.map((r) => r.id).join(",")}</div>}
      </TimelineMembers>
    </TimelineInspection.Provider>,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Retry" }));
  fireEvent.click(await screen.findByRole("button", { name: LOAD_OLDER }));
  await screen.findByText("a,b");
  expect(fetch.mock.calls[2][1]).toMatchObject({ before: "b", owner: "run", epoch: "epoch" });
  view.close();
});

it("nested target requests only the next child on the locator path", async () => {
  const view = new SessionTimeline(createAppStore(), "s");
  const fetch = vi.spyOn(api, "readTimelineMembers").mockResolvedValue(page("nested"));
  render(
    <TimelineInspection.Provider value={{ view, rows: [], path: ["parent", "nested", "hit"] }}>
      <TimelineMembers kind="children" owner="parent" summary={summary}>
        {(rows) => <div>{rows[0]?.id}</div>}
      </TimelineMembers>
    </TimelineInspection.Provider>,
  );
  await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
  expect(fetch.mock.calls[0][1]).toMatchObject({ around: "nested", owner: "parent" });
  view.close();
});

it("does not cancel an older members page when live activity advances", async () => {
  const view = new SessionTimeline(createAppStore(), "s");
  const older = Promise.withResolvers<TimelineWindow>();
  const fetch = vi
    .spyOn(api, "readTimelineMembers")
    .mockResolvedValueOnce({ ...page("b"), before: "b" })
    .mockReturnValueOnce(older.promise)
    .mockResolvedValue(page("a"));
  const renderGroup = (header: ActivitySummary) => (
    <TimelineInspection.Provider value={{ view, rows: [] }}>
      <TimelineMembers kind="activity" owner="run" summary={header}>
        {(rows) => <div>{rows.map((r) => r.id).join(",")}</div>}
      </TimelineMembers>
    </TimelineInspection.Provider>
  );
  const screenView = render(renderGroup(summary));
  fireEvent.click(await screen.findByRole("button", { name: LOAD_OLDER }));
  await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
  screenView.rerender(renderGroup({ ...summary, count: 301, epoch: "new-prefix", revision: "2" }));
  expect(fetch.mock.calls[1][2]?.aborted).toBe(false);
  older.resolve(page("a"));
  await screen.findByText("a,b");
  view.close();
});

it("re-resolves the inspected member when its old group disappears", async () => {
  const view = new SessionTimeline(createAppStore(), "s");
  const fetch = vi
    .spyOn(api, "readTimelineMembers")
    .mockResolvedValueOnce({ ...page("b"), before: "b" })
    .mockRejectedValueOnce(new ApiError("Missing group", 404, {}))
    .mockResolvedValue(page("b"));
  const locate = vi
    .spyOn(api, "readTimelinePage")
    .mockResolvedValue({ ...page("b"), path: ["new-group", "b"] });
  const renderGroup = (owner: string, path?: string[]) => (
    <TimelineInspection.Provider value={{ view, rows: [], path }}>
      <TimelineMembers kind="activity" owner={owner} summary={summary}>
        {(rows) => <div>{rows.map((r) => r.id).join(",")}</div>}
      </TimelineMembers>
    </TimelineInspection.Provider>
  );
  const screenView = render(renderGroup("run"));
  fireEvent.click(await screen.findByRole("button", { name: LOAD_OLDER }));
  await waitFor(() => expect(locate.mock.calls[0]?.[1]).toEqual({ around: "b" }));
  screenView.rerender(renderGroup("new-group", ["new-group", "b"]));
  await screen.findByText("b");
  expect(fetch.mock.calls.at(-1)?.[1]).toMatchObject({ owner: "new-group", around: "b" });
  expect(screen.queryByRole("alert")).toBeNull();
  view.close();
});

it("keeps a lazily loaded disclosure open when the window changes", async () => {
  const view = new SessionTimeline(createAppStore(), "s");
  function Lazy() {
    const [open, toggle] = useActivityDisclosure("agent", "not-in-window");
    return <button onClick={() => toggle(true)}>{open ? "open" : "closed"}</button>;
  }
  const tree = (messages: Message[]) => (
    <TimelineInspection.Provider value={{ view, rows: [] }}>
      <ActivityDisclosures sessionId="s" messages={messages}>
        <Lazy />
      </ActivityDisclosures>
    </TimelineInspection.Provider>
  );
  const screenView = render(tree([]));
  fireEvent.click(screen.getByRole("button"));
  const live = page("a").rows[0];
  screenView.rerender(tree(live.type === "message" ? [live.message] : []));
  expect(screen.getByRole("button").textContent).toBe("open");
  view.close();
});

it("shows new members after older ones were loaded", async () => {
  const view = new SessionTimeline(createAppStore(), "s");
  const fetch = vi
    .spyOn(api, "readTimelineMembers")
    .mockResolvedValueOnce({ ...page("b"), before: "b" })
    .mockResolvedValueOnce(page("a"))
    .mockResolvedValue({ ...page("b"), before: "b", rows: [...page("b").rows, ...page("c").rows] });
  const screenView = render(activityGroup(view, summary));
  fireEvent.click(await screen.findByRole("button", { name: LOAD_OLDER }));
  await screen.findByText("a,b");
  screenView.rerender(activityGroup(view, { ...summary, count: 301, revision: "2" }));
  await screen.findByText("a,b,c");
  expect(fetch.mock.calls[2][1]).not.toHaveProperty("before");
  view.close();
});

it("keeps the unread divider after a group that grew past the read cursor", () => {
  const items: RenderItem[] = [
    {
      type: "turn_group",
      id: "run",
      turnId: "turn",
      messages: [],
      projected: {
        ...summary,
        type: "activity_group",
        id: "run",
        turn_id: "turn",
        read_cursor: "read",
      },
    },
    { type: "message", message: (page("after").rows[0] as { message: Message }).message },
  ];
  expect(findUnreadDividerItemId(items, "read")).toBe("after");
});

it("prompt navigation retains identical prompts separated by a collapsed run", async () => {
  const store = createAppStore();
  const view = new SessionTimeline(store, "s");
  const window = page("a");
  window.rows.push(
    { ...summary, type: "activity_group", turn_id: "turn", id: "run" },
    ...page("b").rows,
  );
  await view.refresh(async () => window);
  expect(createMessageHistorySelector("s")(store.getState()).map((e) => e.content)).toEqual([
    "repeat",
    "repeat",
  ]);
  view.close();
});

// @covers AC-UI-TRANSCRIPT-AUTO-SCROLL-001.5
it("reloading an open group and subagent does not inspect them again", async () => {
  const inspect = vi.fn();
  vi.spyOn(api, "readTimelineMembers").mockImplementation(async () => page("member"));
  const childToggle = "child-toggle";
  const loaded = "Child loaded";
  function Disclosure({ agent = false }: { agent?: boolean }) {
    const [open, toggle] = useActivityDisclosure(agent ? "agent" : "group", "run");
    return (
      <div className="chat-message-list" id={agent ? "msg-agent" : "msg-run"}>
        <button
          data-testid={agent ? childToggle : "activity-toggle"}
          aria-expanded={open}
          onClick={toggle}
        />
        {open && (
          <TimelineMembers kind={agent ? "children" : "activity"} owner="run" summary={summary}>
            {() => (agent ? <span>Child loaded</span> : <Disclosure agent />)}
          </TimelineMembers>
        )}
      </div>
    );
  }
  const chat = (view: SessionTimeline | null) => (
    <TranscriptInspectionContext.Provider value={inspect}>
      <TimelineInspection.Provider value={view && { view, rows: [] }}>
        <ActivityDisclosures sessionId="s" messages={[]}>
          <Disclosure />
        </ActivityDisclosures>
      </TimelineInspection.Provider>
    </TranscriptInspectionContext.Provider>
  );
  const first = new SessionTimeline(createAppStore(), "s");
  const second = new SessionTimeline(createAppStore(), "s");
  const { rerender } = render(chat(first));
  fireEvent.click(screen.getByTestId("activity-toggle"));
  fireEvent.click(await screen.findByTestId(childToggle));
  await screen.findByText(loaded);
  expect(inspect).toHaveBeenCalledTimes(3);
  expect(inspect).toHaveBeenLastCalledWith({
    anchor: screen.getByTestId(childToggle),
    revealGroup: false,
  });
  rerender(chat(null));
  first.close();
  expect(screen.queryByText(loaded)).toBeNull();
  rerender(chat(second));
  await screen.findByText(loaded);
  expect(inspect).toHaveBeenCalledTimes(3);
  fireEvent.click(screen.getByTestId(childToggle));
  expect(screen.queryByText(loaded)).toBeNull();
  fireEvent.click(screen.getByTestId(childToggle));
  await screen.findByText(loaded);
  expect(inspect).toHaveBeenCalledTimes(5);
  const group = screen.getByTestId("activity-toggle");
  fireEvent.click(group);
  fireEvent.click(group);
  await screen.findByText(loaded);
  expect(inspect).toHaveBeenCalledTimes(8);
  expect(inspect).toHaveBeenLastCalledWith({ anchor: group, revealGroup: true });
  fireEvent.click(group);
  fireEvent.click(group);
  fireEvent.wheel(group, { deltaY: -30 });
  await screen.findByText(loaded);
  expect(inspect).toHaveBeenCalledTimes(10);
  fireEvent.click(group);
  fireEvent.click(group);
  rerender(chat(null));
  second.close();
  const third = new SessionTimeline(createAppStore(), "s");
  rerender(chat(third));
  await screen.findByText(loaded);
  expect(inspect).toHaveBeenCalledTimes(12);
  third.close();
});

it("keeps a standalone subagent header in view when children exceed the viewport", async () => {
  vi.spyOn(api, "readTimelineMembers").mockImplementation(async () => page("member"));
  const view = new SessionTimeline(createAppStore(), "s");
  const inspect = vi.fn();
  function Agent() {
    const [open, toggle] = useActivityDisclosure("agent", "standalone");
    return (
      <div className="chat-message-list" style={{ height: 400, overflow: "auto" }}>
        <div id="msg-standalone">
          <button onClick={toggle} aria-expanded={open}>
            Show agent
          </button>
          {open && (
            <TimelineMembers kind="children" owner="standalone" summary={summary}>
              {() => <div style={{ height: 1200 }}>Long output</div>}
            </TimelineMembers>
          )}
        </div>
      </div>
    );
  }
  render(
    <TranscriptInspectionContext.Provider value={inspect}>
      <TimelineInspection.Provider value={{ view, rows: [] }}>
        <ActivityDisclosures sessionId="s" messages={[]}>
          <Agent />
        </ActivityDisclosures>
      </TimelineInspection.Provider>
    </TranscriptInspectionContext.Provider>,
  );
  const anchor = screen.getByText("Show agent");
  fireEvent.click(anchor);
  await screen.findByText("Long output");
  expect(inspect.mock.calls).toEqual([[{ anchor, revealGroup: false }]]);
  view.close();
});
