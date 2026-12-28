/* eslint-disable max-lines -- hydration paths share one complete-state fixture. */
import { beforeEach, describe, expect, it } from "vitest";
import { produce } from "immer";
import type { Draft } from "immer";
import { hydrateState, hydrateUI } from "./hydrator";
import { defaultUIState } from "@/lib/state/slices/ui/ui-slice";
import { defaultState, mergeInitialState } from "@/lib/state/default-state";
import type { AppState } from "@/lib/state/store";
import type { MCPAttachmentHistory } from "@/lib/state/slices/session-runtime/types";

const TERMINAL_TAB_ID = "terminal-1";
const AGENTCTL_SESSION_ID = "session-1";
const AGENTCTL_TASK_ID = "task-1";
const FIRST_AGENT_EXECUTION_ID = "execution-1";
const SECOND_AGENT_EXECUTION_ID = "execution-2";
const DEFAULT_TASK_ROW = {
  detailsEnabled: true,
  detailOrder: ["relative_time", "repository", "pull_request_number"],
  visibleDetails: ["relative_time", "repository", "pull_request_number"],
  trailing: "git_changes",
};

/** Builds an AppState draft carrying only the default UI slice for hydrateUI tests. */
function makeDraft(): AppState {
  // hydrateUI only touches UI-slice fields; an empty object cast satisfies
  // the rest without dragging the full AppState shape into this test.
  return { ...defaultUIState } as unknown as AppState;
}

/** Builds a deep-cloned AppState from the default state for full-state hydration tests. */
function makeAppDraft(): AppState {
  return structuredClone(defaultState) as AppState;
}

describe("hydrateUI — quick chat name overlay", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("overlays a locally-renamed name onto the SSR-provided session name", () => {
    window.localStorage.setItem(
      "kandev.quickChat.names",
      JSON.stringify({ "sess-1": "My custom name" }),
    );

    const result = produce(makeDraft(), (draft: Draft<AppState>) => {
      hydrateUI(draft, {
        quickChat: {
          isOpen: false,
          activeSessionId: null,
          sessions: [
            { sessionId: "sess-1", workspaceId: "ws-1", name: "Agent A - Chat 1", kind: "chat" },
          ],
        },
      });
    });

    expect(result.quickChat.sessions[0].name).toBe("My custom name");
  });

  it("keeps the SSR-provided name when no local rename exists", () => {
    const result = produce(makeDraft(), (draft: Draft<AppState>) => {
      hydrateUI(draft, {
        quickChat: {
          isOpen: false,
          activeSessionId: null,
          sessions: [
            { sessionId: "sess-2", workspaceId: "ws-1", name: "Agent A - Chat 1", kind: "chat" },
          ],
        },
      });
    });

    expect(result.quickChat.sessions[0].name).toBe("Agent A - Chat 1");
  });
});

describe("hydrateState — agent runtime availability", () => {
  it("keeps a newer live runtime snapshot when a delayed boot payload arrives", () => {
    const draft = makeAppDraft();
    draft.agentRuntime = {
      status: "recovering",
      boot_id: "boot-1",
      runtime_epoch: 3,
      revision: 9,
    };

    const result = produce(draft, (next: Draft<AppState>) => {
      hydrateState(next, {
        agentRuntime: {
          status: "unavailable",
          boot_id: "boot-1",
          runtime_epoch: 3,
          revision: 8,
        },
      });
    });

    expect(result.agentRuntime).toEqual(draft.agentRuntime);
  });
});

