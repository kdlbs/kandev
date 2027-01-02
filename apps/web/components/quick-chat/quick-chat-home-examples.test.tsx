import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { QuickChatHomeExamples } from "./quick-chat-home-examples";

const WORKSPACE_ID = "ws-1";
const OTHER_WORKSPACE_ID = "ws-2";
const GROUP_LABEL = "Try one of these";

const state = vi.hoisted(() => ({
  isMobile: false,
  keyboardOpen: false,
  sessions: [] as Array<Record<string, unknown>>,
  selectionReadyByWorkspace: {} as Record<string, boolean>,
  card: {
    phase: "empty",
    workspaceId: null,
    state: null,
    cards: [],
  } as Record<string, unknown>,
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: state.isMobile }),
}));
vi.mock("@/hooks/use-visual-viewport-offset", () => ({
  useVisualViewportOffset: () => ({ keyboardOpen: state.keyboardOpen }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (value: unknown) => unknown) =>
    select({
      quickChat: {
        sessions: state.sessions,
        selectionReadyByWorkspace: state.selectionReadyByWorkspace,
      },
    }),
}));
vi.mock("@/lib/plugins/chat-card-read-model", () => ({ useChatCard: () => state.card }));
vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) =>
      ({
        "settings:workspaceHomeExamples": GROUP_LABEL,
        "settings:workspaceHomeExampleTodo": "Make me a to-do list",
        "settings:workspaceHomeExampleBoard": "Show my tasks as a board",
        "settings:workspaceHomeExampleStandup": "Build a daily standup helper",
      })[key] ?? key,
  }),
}));

afterEach(() => {
  cleanup();
  state.isMobile = false;
  state.keyboardOpen = false;
  state.sessions = [];
  state.selectionReadyByWorkspace = {};
  state.card = { phase: "empty", workspaceId: null, state: null, cards: [] };
});

function emptyCardSnapshot(workspaceId: string) {
  return {
    phase: "empty",
    workspaceId,
    state: { revision: 1, cards: [] },
    cards: [],
    loadFailed: false,
    accessRefused: false,
  };
}

it("shows three examples and forwards a choice without submitting", () => {
  state.card = emptyCardSnapshot(WORKSPACE_ID);
  state.selectionReadyByWorkspace = { [WORKSPACE_ID]: true };
  const onSelect = vi.fn();
  render(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={onSelect}
    />,
  );

  const examples = screen.getByRole("group", { name: GROUP_LABEL });
  expect(examples.querySelectorAll("button")).toHaveLength(3);
  expect(examples.querySelector("button")?.getAttribute("data-variant")).toBe("outline");
  expect(examples.querySelector("button")?.getAttribute("data-size")).toBe("sm");
  expect(examples.querySelector("button")?.className).toContain("rounded-full");
  expect(examples.className).toContain("mt-3");
  expect(examples.className).toContain("gap-2");
  expect(examples.querySelector("button")?.className).toContain(
    "[@media(pointer:coarse)]:min-h-11",
  );
  expect(examples.querySelector("button")?.className).toContain("control-face");
  expect(examples.querySelector("button")?.className).toContain("max-md:-my-1.5");
  fireEvent.click(screen.getByRole("button", { name: "Make me a to-do list" }));
  expect(onSelect).toHaveBeenCalledWith("Make me a to-do list");
  expect(onSelect).toHaveBeenCalledTimes(1);
});

it("hides examples while the composer has text or Home has a chat or card", () => {
  state.card = emptyCardSnapshot(WORKSPACE_ID);
  state.selectionReadyByWorkspace = { [WORKSPACE_ID]: true };
  const onSelect = vi.fn();
  const view = render(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message="Draft"
      hasAvailableAgent
      onSelect={onSelect}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();

  view.rerender(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={onSelect}
    />,
  );
  state.sessions = [
    {
      workspaceId: WORKSPACE_ID,
      taskId: "task-1",
      sessionId: "session-1",
      kind: "chat",
    },
  ];
  view.rerender(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={onSelect}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();

  state.sessions = [];
  state.card = {
    phase: "live",
    workspaceId: WORKSPACE_ID,
    cards: [{ phase: "live", title: "A card" }],
  };
  view.rerender(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={onSelect}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();
});

it("ignores a card or chat from another workspace", () => {
  state.sessions = [
    {
      workspaceId: OTHER_WORKSPACE_ID,
      taskId: "task-2",
      sessionId: "session-2",
      kind: "chat",
    },
  ];
  state.selectionReadyByWorkspace = { [WORKSPACE_ID]: true };
  state.card = {
    phase: "live",
    workspaceId: OTHER_WORKSPACE_ID,
    state: { revision: 1, cards: [{ id: "other-workspace-card" }] },
    cards: [{ phase: "live", title: "Other workspace card" }],
  };

  const view = render(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={vi.fn()}
    />,
  );
  expect(screen.queryByRole("group", { name: GROUP_LABEL })).toBeNull();

  state.card = emptyCardSnapshot(WORKSPACE_ID);
  view.rerender(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={vi.fn()}
    />,
  );
  expect(screen.getByRole("group", { name: GROUP_LABEL })).toBeTruthy();
});

it("keeps examples hidden while loading resolves to cards", () => {
  const view = render(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={vi.fn()}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();

  state.card = {
    phase: "live",
    workspaceId: WORKSPACE_ID,
    state: { revision: 1, cards: [{ id: "card-1" }] },
    cards: [{ phase: "live", title: "Existing card" }],
    loadFailed: false,
    accessRefused: false,
  };
  state.selectionReadyByWorkspace = { [WORKSPACE_ID]: true };
  view.rerender(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={vi.fn()}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();
});

it("shows examples after both card and chat lists load empty", () => {
  const view = render(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={vi.fn()}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();

  state.card = emptyCardSnapshot(WORKSPACE_ID);
  view.rerender(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={vi.fn()}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();

  state.selectionReadyByWorkspace = { [WORKSPACE_ID]: true };
  view.rerender(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={vi.fn()}
    />,
  );
  expect(screen.getByRole("group", { name: GROUP_LABEL })).toBeTruthy();
});

it("keeps examples hidden when loading card state fails", () => {
  state.selectionReadyByWorkspace = { [WORKSPACE_ID]: true };
  state.card = {
    phase: "failed",
    workspaceId: WORKSPACE_ID,
    state: null,
    cards: [],
    loadFailed: true,
    accessRefused: false,
  };
  render(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={vi.fn()}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();
});

it("hides examples when no agent can start a chat", () => {
  render(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent={false}
      onSelect={vi.fn()}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();
});

it("hides examples while the mobile keyboard is open", () => {
  state.selectionReadyByWorkspace = { [WORKSPACE_ID]: true };
  state.card = emptyCardSnapshot(WORKSPACE_ID);
  state.isMobile = true;
  state.keyboardOpen = true;
  const { rerender } = render(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={vi.fn()}
    />,
  );
  expect(screen.queryByRole("group")).toBeNull();

  state.isMobile = false;
  rerender(
    <QuickChatHomeExamples
      workspaceId={WORKSPACE_ID}
      message=""
      hasAvailableAgent
      onSelect={vi.fn()}
    />,
  );
  expect(screen.getByRole("group", { name: GROUP_LABEL })).toBeTruthy();
});
