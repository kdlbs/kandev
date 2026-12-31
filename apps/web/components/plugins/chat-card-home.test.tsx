import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { ChatCardHomeColumn } from "./chat-card-home";

const state = vi.hoisted(() => ({ snapshot: null as ChatCardSnapshot | null, mobile: false }));

vi.mock("@/lib/plugins/chat-card", () => ({
  useChatCard: () => state.snapshot,
  undoChatCard: vi.fn(),
  retryChatCard: vi.fn(),
  dismissRemovedCard: vi.fn(),
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: state.mobile }),
}));

function liveSnapshot(): ChatCardSnapshot {
  return {
    phase: "live",
    workspaceId: "ws-1",
    state: { revision: 1, canUndo: true },
    card: { id: "chat-1", draft: 1, title: "My agent", digest: "digest-1" },
    title: "My agent",
    component: () => <span data-testid="card-body">Agent body</span>,
    canUndo: true,
    failure: null,
    undoing: false,
  };
}

function renderColumn() {
  return render(
    <ChatCardHomeColumn
      columnRef={{ current: null }}
      workspaceId="ws-1"
      keyboardOpen={false}
      body={<div data-testid="chat-body">Chat body</div>}
      recent={<div data-testid="recent">Recent</div>}
    />,
  );
}

afterEach(cleanup);

describe("ChatCardHomeColumn", () => {
  it("looks like plain Home when there is no card", () => {
    state.snapshot = {
      phase: "empty",
      workspaceId: "ws-1",
      state: null,
      card: null,
      title: null,
      component: null,
      canUndo: false,
      failure: null,
      undoing: false,
    };
    state.mobile = false;
    renderColumn();
    expect(screen.getByTestId("chat-body")).not.toBeNull();
    expect(screen.getByTestId("recent")).not.toBeNull();
    expect(screen.queryByTestId("chat-card-panel")).toBeNull();
    expect(document.querySelector("[data-home-column]")?.className).toContain("max-w-2xl");
  });

  it("places the live card beside chat on desktop", () => {
    state.snapshot = liveSnapshot();
    state.mobile = false;
    renderColumn();
    expect(screen.getByTestId("chat-body")).not.toBeNull();
    expect(screen.getByTestId("card-body")).not.toBeNull();
    expect(screen.getByRole("button", { name: "Undo" })).not.toBeNull();
    expect(document.querySelector("[data-home-column]")?.className).toContain("md:max-w-6xl");
  });

  it("opens the phone title row as a full view with Back and Undo", () => {
    state.snapshot = liveSnapshot();
    state.mobile = true;
    renderColumn();
    expect(screen.getByTestId("chat-body")).not.toBeNull();
    expect(screen.queryByTestId("card-body")).toBeNull();
    fireEvent.click(screen.getByTestId("chat-card-row"));
    expect(screen.getByTestId("card-body")).not.toBeNull();
    expect(screen.getByRole("button", { name: "Back" })).not.toBeNull();
    expect(screen.getByRole("button", { name: "Undo" })).not.toBeNull();
    expect(screen.getByTestId("chat-card-full-view")).not.toBeNull();
  });
});
