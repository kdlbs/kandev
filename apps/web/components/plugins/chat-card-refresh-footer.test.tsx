import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { formatChatCardRefreshTime } from "@/lib/plugins/chat-card-refresh-time";
import type { ChatCardRefresh } from "@/lib/plugins/chat-card-types";
import { ChatCardRefreshFooter } from "./chat-card-refresh-footer";

const state = vi.hoisted(() => ({
  touch: false,
  refresh: vi.fn(),
}));

vi.mock("@/lib/plugins/chat-card", () => ({ refreshChatCard: state.refresh }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: state.touch, isFinePointer: !state.touch }),
}));

const NEXT_AT = "2027-01-02T09:30:00Z";
const NEXT_TIME = formatChatCardRefreshTime(NEXT_AT);

function scheduled(overrides: Partial<ChatCardRefresh> = {}): ChatCardRefresh {
  return {
    everyMinutes: 60,
    nextAt: NEXT_AT,
    running: false,
    paused: false,
    ...overrides,
  };
}

beforeEach(() => {
  state.refresh.mockReset();
  state.touch = false;
});

afterEach(() => {
  cleanup();
});

describe("ChatCardRefreshFooter", () => {
  it("renders no footer for a card without a schedule", () => {
    const { container } = render(<ChatCardRefreshFooter id="card-1" />);

    expect(container.firstChild).toBeNull();
  });

  it("shows the frequency, never-updated state, next time and actions", () => {
    render(<ChatCardRefreshFooter id="card-1" refresh={scheduled()} />);

    expect(screen.getByText("Updates every 1 h")).not.toBeNull();
    expect(screen.getByText("Not updated yet")).not.toBeNull();
    expect(screen.getByText(`Next ${NEXT_TIME}`)).not.toBeNull();
    expect(screen.getByRole("button", { name: "Pause" }).hasAttribute("disabled")).toBe(false);
    expect(screen.getByRole("button", { name: "Stop updates" }).hasAttribute("disabled")).toBe(
      false,
    );
  });

  it("uses the next occurrence for daily time and hides the redundant next label", () => {
    render(
      <ChatCardRefreshFooter
        id="card-1"
        refresh={scheduled({ everyMinutes: undefined, dailyAt: "08:00", timezone: "UTC" })}
      />,
    );

    expect(screen.getByText(`Updates daily at ${NEXT_TIME}`)).not.toBeNull();
    expect(screen.queryByText(`Next ${NEXT_TIME}`)).toBeNull();
  });

  it.each([
    [30, "Updates every 30 min"],
    [90, "Updates every 90 min"],
    [120, "Updates every 2 h"],
    [1440, "Updates every 24 h"],
  ])("formats a %s minute interval as %s", (everyMinutes, expected) => {
    render(<ChatCardRefreshFooter id="card-1" refresh={scheduled({ everyMinutes })} />);

    expect(screen.getByText(expected)).not.toBeNull();
  });

  it.each([
    [scheduled({ updatedAt: NEXT_AT }), `Last updated ${NEXT_TIME}`],
    [scheduled({ running: true }), "Updating"],
    [scheduled({ error: "send" }), "Last update failed"],
    [scheduled({ paused: true, pauseReason: "user" }), "Paused"],
    [scheduled({ paused: true, pauseReason: "failures" }), "Paused after 3 failed updates"],
    [
      scheduled({ paused: true, pauseReason: "chat_gone" }),
      "The chat that updates this card is gone. Ask a chat to set it again.",
    ],
  ])("shows refresh state %s", (refresh, status) => {
    render(<ChatCardRefreshFooter id="card-1" refresh={refresh} />);

    expect(screen.getByText(status)).not.toBeNull();
  });

  it("hides next time while paused", () => {
    render(
      <ChatCardRefreshFooter
        id="card-1"
        refresh={scheduled({ paused: true, pauseReason: "user" })}
      />,
    );

    expect(screen.queryByText(`Next ${NEXT_TIME}`)).toBeNull();
  });

  it("disables both actions while a request runs and sends the selected action", async () => {
    const request = Promise.withResolvers<void>();
    state.refresh.mockReturnValueOnce(request.promise);
    render(<ChatCardRefreshFooter id="card-1" refresh={scheduled()} />);

    fireEvent.click(screen.getByRole("button", { name: "Pause" }));
    const pause = screen.getByRole("button", { name: "Pause" });
    const stop = screen.getByRole("button", { name: "Stop updates" });
    await waitFor(() => {
      expect(pause.hasAttribute("disabled")).toBe(true);
      expect(stop.hasAttribute("disabled")).toBe(true);
    });
    expect(state.refresh).toHaveBeenCalledWith("card-1", "pause");

    request.resolve();
    await waitFor(() => expect(pause.hasAttribute("disabled")).toBe(false));
  });

  it("uses 44px action targets for touch and disables actions while offline", () => {
    state.touch = true;
    render(<ChatCardRefreshFooter id="card-1" refresh={scheduled()} offline />);

    const pause = screen.getByRole("button", { name: "Pause" });
    const stop = screen.getByRole("button", { name: "Stop updates" });
    expect(pause.className).toContain("min-h-11");
    expect(stop.className).toContain("min-h-11");
    expect(pause.hasAttribute("disabled")).toBe(true);
    expect(stop.hasAttribute("disabled")).toBe(true);
  });

  it("shows a failure when a refresh action fails", async () => {
    state.refresh.mockResolvedValueOnce(false);
    render(<ChatCardRefreshFooter id="card-1" refresh={scheduled()} />);

    fireEvent.click(screen.getByRole("button", { name: "Pause" }));

    expect((await screen.findByRole("alert")).textContent).toBe(
      "Could not change the update schedule. Try again.",
    );
  });

  it("keeps controls at the end of one wrapping desktop row", () => {
    const { container } = render(<ChatCardRefreshFooter id="card-1" refresh={scheduled()} />);
    const footer = container.firstElementChild as HTMLElement;

    expect(footer.className).toContain("md:flex-row");
    expect(footer.className).toContain("md:justify-between");
    expect(footer.lastElementChild?.className).toContain("md:shrink-0");
  });
});
