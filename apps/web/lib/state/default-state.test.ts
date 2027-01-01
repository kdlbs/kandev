import { describe, expect, it } from "vitest";
import { defaultState, mergeInitialState } from "./default-state";
import type { HydrationState } from "./store";

describe("turn hydration state", () => {
  it("defaults and deep-merges loaded session markers", () => {
    const state = mergeInitialState({
      turns: {
        bySession: { "session-1": [] },
        activeBySession: {},
        loadedBySession: {},
      },
    } as unknown as HydrationState);

    expect(defaultState.turns.loadedBySession).toEqual({});
    expect(state.turns.loadedBySession).toEqual({ "session-1": true });
  });

  it("keeps a bounded turn window separate from full-history completion", () => {
    const state = mergeInitialState({
      turns: {
        bySession: { "session-1": [{ id: "turn-window" }] },
        activeBySession: { "session-1": "turn-window" },
        loadedBySession: {},
        windowCoverageBySession: {
          "session-1": { messageIds: ["message-1"], activeTurnObserved: true },
        },
      },
    } as unknown as HydrationState);

    expect(state.turns.loadedBySession).toEqual({});
    expect(state.turns.windowCoverageBySession?.["session-1"]).toEqual({
      messageIds: ["message-1"],
      activeTurnObserved: true,
    });
  });
});

describe("prompt hydration authority (AC-UI-PINNED-PROMPT-AVAILABILITY-001.6)", () => {
  it("hydrates only rows and metadata, not observed or deleted prompt identities", () => {
    const state = mergeInitialState({
      messagePrompts: {
        bySession: { session: [] },
        metaBySession: {},
        authoritativeBySession: { session: true },
        observedBySession: {
          session: {
            ids: { old: true },
            newestKey: { id: "old", created_at: "2026-08-22T00:00:00Z" },
          },
        },
        deletedIdsBySession: { session: { old: true } },
      },
    } as unknown as HydrationState);

    expect(state.messagePrompts.bySession).toEqual({ session: [] });
    expect(state.messagePrompts.authoritativeBySession).toEqual({});
    expect(state.messagePrompts.observedBySession).toEqual({});
    expect(state.messagePrompts.deletedIdsBySession).toEqual({});
  });
});

describe("task session authority hydration", () => {
  it("marks hydrated session rows from both maps without consulting task loaded flags", () => {
    const loaded = { id: "loaded", task_id: "task-1" };
    const unloaded = { id: "unloaded", task_id: "task-2" };
    const byTaskOnly = { id: "by-task-only", task_id: "task-3" };
    const state = mergeInitialState({
      taskSessions: { items: { loaded, unloaded } },
      taskSessionsByTask: {
        itemsByTaskId: {
          "task-1": [loaded],
          "task-2": [unloaded],
          "task-3": [byTaskOnly],
        },
        loadingByTaskId: {},
        loadedByTaskId: { "task-1": true, "task-2": false },
      },
    } as unknown as HydrationState);

    expect(state.taskSessions.authoritativeBySessionId).toEqual({
      loaded: true,
      unloaded: true,
      "by-task-only": true,
    });
  });

  it("ignores caller-supplied authority markers in hydration input", () => {
    const state = mergeInitialState({
      taskSessions: {
        items: {},
        authoritativeBySessionId: { forged: true },
      },
      taskSessionsByTask: {
        itemsByTaskId: {},
        loadingByTaskId: {},
        loadedByTaskId: {},
      },
    } as unknown as HydrationState);

    expect(state.taskSessions.authoritativeBySessionId).toEqual({});
  });
});

describe("quick chat hydration state", () => {
  it("marks an empty boot snapshot ready for the active workspace", () => {
    const state = mergeInitialState({
      workspaces: { items: [], activeId: "workspace-1" },
      quickChat: { sessions: [] },
    } as unknown as HydrationState);

    expect(state.quickChat.selectionReadyByWorkspace).toEqual({ "workspace-1": true });
  });
});

describe("Inbox hydration state", () => {
  it("keeps generation maps when a boot snapshot omits them", () => {
    const state = mergeInitialState({
      inbox: {
        byWorkspaceId: {},
        generationByWorkspaceId: { "workspace-1": 2 },
      },
    } as unknown as HydrationState);

    expect(state.inbox.hiddenGenerationByWorkspaceId).toEqual({});
    expect(state.inbox.generationByWorkspaceId).toEqual({ "workspace-1": 2 });
  });
});

describe("settings agent hydration", () => {
  it("restores selector creation order from boot Settings rows while preserving option metadata", () => {
    const state = mergeInitialState({
      settingsAgents: {
        items: [
          {
            id: "a",
            profiles: [
              { id: "old", created_at: "2026-01-01T00:00:00Z" },
              { id: "new", created_at: "2026-02-01T00:00:00Z" },
            ],
          },
        ],
      },
      agentProfiles: {
        items: [
          { id: "old", agent_id: "a", label: "Old", model: "old-model" },
          { id: "new", agent_id: "a", label: "New", model: "new-model" },
        ],
      },
    } as unknown as HydrationState);
    expect(state.agentProfiles.items.map((profile) => profile.id)).toEqual(["new", "old"]);
    expect(state.agentProfiles.items[0].model).toBe("new-model");
  });

  it("normalizes fallback fields from boot-hydrated profiles", () => {
    const state = mergeInitialState({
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
    } as unknown as HydrationState);

    expect(state.settingsAgents.items[0]?.profiles).toMatchObject([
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

describe("agent project hydration", () => {
  it("merges active and archived project maps without replacing collection defaults", () => {
    const state = mergeInitialState({
      agentProjects: {
        active: {
          byWorkspaceId: { "workspace-1": [{ id: "project-1" }] },
          loadedByWorkspaceId: { "workspace-1": true },
        },
        archived: {
          errorByWorkspaceId: { "workspace-2": "Could not load archived projects" },
        },
      },
    } as unknown as HydrationState);

    expect(state.agentProjects.active.byWorkspaceId["workspace-1"]).toEqual([{ id: "project-1" }]);
    expect(state.agentProjects.active.loadedByWorkspaceId["workspace-1"]).toBe(true);
    expect(state.agentProjects.active.loadingByWorkspaceId).toEqual({});
    expect(state.agentProjects.archived.errorByWorkspaceId["workspace-2"]).toBe(
      "Could not load archived projects",
    );
  });
});
