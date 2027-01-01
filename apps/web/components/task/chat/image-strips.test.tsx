import { useState, type ReactNode } from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { RenderItem } from "@/hooks/use-processed-messages";
import type { SessionTimelineState } from "@/lib/types/session-timeline";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { projectChatRows } from "./projected-chat";
import { getItemKey } from "./message-list-shared";
import { IMAGE_STRIP_TEST_ID, wrapImageStrips, type ImageStripOptions } from "./image-strips";

afterEach(cleanup);

const IMAGE_BLOCK = { type: "image", data: "aW1hZ2U=", mime_type: "image/png" };
const UNAVAILABLE_BLOCK = { type: "image" };

function message(id: string, turnId: string, overrides: Partial<Message> = {}): Message {
  return {
    id,
    session_id: toSessionId("session-1"),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    content: "",
    type: "message",
    turn_id: turnId,
    metadata: { content_blocks: [IMAGE_BLOCK] },
    created_at: "2026-12-30T00:00:00Z",
    ...overrides,
  };
}

function imageItem(id: string, turnId: string, overrides: Partial<Message> = {}): RenderItem {
  return { type: "message", message: message(id, turnId, overrides) };
}

function rowElement(item: RenderItem) {
  const key = getItemKey(item);
  let content: string | ReactNode = null;
  if (key === "img-1") content = <StatefulRow />;
  else if (item.type === "message") content = item.message.content;
  return (
    <div key={key} id={`msg-${key}`} data-row={key}>
      {content}
    </div>
  );
}

function StatefulRow() {
  const [count, setCount] = useState(0);
  return (
    <button type="button" data-testid="stateful-row" onClick={() => setCount((value) => value + 1)}>
      {count}
    </button>
  );
}

function renderItems(items: RenderItem[], options?: ImageStripOptions) {
  return wrapImageStrips(items.map(rowElement), items, options);
}

function stripRows() {
  return screen
    .queryAllByTestId(IMAGE_STRIP_TEST_ID)
    .map((strip) => Array.from(strip.children).map((child) => child.getAttribute("data-row")));
}

function Group({ items, options }: { items: RenderItem[]; options?: ImageStripOptions }) {
  return <>{renderItems(items, options)}</>;
}

describe("image strips", () => {
  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.2
  it("wraps adjacent image-only rows of one turn in arrival order, including single images", () => {
    const single = render(<Group items={[imageItem("img-1", "turn-1")]} />);
    expect(stripRows()).toEqual([["img-1"]]);
    single.unmount();

    render(
      <Group
        items={[
          imageItem("img-1", "turn-1"),
          imageItem("img-2", "turn-1"),
          imageItem("img-3", "turn-1"),
        ]}
      />,
    );
    expect(stripRows()).toEqual([["img-1", "img-2", "img-3"]]);
    expect(document.querySelectorAll("#msg-img-1")).toHaveLength(1);
  });

  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.4
  it("appends an image to the current strip without remounting earlier rows", () => {
    const firstItem = imageItem("img-1", "turn-1");
    const secondItem = imageItem("img-2", "turn-1");
    const view = render(<Group items={[firstItem]} />);
    const firstRow = document.getElementById("msg-img-1");
    const button = screen.getByTestId("stateful-row");
    fireEvent.click(button);
    expect(button.textContent).toBe("1");

    view.rerender(<Group items={[firstItem, secondItem]} />);

    expect(document.getElementById("msg-img-1")).toBe(firstRow);
    expect(screen.getByTestId("stateful-row")).toBe(button);
    expect(screen.getByTestId("stateful-row").textContent).toBe("1");
    expect(stripRows()).toEqual([["img-1", "img-2"]]);
  });
});

describe("image strip boundaries", () => {
  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.2, AC-TASKS-IMAGE-THUMBNAILS-001.3
  it("ends a strip at a visible non-image row and at a turn change", () => {
    render(
      <Group
        items={[
          imageItem("img-1", "turn-1"),
          imageItem("caption", "turn-1", {
            content: "The result follows.",
            metadata: { content_blocks: [IMAGE_BLOCK] },
          }),
          imageItem("img-2", "turn-1"),
          imageItem("img-3", "turn-2"),
        ]}
      />,
    );

    expect(stripRows()).toEqual([["img-1"], ["img-2"], ["img-3"]]);
    expect(
      screen.getByText("The result follows.").closest(`[data-testid="${IMAGE_STRIP_TEST_ID}"]`),
    ).toBeNull();
  });

  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.3
  it("does not join rows with an unread divider or turn-change attachments into a shared strip", () => {
    const items = [
      imageItem("img-1", "turn-1"),
      imageItem("img-2", "turn-1"),
      imageItem("img-3", "turn-1"),
      imageItem("img-4", "turn-1"),
    ];
    render(<Group items={items} options={{ excludedItemKeys: new Set(["img-2", "img-3"]) }} />);

    expect(stripRows()).toEqual([["img-1"], ["img-4"]]);
    for (const excluded of ["img-2", "img-3"]) {
      const row = document.getElementById(`msg-${excluded}`);
      expect(row).not.toBeNull();
      expect(row?.closest(`[data-testid="${IMAGE_STRIP_TEST_ID}"]`)).toBeNull();
    }
  });

  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.2, AC-TASKS-IMAGE-THUMBNAILS-001.3
  it("breaks strips when timeline projection adds an activity row between otherwise adjacent images", () => {
    const items = [imageItem("img-1", "turn-1"), imageItem("img-2", "turn-1")];
    const timeline = {
      projection: "timeline_v1",
      rows: [
        { type: "message", id: "img-1", turn_id: "turn-1", message: message("img-1", "turn-1") },
        {
          type: "activity_group",
          id: "turn-group-tools",
          turn_id: "turn-1",
          count: 1,
          epoch: "1",
          revision: "1",
          last_id: "tool-1",
          latest_action: "tool_read",
          running: false,
          failed: false,
          cancelled: false,
          fold_eligible: true,
        },
        { type: "message", id: "img-2", turn_id: "turn-1", message: message("img-2", "turn-1") },
      ],
      turns: [],
      pending_actions: [],
      context: {},
      has_more: false,
    } as unknown as SessionTimelineState;
    const projected = projectChatRows(items, timeline);
    expect(projected.map((item) => (item.type === "message" ? item.message.id : item.id))).toEqual([
      "img-1",
      "turn-group-tools",
      "img-2",
    ]);

    render(<Group items={projected} />);

    expect(stripRows()).toEqual([["img-1"], ["img-2"]]);
  });

  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.5
  it("keeps an unavailable image in its arrival position inside the strip", () => {
    render(
      <Group
        items={[
          imageItem("img-1", "turn-1"),
          imageItem("img-2", "turn-1", { metadata: { content_blocks: [UNAVAILABLE_BLOCK] } }),
          imageItem("img-3", "turn-1"),
        ]}
      />,
    );

    expect(stripRows()).toEqual([["img-1", "img-2", "img-3"]]);
  });
});
