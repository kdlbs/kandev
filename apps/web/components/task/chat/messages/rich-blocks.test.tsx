import type { ReactNode } from "react";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { RichBlocks } from "./rich-blocks";
import { AgentMessageContent } from "./agent-message-content";
import { AgentImageGalleryProvider } from "@/components/task/chat/agent-image-gallery";

const copy = vi.hoisted(() => vi.fn().mockResolvedValue(undefined));
vi.mock("@/hooks/use-copy-to-clipboard", () => ({
  useCopyToClipboard: () => ({ copied: false, copy }),
}));

afterEach(cleanup);

const IMAGE_BLOCK = { type: "image", data: "aW1hZ2U=", mime_type: "image/png" };
const SECOND_IMAGE_BLOCK = { type: "image", data: "c2Vjb25k", mime_type: "image/jpeg" };
const UNAVAILABLE_BLOCK = { type: "image" };
const TILE_CLASSES = ["h-[72px]", "w-[104px]", "md:h-24", "md:w-36"];
const openAgentImage = (index: number, total: number) => `Open Agent image ${index} of ${total}`;

function message(overrides: Partial<Message> = {}): Message {
  return {
    id: "message-1",
    session_id: toSessionId("session-1"),
    task_id: toTaskId("task-1"),
    author_type: "agent",
    content: "",
    type: "message",
    metadata: { content_blocks: [IMAGE_BLOCK] },
    created_at: "2026-12-30T00:00:00Z",
    ...overrides,
  };
}

function Providers({ children }: { children: ReactNode }) {
  return (
    <StateProvider>
      <ToastProvider>
        <TooltipProvider>{children}</TooltipProvider>
      </ToastProvider>
    </StateProvider>
  );
}

function renderAgentMessage(comment: Message) {
  return render(
    <Providers>
      <AgentMessageContent
        comment={comment}
        showRaw={false}
        onToggleRaw={() => {}}
        showRichBlocks
        sessionId={comment.session_id}
        isTurnActive={false}
      />
    </Providers>,
  );
}

describe("RichBlocks image tiles", () => {
  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.1
  it("renders all images as fixed tiles in one wrapping row without the old card heading", () => {
    const { container } = render(
      <RichBlocks
        comment={message({
          metadata: { content_blocks: [IMAGE_BLOCK, SECOND_IMAGE_BLOCK] },
        })}
      />,
    );

    expect(screen.queryByText("Image", { exact: true })).toBeNull();
    const buttons = [
      screen.getByRole("button", { name: openAgentImage(1, 2) }),
      screen.getByRole("button", { name: openAgentImage(2, 2) }),
    ];
    expect(screen.getAllByRole("button", { name: /^Open Agent image / })).toHaveLength(2);
    const row = buttons[0].parentElement;
    expect(row).toBe(buttons[1].parentElement);
    expect(row?.className).toContain("flex");
    expect(row?.className).toContain("flex-wrap");
    expect(container.querySelector(".border-border\\/50.rounded-md.bg-background\\/60")).toBeNull();
    for (const [index, button] of buttons.entries()) {
      const img = button.querySelector("img");
      expect(img).not.toBeNull();
      for (const className of TILE_CLASSES) {
        expect(img?.className).toContain(className);
      }
      expect(img?.className).toContain("object-contain");
      expect(img?.className).toContain("bg-muted");
      expect(img?.getAttribute("src")).toBe(
        index === 0
          ? `data:image/png;base64,${IMAGE_BLOCK.data}`
          : `data:image/jpeg;base64,${SECOND_IMAGE_BLOCK.data}`,
      );
    }
  });

  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.5
  it("keeps an unavailable image as a status tile of the same size without affecting siblings", () => {
    render(
      <RichBlocks
        comment={message({
          metadata: { content_blocks: [UNAVAILABLE_BLOCK, IMAGE_BLOCK] },
        })}
      />,
    );

    const status = screen.getByRole("status");
    expect(status.textContent).toBe("Failed to load preview.");
    const unavailableTile = status.parentElement;
    const previewButton = screen.getByRole("button", { name: openAgentImage(1, 1) });
    const image = previewButton.querySelector("img");
    expect(unavailableTile).not.toBeNull();
    expect(image).not.toBeNull();
    expect(unavailableTile?.parentElement).toBe(previewButton.parentElement);
    for (const className of TILE_CLASSES) {
      expect(unavailableTile?.className).toContain(className);
      expect(image?.className).toContain(className);
    }
    expect(unavailableTile?.className).toContain("bg-muted");
  });

  // @covers AC-TASKS-IMAGE-THUMBNAILS-001.7
  it("keeps resource links in their current layout outside the image row", () => {
    render(
      <RichBlocks
        comment={message({
          metadata: {
            content_blocks: [
              { type: "resource_link", uri: "https://example.test/report", title: "Report" },
              IMAGE_BLOCK,
            ],
          },
        })}
      />,
    );

    const link = screen.getByRole("link", { name: "Report" });
    expect(link.getAttribute("href")).toBe("https://example.test/report");
    expect(link.getAttribute("target")).toBe("_blank");
    const row = screen.getByRole("button", { name: openAgentImage(1, 1) }).parentElement;
    expect(row?.contains(link)).toBe(false);
  });
});

