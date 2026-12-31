import { memo } from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import {
  AgentImageGalleryProvider,
  collectAgentImages,
  useAgentImageGallery,
  type AgentImageEntry,
} from "./agent-image-gallery";

afterEach(cleanup);

const IMAGE_A = { type: "image", data: "aW1hZ2UtYQ==", mime_type: "image/png" };
const IMAGE_B = { type: "image", data: "aW1hZ2UtYg==", mime_type: "image/jpeg" };
const UNAVAILABLE = { type: "image" };
const URI_IMAGE = { type: "image", uri: "https://example.test/preview.png" };

const ONLY_ALT = "Agent image 1 of 1";

function message(id: string, overrides: Partial<Message> = {}): Message {
  return {
    id,
    session_id: toSessionId("session-1"),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    content: "",
    type: "message",
    created_at: "2026-12-30T00:00:00Z",
    ...overrides,
  };
}

function imageMessage(
  id: string,
  blocks: Array<Record<string, unknown>>,
  overrides: Partial<Message> = {},
): Message {
  return message(id, { metadata: { content_blocks: blocks }, ...overrides });
}

describe("collectAgentImages", () => {
  // @covers AC-TASKS-IMAGE-THUMBNAILS-002.1, AC-TASKS-IMAGE-THUMBNAILS-002.6
  it("orders available images by message and block, skips unavailable blocks, and numbers each turn", () => {
    const messages = [
      imageMessage("message-1", [IMAGE_A, UNAVAILABLE, URI_IMAGE, IMAGE_B], {
        turn_id: "turn-1",
      }),
      message("user-image", {
        author_type: "user",
        turn_id: "turn-1",
        metadata: { content_blocks: [IMAGE_A] },
      }),
      imageMessage("message-2", [IMAGE_B], { turn_id: "turn-2" }),
      imageMessage("message-3", [IMAGE_A, IMAGE_B], { turn_id: "turn-1" }),
      imageMessage("message-4", [UNAVAILABLE], { turn_id: "turn-3" }),
      imageMessage("no-turn-a", [IMAGE_A]),
      imageMessage("no-turn-b", [IMAGE_B]),
    ];

    const gallery = collectAgentImages(messages);

    expect(gallery.get("turn-1")).toEqual([
      {
        id: "message-1:0",
        src: `data:image/png;base64,${IMAGE_A.data}`,
        alt: "Agent image 1 of 5",
      },
      {
        id: "message-1:2",
        src: URI_IMAGE.uri,
        alt: "Agent image 2 of 5",
      },
      {
        id: "message-1:3",
        src: `data:image/jpeg;base64,${IMAGE_B.data}`,
        alt: "Agent image 3 of 5",
      },
      {
        id: "message-3:0",
        src: `data:image/png;base64,${IMAGE_A.data}`,
        alt: "Agent image 4 of 5",
      },
      {
        id: "message-3:1",
        src: `data:image/jpeg;base64,${IMAGE_B.data}`,
        alt: "Agent image 5 of 5",
      },
    ]);
    expect(gallery.get("turn-2")).toEqual([
      {
        id: "message-2:0",
        src: `data:image/jpeg;base64,${IMAGE_B.data}`,
        alt: ONLY_ALT,
      },
    ]);
    expect(gallery.get("turn-3")).toBeUndefined();
    expect(gallery.get("no-turn-a")?.map((entry) => entry.id)).toEqual(["no-turn-a:0"]);
    expect(gallery.get("no-turn-b")?.map((entry) => entry.id)).toEqual(["no-turn-b:0"]);
  });

  // @covers AC-TASKS-IMAGE-THUMBNAILS-002.1, AC-TASKS-IMAGE-THUMBNAILS-002.4
  it("returns an independent gallery from the provider when no provider wraps the message", () => {
    const entries = renderGalleryProbe(
      imageMessage("standalone", [IMAGE_A, UNAVAILABLE, IMAGE_B], { turn_id: "turn-1" }),
    );

    expect(entries.map((entry) => entry.alt)).toEqual(["Agent image 1 of 2", "Agent image 2 of 2"]);
  });
});