describe("hydrateState — agentctl readiness", () => {
  it("promotes a hydrated live session over a stale starting lifecycle status", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      hydrateState(draft, {
        taskSessions: {
          items: {
            [AGENTCTL_SESSION_ID]: {
              id: AGENTCTL_SESSION_ID,
              task_id: AGENTCTL_TASK_ID,
              state: "WAITING_FOR_INPUT",
              agent_execution_id: FIRST_AGENT_EXECUTION_ID,
            },
          },
        },
        sessionAgentctl: {
          itemsBySessionId: {
            [AGENTCTL_SESSION_ID]: {
              status: "starting",
              agentExecutionId: FIRST_AGENT_EXECUTION_ID,
            },
          },
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.sessionAgentctl.itemsBySessionId[AGENTCTL_SESSION_ID]).toEqual({
      status: "ready",
      agentExecutionId: FIRST_AGENT_EXECUTION_ID,
    });
  });

  it("keeps starting when the live session belongs to another agent execution", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      hydrateState(draft, {
        taskSessions: {
          items: {
            [AGENTCTL_SESSION_ID]: {
              id: AGENTCTL_SESSION_ID,
              task_id: AGENTCTL_TASK_ID,
              state: "WAITING_FOR_INPUT",
              agent_execution_id: FIRST_AGENT_EXECUTION_ID,
            },
          },
        },
        sessionAgentctl: {
          itemsBySessionId: {
            [AGENTCTL_SESSION_ID]: {
              status: "starting",
              agentExecutionId: SECOND_AGENT_EXECUTION_ID,
            },
          },
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.sessionAgentctl.itemsBySessionId[AGENTCTL_SESSION_ID]).toEqual({
      status: "starting",
      agentExecutionId: SECOND_AGENT_EXECUTION_ID,
    });
  });

  it("reconciles a live session hydrated separately from its lifecycle status", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.sessionAgentctl.itemsBySessionId[AGENTCTL_SESSION_ID] = {
        status: "starting",
        agentExecutionId: FIRST_AGENT_EXECUTION_ID,
      };

      hydrateState(draft, {
        taskSessions: {
          items: {
            [AGENTCTL_SESSION_ID]: {
              id: AGENTCTL_SESSION_ID,
              task_id: AGENTCTL_TASK_ID,
              state: "WAITING_FOR_INPUT",
              agent_execution_id: FIRST_AGENT_EXECUTION_ID,
            },
          },
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.sessionAgentctl.itemsBySessionId[AGENTCTL_SESSION_ID]).toEqual({
      status: "ready",
      agentExecutionId: FIRST_AGENT_EXECUTION_ID,
    });
  });
});

describe("hydrateUI — typed quick chat sessions", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("normalizes a legacy session without kind to an ordinary chat", () => {
    const result = produce(makeDraft(), (draft: Draft<AppState>) => {
      hydrateUI(draft, {
        quickChat: {
          isOpen: false,
          activeSessionId: null,
          sessions: [
            {
              sessionId: "legacy",
              workspaceId: "ws-1",
            } as unknown as (typeof draft.quickChat.sessions)[number],
          ],
        },
      });
    });

    expect((result.quickChat.sessions[0] as { kind?: string }).kind).toBe("chat");
  });

  it("preserves a restored configuration session kind", () => {
    const result = produce(makeDraft(), (draft: Draft<AppState>) => {
      hydrateUI(draft, {
        quickChat: {
          isOpen: false,
          activeSessionId: null,
          sessions: [
            {
              sessionId: "config-session",
              workspaceId: "ws-1",
              kind: "config",
            } as (typeof draft.quickChat.sessions)[number],
          ],
        },
      });
    });

    expect((result.quickChat.sessions[0] as { kind?: string }).kind).toBe("config");
  });

  it("only overlays sessions that have a stored rename, leaving siblings untouched", () => {
    window.localStorage.setItem(
      "kandev.quickChat.names",
      JSON.stringify({ "sess-a": "Renamed A" }),
    );

    const result = produce(makeDraft(), (draft: Draft<AppState>) => {
      hydrateUI(draft, {
        quickChat: {
          isOpen: false,
          activeSessionId: null,
          sessions: [
            { sessionId: "sess-a", workspaceId: "ws-1", name: "Original A", kind: "chat" },
            { sessionId: "sess-b", workspaceId: "ws-1", name: "Original B", kind: "chat" },
          ],
        },
      });
    });

    expect(result.quickChat.sessions.map((s) => s.name)).toEqual(["Renamed A", "Original B"]);
  });
});

// eslint-disable-next-line max-lines-per-function -- This covers the full hydration-to-launcher sequence in one fixture.
describe("hydrateUI — quick chat lifecycle", () => {
  it("restores the remembered tab before a passive hydrated active session", () => {
    const result = produce(makeDraft(), (draft: Draft<AppState>) => {
      draft.quickChat.sessions = [{ sessionId: "chat-first", workspaceId: "ws-1", kind: "chat" }];
      draft.quickChat.activeSessionId = "chat-first";
      draft.quickChat.rememberedSelectionByWorkspace = {
        "ws-1": { chat: "chat-remembered" },
      };
      draft.quickChat.rememberedSelectionOrder = ["ws-1"];
      hydrateUI(draft, {
        quickChat: {
          isOpen: false,
          activeSessionId: null,
          sessions: [
            { sessionId: "chat-first", workspaceId: "ws-1", kind: "chat" },
            { sessionId: "chat-remembered", workspaceId: "ws-1", kind: "chat" },
          ],
        },
      });
    });

    expect(result.quickChat.activeSessionId).toBe("chat-remembered");
  });

  it("resolves an empty boot snapshot for the active workspace", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.workspaces.activeId = "ws-1";
      draft.quickChat.pendingOpen = {
        workspaceId: "ws-1",
        kind: "chat",
        selectionRevision: 0,
      };
      hydrateUI(draft, {
        quickChat: {
          isOpen: true,
          activeSessionId: null,
          sessions: [],
        },
      });
    });

    expect(result.quickChat.selectionReadyByWorkspace).toMatchObject({ "ws-1": true });
    expect(result.quickChat.pendingOpen).toBeNull();
    expect(result.quickChat.activeSessionId).toBe("quick-chat-setup:ws-1:chat");
  });

  it("restores server-owned terminal tabs during a fresh hydration", () => {
    const result = produce(makeDraft(), (draft: Draft<AppState>) => {
      hydrateUI(draft, {
        quickChat: {
          isOpen: false,
          activeSessionId: null,
          sessions: [],
          terminalTabs: [
            {
              tabId: TERMINAL_TAB_ID,
              workspaceId: "ws-1",
              sessionId: "pty-1",
              sequence: 1,
              status: "running",
            },
          ],
          activeKind: "terminal",
          activeTerminalTabId: TERMINAL_TAB_ID,
          lastTerminalTabIdByWorkspace: { "ws-1": TERMINAL_TAB_ID },
        },
      });
    });

    expect(result.quickChat.terminalTabs).toEqual([
      expect.objectContaining({ tabId: TERMINAL_TAB_ID, sessionId: "pty-1" }),
    ]);
    expect(result.quickChat.activeKind).toBe("terminal");
    expect(result.quickChat.activeTerminalTabId).toBe(TERMINAL_TAB_ID);
  });

  it("preserves live quick chat sessions omitted by stale hydration", () => {
    const result = produce(makeDraft(), (draft: Draft<AppState>) => {
      draft.quickChat = {
        ...draft.quickChat,
        isOpen: true,
        activeSessionId: "stale-session",
        sessions: [{ sessionId: "stale-session", workspaceId: "ws-1", name: "Live", kind: "chat" }],
      };
      hydrateUI(draft, {
        quickChat: {
          isOpen: false,
          activeSessionId: null,
          sessions: [],
        },
      });
    });

    expect(result.quickChat.sessions).toHaveLength(1);
    expect(result.quickChat.sessions[0].sessionId).toBe("stale-session");
    expect(result.quickChat.isOpen).toBe(true);
  });

  it("preserves browser-local terminal tabs when server conversations resync", () => {
    const result = produce(makeDraft(), (draft: Draft<AppState>) => {
      draft.quickChat = {
        ...draft.quickChat,
        isOpen: true,
        activeSessionId: "chat-1",
        sessions: [{ sessionId: "chat-1", workspaceId: "ws-1", kind: "chat" }],
        terminalTabs: [
          {
            tabId: TERMINAL_TAB_ID,
            workspaceId: "ws-1",
            sessionId: "pty-1",
            sequence: 1,
            status: "running",
          },
        ],
        activeKind: "terminal",
        activeTerminalTabId: TERMINAL_TAB_ID,
        lastTerminalTabIdByWorkspace: { "ws-1": TERMINAL_TAB_ID },
      };
      hydrateUI(draft, {
        quickChat: {
          isOpen: false,
          activeSessionId: null,
          sessions: [],
        },
      });
    });

    expect(result.quickChat.sessions).toHaveLength(1);
    expect(result.quickChat.terminalTabs).toHaveLength(1);
    expect(result.quickChat.activeKind).toBe("terminal");
    expect(result.quickChat.activeTerminalTabId).toBe(TERMINAL_TAB_ID);
    expect(result.quickChat.isOpen).toBe(true);
  });
});

