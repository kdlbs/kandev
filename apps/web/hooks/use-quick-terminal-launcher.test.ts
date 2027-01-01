import {
  captureQuickChatLauncherFocus,
  restoreQuickChatLauncherFocus,
} from "@/components/quick-chat/quick-chat-focus";
import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const reuseOrCreateQuickTerminal = vi.fn();
const hydrate = vi.fn();
const listQuickTerminalTabs = vi.fn();
const closeQuickChat = vi.fn();
const createState = () => ({
  closeQuickChat,
  workspaces: { activeId: "workspace-1" },
  reuseOrCreateQuickTerminal,
  hydrate,
  quickChat: {
    isOpen: false,
    activeKind: "conversation",
    activeTerminalTabId: "tab",
    terminalTabs: [] as Array<{ workspaceId: string; tabId: string }>,
  },
});
let state = createState();

vi.mock("@/components/state-provider", () => ({
  useAppStoreApi: () => ({ getState: () => state }),
}));

vi.mock("@/lib/api/domains/quick-terminal-api", () => ({
  listQuickTerminalTabs: (...args: unknown[]) => listQuickTerminalTabs(...args),
  toQuickTerminalTab: (tab: unknown) => tab,
}));

import { useQuickTerminalLauncher } from "./use-quick-terminal-launcher";

const WORKSPACE_ID = "workspace-1";

beforeEach(() => {
  reuseOrCreateQuickTerminal.mockReset();
  hydrate.mockReset();
  listQuickTerminalTabs.mockReset();
  listQuickTerminalTabs.mockResolvedValue({ tabs: [] });
  closeQuickChat.mockReset();
  state = createState();
});

describe("useQuickTerminalLauncher — terminal launch", () => {
  it("reuses or creates the terminal for the requested workspace", async () => {
    const { result } = renderHook(() => useQuickTerminalLauncher(WORKSPACE_ID));

    await act(async () => {
      await result.current();
    });

    expect(listQuickTerminalTabs).toHaveBeenCalledWith(WORKSPACE_ID);
    expect(reuseOrCreateQuickTerminal).toHaveBeenCalledWith(WORKSPACE_ID);
  });

  it("hydrates shared terminal tabs before reuse when the local store is empty", async () => {
    listQuickTerminalTabs.mockResolvedValue({
      tabs: [
        {
          tabId: "tab-1",
          workspaceId: WORKSPACE_ID,
          sessionId: "session-1",
          sequence: 1,
          status: "running",
        },
      ],
    });
    const { result } = renderHook(() => useQuickTerminalLauncher(WORKSPACE_ID));

    await act(async () => {
      await result.current();
    });

    expect(hydrate).toHaveBeenCalledWith({
      quickChat: {
        terminalTabs: [
          {
            tabId: "tab-1",
            workspaceId: WORKSPACE_ID,
            sessionId: "session-1",
            sequence: 1,
            status: "running",
          },
        ],
      },
    });
    expect(reuseOrCreateQuickTerminal).toHaveBeenCalledWith(WORKSPACE_ID);
  });
});

describe("useQuickTerminalLauncher — terminal toggling", () => {
  it("does not relist server terminals when the workspace already has one locally", async () => {
    state.quickChat.terminalTabs.push({ workspaceId: WORKSPACE_ID, tabId: "tab" });
    const { result } = renderHook(() => useQuickTerminalLauncher(WORKSPACE_ID));

    await act(async () => {
      await result.current();
    });

    expect(listQuickTerminalTabs).not.toHaveBeenCalled();
    expect(hydrate).not.toHaveBeenCalled();
    expect(reuseOrCreateQuickTerminal).toHaveBeenCalledWith(WORKSPACE_ID);
  });

  // @covers AC-UI-QUICK-TERMINAL-004.2
  it("keeps the original launcher focus when switching from chat", async () => {
    state.quickChat.isOpen = true;
    const origin = document.createElement("button");
    document.body.append(origin);
    try {
      captureQuickChatLauncherFocus({ returnFocusRef: { current: origin } });
      const { result } = renderHook(() =>
        useQuickTerminalLauncher(WORKSPACE_ID, { toggleWhenActive: true }),
      );
      await result.current();
      restoreQuickChatLauncherFocus();
      await new Promise(requestAnimationFrame);
      expect(document.activeElement).toBe(origin);
    } finally {
      origin.remove();
    }
  });

  // @covers AC-UI-QUICK-TERMINAL-004.2
  it("dismisses only the visible workspace terminal", async () => {
    state.quickChat.isOpen = true;
    state.quickChat.terminalTabs.push({ workspaceId: WORKSPACE_ID, tabId: "tab" });
    const { result } = renderHook(() =>
      useQuickTerminalLauncher(WORKSPACE_ID, { toggleWhenActive: true }),
    );
    await result.current();
    expect(reuseOrCreateQuickTerminal).toHaveBeenCalledTimes(1);
    state.quickChat.activeKind = "terminal";
    state.quickChat.terminalTabs[0]!.workspaceId = "other";
    await result.current();
    expect(closeQuickChat).not.toHaveBeenCalled();
    expect(reuseOrCreateQuickTerminal).toHaveBeenLastCalledWith(WORKSPACE_ID);
    state.quickChat.terminalTabs[0]!.workspaceId = WORKSPACE_ID;
    await result.current();
    expect(closeQuickChat).toHaveBeenCalledTimes(1);
    const pointer = renderHook(() => useQuickTerminalLauncher(WORKSPACE_ID));
    await pointer.result.current();
    expect(reuseOrCreateQuickTerminal).toHaveBeenCalledTimes(3);
  });
});

describe("useQuickTerminalLauncher — workspace guards", () => {
  // @covers AC-UI-QUICK-TERMINAL-004.2
  it("does not reopen the dialog after it is dismissed during a terminal lookup", async () => {
    state.quickChat.isOpen = true;
    const response = Promise.withResolvers<{ tabs: [] }>();
    listQuickTerminalTabs.mockReturnValue(response.promise);
    closeQuickChat.mockImplementation(() => {
      state.quickChat.isOpen = false;
    });
    const { result } = renderHook(() =>
      useQuickTerminalLauncher(WORKSPACE_ID, { toggleWhenActive: true }),
    );

    const pending = result.current();
    closeQuickChat();
    response.resolve({ tabs: [] });
    await pending;

    expect(reuseOrCreateQuickTerminal).not.toHaveBeenCalled();

    state.quickChat.isOpen = true;
    await result.current();
    expect(reuseOrCreateQuickTerminal).toHaveBeenCalledOnce();
  });

  it("ignores a pending lookup after a workspace switch", async () => {
    const { result } = renderHook(() => useQuickTerminalLauncher(WORKSPACE_ID));
    const pending = result.current();
    state.workspaces.activeId = "next";
    await pending;
    expect(reuseOrCreateQuickTerminal).not.toHaveBeenCalled();
  });

  it("does not launch without a workspace", async () => {
    const { result } = renderHook(() => useQuickTerminalLauncher(null));

    await act(async () => {
      await result.current();
    });

    expect(listQuickTerminalTabs).not.toHaveBeenCalled();
    expect(reuseOrCreateQuickTerminal).not.toHaveBeenCalled();
  });
});