function renderGalleryProbe(messageValue: Message) {
  let latest: readonly AgentImageEntry[] = [];
  function Probe({ comment }: { comment: Message }) {
    latest = useAgentImageGallery(comment);
    return <div data-testid="gallery-probe">{latest.map((entry) => entry.alt).join("|")}</div>;
  }
  render(<Probe comment={messageValue} />);
  return latest;
}

describe("AgentImageGalleryProvider", () => {
  // @covers AC-TASKS-IMAGE-THUMBNAILS-002.4
  it("keeps its value and does not rerender thumbnails while only text updates stream", () => {
    const image = imageMessage("image-1", [IMAGE_A], { turn_id: "turn-1" });
    const firstText = message("text-1", {
      turn_id: "turn-1",
      content: "First",
      metadata: undefined,
    });
    const renders = vi.fn();
    let seen: readonly AgentImageEntry[] = [];
    const MemoProbe = memo(function MemoProbe({ comment }: { comment: Message }) {
      seen = useAgentImageGallery(comment);
      renders();
      return <div data-testid="probe">{seen.map((entry) => entry.alt).join("|")}</div>;
    });
    const view = render(
      <AgentImageGalleryProvider messages={[image, firstText]}>
        <MemoProbe comment={image} />
      </AgentImageGalleryProvider>,
    );
    const initialEntries = seen;
    expect(screen.getByTestId("probe").textContent).toBe(ONLY_ALT);
    expect(renders).toHaveBeenCalledTimes(1);

    const streamedText = { ...firstText, content: "First streamed token", updated_at: "later" };
    view.rerender(
      <AgentImageGalleryProvider messages={[image, streamedText]}>
        <MemoProbe comment={image} />
      </AgentImageGalleryProvider>,
    );

    expect(renders).toHaveBeenCalledTimes(1);
    expect(seen).toBe(initialEntries);
  });

  // @covers AC-TASKS-IMAGE-THUMBNAILS-002.4
  it("changes the value and total when another image message joins the turn", () => {
    const first = imageMessage("image-1", [IMAGE_A], { turn_id: "turn-1" });
    const second = imageMessage("image-2", [IMAGE_B], { turn_id: "turn-1" });
    const renders = vi.fn();
    let seen: readonly AgentImageEntry[] = [];
    const MemoProbe = memo(function MemoProbe({ comment }: { comment: Message }) {
      seen = useAgentImageGallery(comment);
      renders();
      return <div data-testid="probe">{seen.map((entry) => entry.alt).join("|")}</div>;
    });
    const view = render(
      <AgentImageGalleryProvider messages={[first]}>
        <MemoProbe comment={first} />
      </AgentImageGalleryProvider>,
    );
    expect(seen.map((entry) => entry.alt)).toEqual([ONLY_ALT]);

    view.rerender(
      <AgentImageGalleryProvider messages={[first, second]}>
        <MemoProbe comment={first} />
      </AgentImageGalleryProvider>,
    );

    expect(renders).toHaveBeenCalledTimes(2);
    expect(seen.map((entry) => entry.id)).toEqual(["image-1:0", "image-2:0"]);
    expect(seen.map((entry) => entry.alt)).toEqual(["Agent image 1 of 2", "Agent image 2 of 2"]);
  });
});

// @covers AC-TASKS-IMAGE-THUMBNAILS-002.1
it("keeps subagent images out of the parent turn's gallery", () => {
  const gallery = collectAgentImages([
    imageMessage("parent", [IMAGE_A], { turn_id: "turn-1" }),
    message("child", {
      turn_id: "turn-1",
      metadata: { content_blocks: [IMAGE_B], parent_tool_call_id: "task-call" },
    }),
  ]);

  expect(gallery.get("turn-1")?.map((entry) => entry.alt)).toEqual([ONLY_ALT]);
  expect(gallery.get("subagent:task-call")?.map((entry) => entry.id)).toEqual(["child:0"]);
});