describe("hydrateUI — terminal descriptor reconciliation", () => {
  it("treats an empty server terminal list as authoritative during hydration", () => {
    const result = produce(makeDraft(), (draft: Draft<AppState>) => {
      draft.quickChat = {
        ...draft.quickChat,
        isOpen: true,
        activeSessionId: null,
        sessions: [],
        terminalTabs: [
          {
            tabId: TERMINAL_TAB_ID,
            workspaceId: "ws-1",
            sessionId: "pty-stale",
            sequence: 1,
            status: "running",
          },
        ],
        activeKind: "terminal",
        activeTerminalTabId: TERMINAL_TAB_ID,
        lastTerminalTabIdByWorkspace: { "ws-1": TERMINAL_TAB_ID },
      };
      hydrateUI(draft, {
        quickChat: {
          isOpen: false,
          activeSessionId: null,
          sessions: [],
          terminalTabs: [],
        },
      });
    });

    expect(result.quickChat.terminalTabs).toEqual([]);
    expect(result.quickChat.activeKind).toBe("conversation");
    expect(result.quickChat.activeTerminalTabId).toBeNull();
    expect(result.quickChat.isOpen).toBe(false);
  });
});

describe("mergeInitialState — quick chat name overlay", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("overlays locally-renamed names during boot payload merge", () => {
    window.localStorage.setItem(
      "kandev.quickChat.names",
      JSON.stringify({ "sess-boot": "Local boot name" }),
    );

    const result = mergeInitialState({
      quickChat: {
        isOpen: false,
        activeSessionId: null,
        sessions: [
          {
            sessionId: "sess-boot",
            workspaceId: "ws-1",
            name: "Backend task title",
            kind: "chat",
          },
          {
            sessionId: "sess-other",
            workspaceId: "ws-1",
            name: "Other title",
            kind: "chat",
          },
        ],
      },
    });

    expect(result.quickChat.sessions.map((s) => s.name)).toEqual([
      "Local boot name",
      "Other title",
    ]);
  });
});

