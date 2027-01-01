import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { QuickChatHomeExamples } from "./quick-chat-home-examples";

const state = vi.hoisted(() => ({
  sessions: [] as Array<Record<string, unknown>>,
  card: {
    phase: "empty",
    workspaceId: null,
    cards: [],
  } as Record<string, unknown>,
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (value: unknown) => unknown) =>
    select({ quickChat: { sessions: state.sessions } }),
}));
vi.mock("@/lib/plugins/chat-card-read-model", () => ({ useChatCard: () => state.card }));
vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) =>
      ({
        "settings:workspaceHomeExamples": "Try one of these",
        "settings:workspaceHomeExampleTodo": "Make me a to-do list",
        "settings:workspaceHomeExampleBoard": "Show my tasks as a board",
        "settings:workspaceHomeExampleStandup": "Build a daily standup helper",
      })[key] ?? key,
  }),
}));

afterEach(() => {
  cleanup();
  state.sessions = [];
  state.card = { phase: "empty", workspaceId: null, cards: [] };
});

it("shows three examples and forwards a choice without submitting", () => {
  const onSelect = vi.fn();
  render(
    <QuickChatHomeExamples workspaceId="ws-1" message="" hasAvailableAgent onSelect={onSelect} />,
  );

  const examples = screen.getByRole("group", { name: "Try one of these" });
  expect(examples.querySelectorAll("button")).toHaveLength(3);
  expect(examples.querySelector("button")?.getAttribute("data-variant")).toBe("outline");
  expect(examples.querySelector("button")?.getAttribute("data-size")).toBe("sm");
  expect(examples.querySelector("button")?.className).toContain("rounded-full");
  expect(examples.querySelector("button")?.className).toContain(
    "[@media(pointer:coarse)]:min-h-11",
  );
  fireEvent.click(screen.getByRole("button", { name: "Make me a to-do list" }));
  expect(onSelect).toHaveBeenCalledWith("Make me a to-do list");
  expect(onSelect).toHaveBeenCalledTimes(1);
});

it("hides examples while the composer has text or Home has a chat or card", () => {
  const onSelect = vi.fn();
  const view = render(
    <QuickChatHomeExamples
      workspaceId="ws-1"
      message="Draft"
      hasAvailableAgent
      onSelect={onSelect}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();

  view.rerender(
    <QuickChatHomeExamples workspaceId="ws-1" message="" hasAvailableAgent onSelect={onSelect} />,
  );
  state.sessions = [
    { workspaceId: "ws-1", taskId: "task-1", sessionId: "session-1", kind: "chat" },
  ];
  view.rerender(
    <QuickChatHomeExamples workspaceId="ws-1" message="" hasAvailableAgent onSelect={onSelect} />,
  );
  expect(screen.queryByRole("group")).toBeNull();

  state.sessions = [];
  state.card = {
    phase: "live",
    workspaceId: "ws-1",
    cards: [{ phase: "live", title: "A card" }],
  };
  view.rerender(
    <QuickChatHomeExamples workspaceId="ws-1" message="" hasAvailableAgent onSelect={onSelect} />,
  );
  expect(screen.queryByRole("group")).toBeNull();
});

it("ignores a card or chat from another workspace", () => {
  state.sessions = [
    { workspaceId: "ws-2", taskId: "task-2", sessionId: "session-2", kind: "chat" },
  ];
  state.card = {
    phase: "live",
    workspaceId: "ws-2",
    cards: [{ phase: "live", title: "Other workspace card" }],
  };

  render(
    <QuickChatHomeExamples workspaceId="ws-1" message="" hasAvailableAgent onSelect={vi.fn()} />,
  );
  expect(screen.getByRole("group", { name: "Try one of these" })).toBeTruthy();
});

it("hides examples when no agent can start a chat", () => {
  render(
    <QuickChatHomeExamples
      workspaceId="ws-1"
      message=""
      hasAvailableAgent={false}
      onSelect={vi.fn()}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();
});
