import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { EMPTY_CHAT_CARD_SNAPSHOT, type ChatCardSnapshot } from "@/lib/plugins/chat-card-types";
import { ChatCardExpand } from "./chat-card-expand";

const TITLE = "Writable task board";
const OPEN_LARGER = "Open larger";

function snapshot(data: string, overrides: Partial<ChatCardSnapshot> = {}): ChatCardSnapshot {
  return {
    ...EMPTY_CHAT_CARD_SNAPSHOT,
    id: "chat-a",
    workspaceId: "ws-1",
    phase: "live",
    card: {
      id: "chat-a",
      draft: 1,
      title: TITLE,
      digest: "digest-a",
      ...(data ? { data } : {}),
    },
    title: TITLE,
    component: () => <div data-testid="expanded-card-body">Board body</div>,
    ...overrides,
  };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("ChatCardExpand", () => {
  it("opens a task card that also writes tasks", () => {
    render(<ChatCardExpand snapshot={snapshot("tasks tasks.write")} onRetry={vi.fn()} />);

    fireEvent.click(screen.getByRole("button", { name: OPEN_LARGER }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText(TITLE)).not.toBeNull();
    expect(within(dialog).getByText("Board body")).not.toBeNull();
  });

  it("opens a non-task live card in the wide dialog", () => {
    render(<ChatCardExpand snapshot={snapshot("")} onRetry={vi.fn()} />);

    fireEvent.click(screen.getByRole("button", { name: OPEN_LARGER }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText(TITLE)).not.toBeNull();
    expect(within(dialog).getByText("Board body")).not.toBeNull();
  });

  it("lets the dialog own scrolling while the task list uses its height", () => {
    render(<ChatCardExpand snapshot={snapshot("tasks tasks.write")} onRetry={vi.fn()} />);

    fireEvent.click(screen.getByRole("button", { name: OPEN_LARGER }));
    const body = screen.getByTestId("expanded-card-body").parentElement?.parentElement;
    expect(body?.className).toContain("[&_[data-testid='tasks-frame-scroll']]:max-h-none");
    expect(body?.className).toContain("[&_[data-testid='tasks-frame-scroll']]:overflow-visible");
  });
});

describe("ChatCardExpand crash fallback", () => {
  it("reports a runtime error and offers Open chat when the expanded card crashes", async () => {
    const fetchSpy = vi
      .fn<typeof fetch>()
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ value: { recorded: true } }), { status: 200 }),
      );
    vi.stubGlobal("fetch", fetchSpy);
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const Crash = () => {
      throw new TypeError("Boom\n  at Crash (card.js:1:1)");
    };

    render(
      <ChatCardExpand
        snapshot={snapshot("", {
          component: Crash,
          card: {
            id: "chat-a",
            draft: 1,
            title: TITLE,
            digest: "digest-crash",
            originTaskId: "task-1",
            originSessionId: "session-2",
          },
        })}
        onRetry={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: OPEN_LARGER }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByRole("alert")).not.toBeNull();
    expect(within(dialog).getByRole("link", { name: "Open chat" }).getAttribute("href")).toBe(
      "/t/task-1?from=card&sessionId=session-2",
    );
    await waitFor(() => expect(fetchSpy).toHaveBeenCalledTimes(1));
    expect(String(fetchSpy.mock.calls[0]?.[0])).toContain(
      "/api/plugins/chat-card/v1/runtime-error",
    );
    expect(JSON.parse(String(fetchSpy.mock.calls[0]?.[1]?.body))).toEqual({
      workspaceId: "ws-1",
      id: "chat-a",
      digest: "digest-crash",
      name: "TypeError",
      message: "Boom",
    });
  });

  it("shows a plain gone message in the expanded crash fallback when the origin chat is gone", () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const Crash = () => {
      throw new Error("Boom");
    };

    render(
      <ChatCardExpand
        snapshot={snapshot("", {
          component: Crash,
          card: {
            id: "chat-a",
            draft: 1,
            title: TITLE,
            digest: "digest-gone",
            originTaskId: "task-1",
          },
          refresh: {
            everyMinutes: 60,
            nextAt: "2027-01-02T00:00:00Z",
            running: false,
            paused: true,
            pauseReason: "chat_gone",
          },
        })}
        onRetry={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: OPEN_LARGER }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).queryByRole("link", { name: "Open chat" })).toBeNull();
    expect(
      within(dialog).getByText("The chat that made this card is no longer available."),
    ).not.toBeNull();
  });
});