describe("mergeInitialState — sidebar views from boot settings", () => {
  it("bridges backend sidebar settings into the UI slice before the store is created", () => {
    const result = mergeInitialState({
      userSettings: {
        sidebarViews: [
          {
            id: "server",
            name: "Server",
            filters: [],
            sort: { key: "state", direction: "asc" },
            group: "none",
            collapsedGroups: [],
          },
        ],
        sidebarActiveViewId: "server",
        sidebarDraft: {
          baseViewId: "server",
          filters: [],
          sort: { key: "updatedAt", direction: "desc" },
          group: "workflow",
        },
        loaded: true,
      },
    } as unknown as Partial<AppState>);

    expect(result.sidebarViews).toMatchObject({
      views: [{ id: "server", name: "Server" }],
      activeViewId: "server",
      draft: { baseViewId: "server", group: "workflow" },
    });
  });

  it("bridges backend task preferences into the UI slice before the store is created", () => {
    const result = mergeInitialState({
      userSettings: {
        sidebarTaskPrefs: {
          pinnedTaskIds: ["task-1"],
          orderedTaskIds: ["task-2", "task-1"],
          subtaskOrderByParentId: { "task-1": ["subtask-1"] },
        },
        loaded: true,
      },
    } as unknown as Partial<AppState>);

    expect(result.sidebarTaskPrefs).toMatchObject({
      pinnedTaskIds: ["task-1"],
      orderedTaskIds: ["task-2", "task-1"],
      subtaskOrderByParentId: { "task-1": ["subtask-1"] },
    });
  });

  it("preserves an archived clause in the boot draft", () => {
    const result = mergeInitialState({
      userSettings: {
        sidebarDraft: {
          baseViewId: "server",
          filters: [
            { id: "archived", dimension: "archived", op: "is", value: true },
            { id: "title", dimension: "titleMatch", op: "matches", value: "keep" },
          ],
          sort: { key: "state", direction: "asc" },
          group: "none",
        },
        loaded: true,
      },
    } as unknown as Partial<AppState>);

    expect(result.sidebarViews.draft?.filters).toEqual([
      { id: "archived", dimension: "archived", op: "is", value: true },
      { id: "title", dimension: "titleMatch", op: "matches", value: "keep" },
    ]);
  });
});