// @covers AC-TASKS-IMAGE-THUMBNAILS-002.1, AC-TASKS-IMAGE-THUMBNAILS-002.6
describe("RichBlocks gallery context", () => {
  it("numbers thumbnails across messages of one turn and steps between them in the preview", async () => {
    const first = message({
      id: "image-1",
      turn_id: "turn-1",
      metadata: { content_blocks: [IMAGE_BLOCK] },
    });
    const second = message({
      id: "image-2",
      turn_id: "turn-1",
      metadata: { content_blocks: [SECOND_IMAGE_BLOCK] },
    });
    const otherTurn = message({
      id: "image-3",
      turn_id: "turn-2",
      metadata: { content_blocks: [IMAGE_BLOCK] },
    });
    render(
      <AgentImageGalleryProvider
        messages={[
          first,
          message({ id: "text-1", turn_id: "turn-1", content: "Working", metadata: undefined }),
          second,
          otherTurn,
        ]}
      >
        <RichBlocks comment={first} />
        <RichBlocks comment={second} />
        <RichBlocks comment={otherTurn} />
      </AgentImageGalleryProvider>,
    );

    expect(screen.getByRole("button", { name: openAgentImage(1, 2) })).toBeTruthy();
    expect(screen.getByRole("button", { name: openAgentImage(2, 2) })).toBeTruthy();
    expect(screen.getByRole("button", { name: openAgentImage(1, 1) })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: openAgentImage(2, 2) }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByTestId("question-image-counter").textContent).toBe("2 of 2");
    expect(within(dialog).getByTestId("question-image-next").getAttribute("aria-disabled")).toBe(
      "true",
    );
    fireEvent.click(within(dialog).getByTestId("question-image-previous"));
    expect(within(dialog).getByTestId("question-image-counter").textContent).toBe("1 of 2");
    expect(within(dialog).getByRole("img").getAttribute("src")).toBe(
      `data:image/png;base64,${IMAGE_BLOCK.data}`,
    );
  });
});

// @covers AC-TASKS-IMAGE-THUMBNAILS-001.6
describe("compact image-only messages", () => {
  it("omits the markdown body and action row for an image-only message", () => {
    const { container } = renderAgentMessage(
      message({ content: "", metadata: { content_blocks: [IMAGE_BLOCK] } }),
    );

    expect(screen.getByRole("button", { name: openAgentImage(1, 1) })).toBeTruthy();
    expect(container.querySelector(".markdown-body")).toBeNull();
    expect(screen.queryByText("(empty)", { exact: true })).toBeNull();
    expect(screen.queryByRole("button", { name: "Copy message to clipboard" })).toBeNull();
  });

  it("omits the action row for an unavailable-only image message", () => {
    renderAgentMessage(message({ metadata: { content_blocks: [UNAVAILABLE_BLOCK] } }));

    expect(screen.getByRole("status").textContent).toBe("Failed to load preview.");
    expect(screen.queryByRole("button", { name: "Copy message to clipboard" })).toBeNull();
  });

  it("keeps text and the action row for a mixed text and image message", () => {
    const { container } = renderAgentMessage(
      message({
        content: "The generated preview follows this answer.",
        metadata: { content_blocks: [IMAGE_BLOCK] },
      }),
    );

    expect(container.querySelector(".markdown-body")?.textContent).toContain(
      "The generated preview follows this answer.",
    );
    expect(screen.getByRole("button", { name: openAgentImage(1, 1) })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Copy message to clipboard" })).toBeTruthy();
  });
});
