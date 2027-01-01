import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DropdownMenu, DropdownMenuContent } from "@kandev/ui/dropdown-menu";
import type { ChatCardRefresh } from "@/lib/plugins/chat-card-types";
import { ChatCardRefreshMenuItems } from "./chat-card-refresh-menu-items";

const state = vi.hoisted(() => ({
  refresh: vi.fn(),
  error: vi.fn(),
}));

vi.mock("@/lib/plugins/chat-card", () => ({ refreshChatCard: state.refresh }));
vi.mock("sonner", () => ({ toast: { error: state.error } }));

function renderMenu(refresh?: ChatCardRefresh, disabled = false, touch = false) {
  return render(
    <DropdownMenu open>
      <DropdownMenuContent>
        <ChatCardRefreshMenuItems id="card-1" refresh={refresh} disabled={disabled} touch={touch} />
      </DropdownMenuContent>
    </DropdownMenu>,
  );
}

function scheduled(overrides: Partial<ChatCardRefresh> = {}): ChatCardRefresh {
  return {
    everyMinutes: 60,
    nextAt: "2027-01-02T09:30:00Z",
    running: false,
    paused: false,
    ...overrides,
  };
}

beforeEach(() => {
  state.refresh.mockReset();
  state.error.mockReset();
});

afterEach(cleanup);

describe("ChatCardRefreshMenuItems", () => {
  it("adds no menu actions for a card without a schedule", () => {
    renderMenu();

    expect(screen.queryByRole("menuitem")).toBeNull();
  });

  it("shows Pause updates and Stop updates for a scheduled card", () => {
    renderMenu(scheduled());

    for (const action of ["Pause updates", "Stop updates"]) {
      const item = screen.getByRole("menuitem", { name: action });
      expect(item.getAttribute("data-variant")).toBe("default");
      expect(item.querySelector("svg")).toBeNull();
    }
  });

  it("shows Resume updates for paused schedules and no Resume for chat gone", () => {
    const paused = renderMenu(scheduled({ paused: true, pauseReason: "failures" }));
    const resume = screen.getByRole("menuitem", { name: "Resume updates" });
    expect(resume.getAttribute("data-variant")).toBe("default");
    expect(resume.querySelector("svg")).toBeNull();
    paused.unmount();

    renderMenu(scheduled({ paused: true, pauseReason: "chat_gone" }));
    expect(screen.queryByRole("menuitem", { name: "Resume updates" })).toBeNull();
    expect(screen.getByRole("menuitem", { name: "Stop updates" })).not.toBeNull();
  });

  it("uses phone touch height and disables actions while offline", () => {
    renderMenu(scheduled(), true, true);

    for (const action of ["Pause updates", "Stop updates"]) {
      const item = screen.getByRole("menuitem", { name: action });
      expect(item.className).toContain("min-h-[44px]");
      expect(item.getAttribute("aria-disabled")).toBe("true");
    }
  });

  it("shows a toast when a menu action fails", async () => {
    state.refresh.mockResolvedValueOnce(false);
    renderMenu(scheduled());

    fireEvent.click(screen.getByRole("menuitem", { name: "Pause updates" }));

    await waitFor(() =>
      expect(state.error).toHaveBeenCalledWith("Could not change the update schedule. Try again."),
    );
    expect(state.refresh).toHaveBeenCalledWith("card-1", "pause");
  });
});