describe("hydrateState — settings agent profiles", () => {
  it("normalizes fallback fields from nested boot hydration", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      hydrateState(draft, {
        settingsAgents: {
          items: [
            {
              profiles: [
                {
                  id: "explicit-profile",
                  fallback_model: "provider/model",
                  auto_fallback: false,
                },
                {
                  id: "automatic-profile",
                  fallback_model: "",
                  auto_fallback: true,
                },
              ],
            },
          ],
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.settingsAgents.items[0]?.profiles).toMatchObject([
      {
        id: "explicit-profile",
        fallbackModel: "provider/model",
        autoFallback: false,
      },
      {
        id: "automatic-profile",
        fallbackModel: "",
        autoFallback: true,
      },
    ]);
  });
});

describe("hydrateState — user settings revisions", () => {
  it("applies a newer boot snapshot after an earlier websocket update", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.userSettings.loaded = true;
      draft.userSettings.revision = 1;
      draft.userSettings.appStatusBarEnabled = false;
      hydrateState(draft, {
        userSettings: {
          loaded: true,
          revision: 2,
          appStatusBarEnabled: true,
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.userSettings).toMatchObject({
      loaded: true,
      revision: 2,
      appStatusBarEnabled: true,
    });
  });

  it("keeps a newer websocket snapshot when boot hydration is older", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.userSettings.loaded = true;
      draft.userSettings.revision = 3;
      draft.userSettings.appStatusBarEnabled = true;
      hydrateState(draft, {
        userSettings: {
          loaded: true,
          revision: 2,
          appStatusBarEnabled: false,
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.userSettings).toMatchObject({
      revision: 3,
      appStatusBarEnabled: true,
    });
  });
});

describe("hydrateState — selector ordering", () => {
  it("normalizes creation timestamps from raw task boot rows for unstamped selector options", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      hydrateState(draft, {
        agentProfiles: {
          version: 0,
          items: [
            { id: "old", agent_id: "a" },
            { id: "new", agent_id: "a" },
          ],
          orderByAgent: {},
        },
        settingsAgents: {
          items: [
            {
              id: "a",
              name: "A",
              profiles: [
                { id: "old", created_at: "2026-01-01T00:00:00Z" },
                { id: "new", created_at: "2026-02-01T00:00:00Z" },
              ],
            },
          ],
        },
      } as unknown as Partial<AppState>);
    });
    expect(result.agentProfiles.items.map((profile) => profile.id)).toEqual(["new", "old"]);
  });

  it("hydrates saved Settings order without changing selector baseline", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      hydrateState(draft, {
        agentProfiles: {
          version: 0,
          items: [
            { id: "old", agent_id: "a", createdAt: "2026-01-01T00:00:00Z" },
            { id: "new", agent_id: "a", createdAt: "2026-02-01T00:00:00Z" },
          ],
          orderByAgent: {},
        },
        settingsAgents: {
          items: [
            {
              id: "a",
              name: "A",
              profile_order_revision: 3,
              profiles: [{ id: "old" }, { id: "new" }],
            },
          ],
        },
      } as unknown as Partial<AppState>);
    });
    expect(result.agentProfiles.items.map((profile) => profile.id)).toEqual(["new", "old"]);
    expect(result.settingsAgents.items[0].profiles.map((profile) => profile.id)).toEqual([
      "old",
      "new",
    ]);
  });
});

describe("hydrateState — agent profile revisions", () => {
  it("keeps a newer websocket profile snapshot over route bootstrap", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.agentProfiles = {
        version: 1,
        orderByAgent: {},
        items: [
          {
            id: "live-profile",
            label: "Live profile",
            agent_id: "agent-1",
            agent_name: "Agent",
            cli_passthrough: false,
            inference_capable: true,
          },
        ],
      };
      draft.settingsAgents.items = [
        {
          id: "agent-1",
          name: "Agent",
          profiles: [],
        } as never,
      ];
      hydrateState(draft, {
        settingsAgents: { items: [] },
        agentProfiles: {
          version: 0,
          orderByAgent: {},
          items: [],
        },
        settingsData: { agentsLoaded: true },
      } as unknown as Partial<AppState>);
    });

    expect(result.agentProfiles).toMatchObject({
      version: 1,
      items: [{ id: "live-profile" }],
    });
    expect(result.settingsAgents.items).toHaveLength(1);
    expect(result.settingsData.agentsLoaded).toBe(false);
  });

  it("applies a fresh snapshot captured at the current generation", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.agentProfiles = {
        version: 1,
        orderByAgent: {},
        items: [
          {
            id: "stale-profile",
            label: "Stale profile",
            agent_id: "agent-1",
            agent_name: "Agent",
            cli_passthrough: false,
            inference_capable: true,
          },
        ],
      };
      draft.settingsAgents.items = [
        {
          id: "agent-1",
          name: "Agent",
          profiles: [{ id: "stale-profile" }],
        } as never,
      ];
      hydrateState(draft, {
        settingsAgents: { items: [] },
        agentProfiles: {
          version: 1,
          orderByAgent: {},
          items: [],
        },
        settingsData: { agentsLoaded: true },
      } as unknown as Partial<AppState>);
    });

    expect(result.agentProfiles).toEqual({ version: 1, items: [], orderByAgent: {} });
    expect(result.settingsAgents.items).toEqual([]);
    expect(result.settingsData.agentsLoaded).toBe(true);
  });
});

