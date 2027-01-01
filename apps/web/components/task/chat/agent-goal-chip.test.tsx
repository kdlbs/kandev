import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { AgentGoal } from "@/lib/agent-goal";
import { AgentGoalChip } from "./agent-goal-chip";

const responsiveMock = vi.hoisted(() => ({
  isMobile: false,
  isFinePointer: true,
}));
const mediaListeners = new Set<() => void>();
const GOAL_CHIP_TEST_ID = "agent-goal-chip";
const GOAL_POPOVER_TEST_ID = "agent-goal-popover";
const GOAL_OBJECTIVE = "Coordinate contributor PR reviews";
const GOAL_CONTINUATION = "The agent may continue automatically between replies.";

vi.mock("@/hooks/use-compact-task-chrome", () => ({
  useTouchDrawer: () => !responsiveMock.isFinePointer,
}));

function installViewport() {
  Object.defineProperty(window, "innerWidth", {
    configurable: true,
    writable: true,
    value: responsiveMock.isMobile ? 390 : 1024,
  });
  Object.defineProperty(window, "innerHeight", {
    configurable: true,
    writable: true,
    value: 900,
  });
  window.matchMedia = vi.fn((query: string) => {
    let matches = false;
    if (query === "(pointer: fine)" || query === "(hover: hover)") {
      matches = responsiveMock.isFinePointer;
    } else if (query.includes("max-width: 767px")) {
      matches = window.innerWidth < 768;
    } else if (query.includes("min-width: 768px") && query.includes("max-width: 1023px")) {
      matches = window.innerWidth >= 768 && window.innerWidth < 1024;
    } else if (query.includes("min-width: 1024px")) {
      matches = window.innerWidth >= 1024;
    } else if (query.includes("max-height: 767px")) {
      matches = window.innerHeight < 768;
    }
    return {
      media: query,
      matches,
      onchange: null,
      addEventListener: vi.fn((_event: string, listener: () => void) =>
        mediaListeners.add(listener),
      ),
      removeEventListener: vi.fn((_event: string, listener: () => void) =>
        mediaListeners.delete(listener),
      ),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    } as unknown as MediaQueryList;
  });
}

function setResponsiveMode(patch: Partial<typeof responsiveMock>) {
  Object.assign(responsiveMock, patch);
  installViewport();
  act(() => {
    for (const listener of mediaListeners) listener();
  });
}

function activeGoal(overrides: Partial<AgentGoal> = {}): AgentGoal {
  return {
    objective: GOAL_OBJECTIVE,
    status: "active",
    createdAt: 10,
    updatedAt: 20,
    ...overrides,
  };
}

beforeEach(() => {
  responsiveMock.isMobile = false;
  responsiveMock.isFinePointer = true;
  mediaListeners.clear();
  installViewport();
});

afterEach(() => {
  cleanup();
  mediaListeners.clear();
});

describe("AgentGoalChip click activation", () => {
  it.each(["hover", "focus"])(
    "keeps desktop details exposed when clicking after %s",
    async (opening) => {
      render(<AgentGoalChip goal={activeGoal()} />);
      const trigger = screen.getByTestId(GOAL_CHIP_TEST_ID);
      if (opening === "hover") fireEvent.mouseEnter(trigger);
      else fireEvent.focus(trigger);
      expect(await screen.findByTestId(GOAL_POPOVER_TEST_ID)).toBeTruthy();

      fireEvent.click(trigger);

      expect(screen.getByTestId(GOAL_POPOVER_TEST_ID)).toBeTruthy();
      expect(trigger.getAttribute("aria-expanded")).toBe("true");
    },
  );
});

describe("AgentGoalChip", () => {
  it("opens the goal details on desktop hover", async () => {
    render(<AgentGoalChip goal={activeGoal()} />);

    const trigger = screen.getByTestId(GOAL_CHIP_TEST_ID);
    expect(trigger.className).toContain("h-6");

    fireEvent.mouseEnter(trigger);

    const details = await screen.findByTestId(GOAL_POPOVER_TEST_ID);
    expect(details.textContent).toContain(GOAL_OBJECTIVE);
    expect(details.textContent).toContain(GOAL_CONTINUATION);
  });

  it("uses a phone drawer with a large touch target", async () => {
    setResponsiveMode({ isMobile: true, isFinePointer: true });
    render(<AgentGoalChip goal={activeGoal()} />);

    const trigger = screen.getByTestId(GOAL_CHIP_TEST_ID);
    expect(trigger.className).toContain("min-h-11");
    expect(trigger.className).toContain("min-w-11");

    fireEvent.click(trigger);

    const details = await screen.findByTestId("agent-goal-drawer-content");
    expect(details.textContent).toContain(GOAL_OBJECTIVE);
    const close = screen.getByRole("button", { name: "Close goal details" });
    expect(close.className).toContain("[@media(pointer:coarse)]:min-h-11");
    expect(close.closest("[data-vaul-no-drag]")).not.toBeNull();
  });

  it("does not close the touch drawer when the trigger loses hover state", () => {
    vi.useFakeTimers();
    try {
      setResponsiveMode({ isFinePointer: false });
      render(<AgentGoalChip goal={activeGoal()} />);

      const trigger = screen.getByTestId(GOAL_CHIP_TEST_ID);
      fireEvent.click(trigger);
      expect(screen.getByTestId("agent-goal-drawer-content")).toBeTruthy();

      fireEvent.mouseLeave(trigger);
      act(() => vi.advanceTimersByTime(150));

      expect(screen.getByTestId("agent-goal-drawer-content")).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("keeps hover details open while crossing into the popover", () => {
    vi.useFakeTimers();
    try {
      render(<AgentGoalChip goal={activeGoal()} />);

      const trigger = screen.getByTestId(GOAL_CHIP_TEST_ID);
      fireEvent.mouseEnter(trigger);
      const details = screen.getByTestId(GOAL_POPOVER_TEST_ID);

      fireEvent.mouseLeave(trigger);
      fireEvent.mouseEnter(details);
      act(() => vi.advanceTimersByTime(150));
      expect(screen.getByTestId(GOAL_POPOVER_TEST_ID)).toBe(details);

      fireEvent.mouseLeave(details);
      act(() => vi.advanceTimersByTime(150));
      expect(screen.queryByTestId(GOAL_POPOVER_TEST_ID)).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("uses the drawer for coarse pointers and hides non-active goals", () => {
    setResponsiveMode({ isFinePointer: false });
    const { rerender } = render(<AgentGoalChip goal={activeGoal()} />);

    expect(screen.getByTestId(GOAL_CHIP_TEST_ID).className).toContain("min-h-11");

    rerender(<AgentGoalChip goal={activeGoal({ status: "paused" })} />);
    expect(screen.queryByTestId(GOAL_CHIP_TEST_ID)).toBeNull();
  });
});

describe("AgentGoalChip responsive subscription", () => {
  it("changes disclosure surface when pointer mode changes while mounted", () => {
    render(<AgentGoalChip goal={activeGoal()} />);

    expect(screen.getByTestId(GOAL_CHIP_TEST_ID).className).toContain("h-6");

    setResponsiveMode({ isFinePointer: false });
    expect(screen.getByTestId(GOAL_CHIP_TEST_ID).className).toContain("min-h-11");

    setResponsiveMode({ isFinePointer: true });
    expect(screen.getByTestId(GOAL_CHIP_TEST_ID).className).toContain("h-6");
  });
});
