import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { formatChatCardRefreshTime } from "@/lib/plugins/chat-card-refresh-time";
import { formatTime } from "@/lib/i18n/formats";
import type { ChatCardRefresh } from "@/lib/plugins/chat-card-types";
import { ChatCardRefreshFooter } from "./chat-card-refresh-footer";

const state = vi.hoisted(() => ({
  touch: false,
  refresh: vi.fn(),
  error: vi.fn(),
}));

vi.mock("@/lib/plugins/chat-card", () => ({ refreshChatCard: state.refresh }));
vi.mock("sonner", () => ({ toast: { error: state.error } }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: state.touch, isFinePointer: !state.touch }),
}));

const NEXT_AT = "2027-01-02T09:30:00Z";
const UPDATED_AT = "2027-01-02T08:30:00Z";
const NEXT_TIME = formatChatCardRefreshTime(NEXT_AT);
const UPDATED_TIME = formatChatCardRefreshTime(UPDATED_AT);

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
  state.error.mockReset();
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

  it("shows a single line with a consistent hourly schedule and update time", () => {
    render(
      <ChatCardRefreshFooter
        id="card-1"
        refresh={scheduled({ everyMinutes: 120, updatedAt: UPDATED_AT })}
      />,
    );

    expect(screen.getByRole("status").textContent).toBe(
      `Updates every 2 h · Updated ${UPDATED_TIME}`,
    );
    expect(screen.queryByText(new RegExp(`Next ${NEXT_TIME}`))).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("formats daily time in the browser locale and does not add a separate next time", () => {
    const dailyNextAt = "2027-01-02T08:00:00Z";
    const dailyUpdatedAt = "2027-01-01T08:02:00Z";
    render(
      <ChatCardRefreshFooter
        id="card-1"
        refresh={scheduled({
          everyMinutes: undefined,
          dailyAt: "08:00",
          timezone: "UTC",
          nextAt: dailyNextAt,
          updatedAt: dailyUpdatedAt,
        })}
      />,
    );

    expect(screen.getByRole("status").textContent).toBe(
      `Updates daily at ${formatTime(dailyNextAt)} · Updated ${formatChatCardRefreshTime(dailyUpdatedAt)}`,
    );
    expect(screen.queryByText(/Next/)).toBeNull();
  });

  it("uses First update for a schedule that has never run", () => {
    render(<ChatCardRefreshFooter id="card-1" refresh={scheduled({ everyMinutes: 60 })} />);

    expect(screen.getByRole("status").textContent).toBe(
      `Updates every 1 h · First update ${NEXT_TIME}`,
    );
  });

  it.each([
    [30, "Updates every 30 min"],
    [90, "Updates every 90 min"],
    [120, "Updates every 2 h"],
    [1440, "Updates every 24 h"],
  ])("formats a %s minute interval as %s", (everyMinutes, expected) => {
    render(
      <ChatCardRefreshFooter
        id="card-1"
        refresh={scheduled({ everyMinutes, updatedAt: UPDATED_AT })}
      />,
    );

    expect(screen.getByRole("status").textContent).toContain(expected);
  });

  it.each([
    [scheduled({ running: true }), "Updating now", false],
    [scheduled({ paused: true, pauseReason: "user" }), "Updates paused", true],
    [scheduled({ paused: true, pauseReason: "user", running: true }), "Updates paused", true],
    [scheduled({ error: "send" }), `Last update failed · Next try ${NEXT_TIME}`, false],
    [scheduled({ paused: true, pauseReason: "failures" }), "Paused after 3 failed updates", true],
    [
      scheduled({ paused: true, pauseReason: "failures", running: true }),
      "Paused after 3 failed updates",
      true,
    ],
    [
      scheduled({ paused: true, pauseReason: "chat_gone" }),
      "The chat that updated this card is gone. Ask a chat to set it up again.",
      false,
    ],
  ])("shows refresh state %s", (refresh, status, canResume) => {
    render(<ChatCardRefreshFooter id="card-1" refresh={refresh} />);

    expect(screen.getByRole("status").textContent).toContain(status);
    expect(screen.queryByRole("button", { name: "Resume" }) !== null).toBe(canResume);
  });
});

describe("ChatCardRefreshFooter actions", () => {
  it("shows one 44px inline Resume target on a phone and disables it offline", () => {
    state.touch = true;
    render(
      <ChatCardRefreshFooter
        id="card-1"
        refresh={scheduled({ paused: true, pauseReason: "user" })}
        offline
      />,
    );

    const resume = screen.getByRole("button", { name: "Resume" });
    expect(resume.className).toContain("min-h-[44px]");
    expect(resume.hasAttribute("disabled")).toBe(true);
    expect(screen.getAllByRole("button")).toHaveLength(1);
  });

  it("reports a failed inline resume with the shared toast", async () => {
    state.refresh.mockResolvedValueOnce(false);
    render(
      <ChatCardRefreshFooter
        id="card-1"
        refresh={scheduled({ paused: true, pauseReason: "failures" })}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Resume" }));

    await waitFor(() =>
      expect(state.error).toHaveBeenCalledWith("Could not change the update schedule. Try again."),
    );
    expect(state.refresh).toHaveBeenCalledWith("card-1", "resume");
  });
});