describe("hydrateState — sidebar views from user settings", () => {
  it("hydrates active view and draft from backend user settings", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.sidebarViews.activeViewId = "local";
      hydrateState(draft, {
        userSettings: {
          sidebarViews: [
            {
              id: "server",
              name: "Server",
              filters: [],
              sort: { key: "state", direction: "asc" },
              group: "none",
              collapsedGroups: [],
            },
          ],
          sidebarActiveViewId: "server",
          sidebarDraft: {
            baseViewId: "server",
            filters: [],
            sort: { key: "updatedAt", direction: "desc" },
            group: "workflow",
          },
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.sidebarViews.activeViewId).toBe("server");
    expect(result.sidebarViews.draft).toEqual({
      baseViewId: "server",
      filters: [],
      sort: { key: "updatedAt", direction: "desc" },
      group: "workflow",
      groupIndent: true,
      taskRow: DEFAULT_TASK_ROW,
    });
  });

  it("hydrates sidebar task prefs from backend, including explicit clears", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.sidebarTaskPrefs = {
        pinnedTaskIds: ["local-pin"],
        orderedTaskIds: ["local-order"],
        subtaskOrderByParentId: { parent: ["child"] },
      };
      hydrateState(draft, {
        userSettings: {
          sidebarTaskPrefs: {
            pinnedTaskIds: [],
            orderedTaskIds: [],
            subtaskOrderByParentId: {},
          },
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.sidebarTaskPrefs).toEqual({
      pinnedTaskIds: [],
      orderedTaskIds: [],
      subtaskOrderByParentId: {},
    });
  });

  it("uses backend sidebar task prefs as the authoritative hydrated value", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.sidebarTaskPrefs = {
        pinnedTaskIds: ["local-pin"],
        orderedTaskIds: ["local-order"],
        subtaskOrderByParentId: { shared: ["local-child"], localOnly: ["child"] },
        syncError: "retry",
      };
      hydrateState(draft, {
        userSettings: {
          sidebarTaskPrefs: {
            pinnedTaskIds: ["server-pin"],
            orderedTaskIds: ["server-order"],
            subtaskOrderByParentId: { shared: ["server-child"], serverOnly: ["child"] },
          },
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.sidebarTaskPrefs).toEqual({
      pinnedTaskIds: ["server-pin"],
      orderedTaskIds: ["server-order"],
      subtaskOrderByParentId: { shared: ["server-child"], serverOnly: ["child"] },
      syncError: "retry",
    });
  });
});

describe("hydrateState clears stale sidebar drafts", () => {
  it("clears the local draft when the backend draft is null", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.sidebarViews.draft = {
        baseViewId: "local",
        filters: [],
        sort: { key: "state", direction: "asc" },
        group: "state",
        groupIndent: true,
      };
      hydrateState(draft, {
        userSettings: { sidebarDraft: null },
      } as unknown as Partial<AppState>);
    });
    expect(result.sidebarViews.draft).toBeNull();
  });
});

describe("hydrateState — sidebar draft migration", () => {
  it("preserves an archived clause during hydration", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      hydrateState(draft, {
        userSettings: {
          sidebarDraft: {
            baseViewId: "server",
            filters: [{ id: "archived", dimension: "archived", op: "is", value: true }],
            sort: { key: "state", direction: "asc" },
            group: "none",
          },
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.sidebarViews.draft?.filters).toEqual([
      { id: "archived", dimension: "archived", op: "is", value: true },
    ]);
  });
});

describe("hydrateState — session runtime model state", () => {
  const sessionId = "session-1";
  const modelId = "claude-opus-4-8";
  const liveModelId = "live-model";

  it("force-merges sessionModels over live state so the selector survives resume", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.sessionModels.bySessionId[sessionId] = {
        currentModelId: liveModelId,
        models: [{ modelId: liveModelId, name: "Live" }],
        configOptions: [],
      };
      hydrateState(
        draft,
        {
          sessionModels: {
            bySessionId: {
              [sessionId]: {
                currentModelId: modelId,
                models: [{ modelId, name: "Opus" }],
                configOptions: [],
              },
            },
          },
        } as unknown as Partial<AppState>,
        { activeSessionId: sessionId, forceMergeSessionId: sessionId },
      );
    });

    expect(result.sessionModels.bySessionId[sessionId]).toEqual({
      currentModelId: modelId,
      models: [{ modelId, name: "Opus" }],
      configOptions: [],
    });
  });

  it("force-merges sessionMcpStatus over live state", () => {
    const bootHistory: MCPAttachmentHistory = {
      version: 1,
      current: {
        attachment_attempt_id: "attempt-boot",
        started_at: "2026-06-11T00:00:00.000Z",
        servers: [{ name: "fs", status: "connected" }],
      },
    };
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.sessionMcpStatus.bySessionId[sessionId] = {
        version: 1,
        current: {
          attachment_attempt_id: "attempt-live",
          started_at: "2026-06-10T00:00:00.000Z",
          servers: [{ name: "stale", status: "failed" }],
        },
      };
      hydrateState(
        draft,
        {
          sessionMcpStatus: { bySessionId: { [sessionId]: bootHistory } },
        } as unknown as Partial<AppState>,
        { activeSessionId: sessionId, forceMergeSessionId: sessionId },
      );
    });

    expect(result.sessionMcpStatus.bySessionId[sessionId]).toEqual(bootHistory);
  });

  it("does not overwrite live model state for the active (non-force-merged) session", () => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.sessionModels.bySessionId["active-session"] = {
        currentModelId: liveModelId,
        models: [],
        configOptions: [],
      };
      hydrateState(
        draft,
        {
          sessionModels: {
            bySessionId: {
              "active-session": {
                currentModelId: "stale-model",
                models: [],
                configOptions: [],
              },
            },
          },
        } as unknown as Partial<AppState>,
        { activeSessionId: "active-session" },
      );
    });

    expect(result.sessionModels.bySessionId["active-session"].currentModelId).toBe(liveModelId);

    const systemResult = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      hydrateState(draft, {});
    });
    expect(systemResult.system).toEqual(defaultState.system);
  });
});

describe("hydrateState — route MCP status freshness", () => {
  it("keeps newer live MCP state when force-merging an older route snapshot", () => {
    const routeHistory: MCPAttachmentHistory = {
      version: 1,
      current: {
        attachment_attempt_id: "attempt-route",
        started_at: "2026-06-10T00:00:00.000Z",
        servers: [{ name: "route", status: "connected" }],
      },
    };
    const liveHistory: MCPAttachmentHistory = {
      version: 1,
      current: {
        attachment_attempt_id: "attempt-live",
        started_at: "2026-06-11T00:00:00.000Z",
        updated_at: "2026-06-11T00:01:00.000Z",
        servers: [{ name: "live", status: "active" }],
      },
    };
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      draft.sessionMcpStatus.bySessionId["session-1"] = liveHistory;
      hydrateState(
        draft,
        {
          sessionMcpStatus: { bySessionId: { "session-1": routeHistory } },
        } as unknown as Partial<AppState>,
        { activeSessionId: "session-1", forceMergeSessionId: "session-1" },
      );
    });

    expect(result.sessionMcpStatus.bySessionId["session-1"]).toEqual(liveHistory);
  });
});

it.each([true, false])(
  "turn hydration marks a session only when it is force-merged",
  (forceMerge) => {
    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      if (!forceMerge) draft.turns.bySession["session-1"] = [];
      hydrateState(
        draft,
        { turns: { bySession: { "session-1": [] } } } as unknown as Partial<AppState>,
        { activeSessionId: "session-1", forceMergeSessionId: forceMerge ? "session-1" : null },
      );
    });

    expect(result.turns.loadedBySession).toEqual(forceMerge ? { "session-1": true } : {});
  },
);

it("marks an absent inactive session after ordinary turn hydration", () => {
  const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
    hydrateState(
      draft,
      { turns: { bySession: { "session-1": [] } } } as unknown as Partial<AppState>,
      { activeSessionId: "other-session", forceMergeSessionId: null },
    );
  });

  expect(result.turns.loadedBySession["session-1"]).toBe(true);
});

describe("hydrateState — prepare progress from session metadata", () => {
  const PREPARE_ERROR = "prepare script failed: exit status 137";

  it("hydrates prepare progress from the active session prepare_result metadata", () => {
    const sessionId = "prepare-session";
    const taskId = "prepare-task";
    const timestamp = "2026-10-27T10:00:00Z";

    const result = produce(makeAppDraft(), (draft: Draft<AppState>) => {
      hydrateState(draft, {
        taskSessions: {
          items: {
            [sessionId]: {
              id: sessionId,
              task_id: taskId,
              state: "FAILED",
              started_at: timestamp,
              updated_at: timestamp,
              error_message: "Environment setup failed",
              metadata: {
                prepare_result: {
                  status: "failed",
                  error_message: PREPARE_ERROR,
                  steps: [
                    {
                      name: "Running prepare script",
                      status: "failed",
                      output: "cloning repository",
                      error: PREPARE_ERROR,
                    },
                  ],
                },
              },
            },
          },
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.prepareProgress.bySessionId[sessionId]).toMatchObject({
      sessionId,
      status: "failed",
      errorMessage: PREPARE_ERROR,
      steps: [
        {
          name: "Running prepare script",
          status: "failed",
          output: "cloning repository",
          error: PREPARE_ERROR,
        },
      ],
    });
  });

  it("does not overwrite live prepare progress with hydrated session metadata", () => {
    const sessionId = "prepare-session";
    const taskId = "prepare-task";
    const timestamp = "2026-10-27T10:00:00Z";
    const draft = makeAppDraft();
    draft.prepareProgress.bySessionId[sessionId] = {
      sessionId,
      status: "running",
      steps: [{ name: "clone", status: "running" }],
    };

    const result = produce(draft, (next: Draft<AppState>) => {
      hydrateState(next, {
        taskSessions: {
          items: {
            [sessionId]: {
              id: sessionId,
              task_id: taskId,
              state: "FAILED",
              started_at: timestamp,
              updated_at: timestamp,
              metadata: {
                prepare_result: { status: "failed", steps: [] },
              },
            },
          },
        },
      } as unknown as Partial<AppState>);
    });

    expect(result.prepareProgress.bySessionId[sessionId].status).toBe("running");
  });
});

describe("hydrateState — runtime storage snapshots", () => {
  const localRuntime = "local_runtime";
  const timestamp = "2026-10-27T10:00:00Z";
  it("clears blocked pressure when a recovered snapshot omits pressure fields", () => {
    const sessionId = "storage-session";
    const taskId = "storage-task";
    const draft = makeAppDraft();
    draft.taskSessions.items[sessionId] = {
      id: sessionId,
      task_id: taskId,
      state: "RUNNING",
      started_at: timestamp,
      updated_at: timestamp,
      runtime_storage_health: {
        state: "normal",
        location: localRuntime,
        age_seconds: 0,
        write_pressure: true,
        producer_paused: true,
        failure_storage: { reason: "disk_quota_exceeded", location: localRuntime },
        revision: 2,
        epoch: 5,
      },
    } as never;

    const result = produce(draft, (next: Draft<AppState>) => {
      hydrateState(next, {
        taskSessions: {
          items: {
            [sessionId]: {
              id: sessionId,
              task_id: taskId,
              state: "RUNNING",
              started_at: timestamp,
              updated_at: timestamp,
              runtime_storage_health: {
                state: "normal",
                location: localRuntime,
                age_seconds: 0,
                revision: 3,
                epoch: 5,
              },
            },
          },
        },
      } as unknown as Partial<AppState>);
    });

    const health = result.taskSessions.items[sessionId]?.runtime_storage_health;
    expect(health?.revision).toBe(3);
    expect(health?.write_pressure).toBeUndefined();
    expect(health?.producer_paused).toBeUndefined();
    expect(health?.failure_storage).toBeUndefined();
  });
});

describe("hydrateState: hidden-inclusive workflow coverage", () => {
  it("replaces the coverage map whenever workflow items are hydrated", () => {
    const draft = makeAppDraft();
    draft.workflows.hiddenLoadedByWorkspaceId = { "ws-1": true };

    produce(draft, (d: Draft<AppState>) => {
      hydrateState(d, { workflows: { items: [], activeId: null } });
      expect(d.workflows.hiddenLoadedByWorkspaceId).toEqual({});
      hydrateState(d, {
        workflows: { items: [], activeId: null, hiddenLoadedByWorkspaceId: { "ws-2": true } },
      });
      expect(d.workflows.hiddenLoadedByWorkspaceId).toEqual({ "ws-2": true });
    });
  });

  it("keeps the coverage map when only the active workflow is hydrated", () => {
    const draft = makeAppDraft();
    draft.workflows.hiddenLoadedByWorkspaceId = { "ws-1": true };

    produce(draft, (d: Draft<AppState>) => {
      hydrateState(d, { workflows: { activeId: "wf-1" } as AppState["workflows"] });
      expect(d.workflows.hiddenLoadedByWorkspaceId).toEqual({ "ws-1": true });
    });
  });
});
