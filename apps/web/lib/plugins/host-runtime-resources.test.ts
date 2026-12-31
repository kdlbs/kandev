import { describe, expect, it, vi } from "vitest";

import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { generationFencedHost, PluginLoadResources } from "./host-runtime-resources";
import type { PluginHostApi } from "./types";

const WORKSPACE_ID = "workspace-1";

function makeHost(setIntegrationEnabled: PluginHostApi["setIntegrationEnabled"]): PluginHostApi {
  return {
    pluginId: "plugin-a",
    React: {} as PluginHostApi["React"],
    jsx: {} as PluginHostApi["jsx"],
    conversation: {} as PluginHostApi["conversation"],
    store: {
      getState: () => ({}) as never,
      setState: () => {},
      subscribe: () => () => {},
    },
    context: {
      getActiveWorkspaceId: () => undefined,
      subscribeActiveWorkspace: () => () => {},
      getWorkspaceIds: () => [],
      subscribeWorkspaces: () => () => {},
      getTaskCreationContext: () => null,
      subscribeTaskCreationContext: () => () => {},
      resolveRepositoryId: () => undefined,
    },
    api: {
      fetch: async () => new Response(),
      invokeAction: async <TResponse>() => undefined as TResponse,
      baseUrl: "",
    },
    ui: {} as PluginHostApi["ui"],
    i18n: {
      locale: "en",
      t: (key) => key,
      useTranslation: () => ({ locale: "en", t: (key: string) => key }),
    },
    useResponsiveBreakpoint,
    theme: "light",
    onThemeChange: () => () => {},
    navigate: () => {},
    openModal: () => ({ close: () => {} }),
    openTaskLinkDialog: () => ({ close: () => {} }),
    openTaskReview: () => {},
    toast: new Proxy(() => 0, { get: () => () => 0 }) as unknown as PluginHostApi["toast"],
    utils: {
      cn: () => "",
      generateUUID: () => "uuid",
      formatRelativeTime: () => "",
      integrationStatusRefreshMs: 90000,
    },
    useSettingsSaveContributor: () => {},
    setIntegrationEnabled,
    storage: {
      get: async () => undefined,
      set: async () => ({ updatedAt: "" }),
      delete: async () => {},
      list: async () => [],
      subscribe: () => () => {},
    },
  };
}

describe("generationFencedHost integration state", () => {
  it("forwards the integration id for the active generation and blocks stale writes", () => {
    const setIntegrationEnabled = vi.fn();
    let current = true;
    const host = makeHost(
      setIntegrationEnabled as unknown as PluginHostApi["setIntegrationEnabled"],
    );
    const fenced = generationFencedHost(
      host,
      () => current,
      new PluginLoadResources(host.pluginId),
    );

    const publish = fenced.setIntegrationEnabled as unknown as (
      integrationId: string,
      workspaceId: string,
      enabled: boolean,
    ) => void;
    publish("source-control", WORKSPACE_ID, true);
    current = false;
    publish("source-control", WORKSPACE_ID, false);

    expect(setIntegrationEnabled).toHaveBeenCalledExactlyOnceWith(
      "source-control",
      WORKSPACE_ID,
      true,
    );
  });

  it("revokes workspace-label subscriptions with their plugin generation", () => {
    let current = true;
    let publishLabels: ((labels: readonly { id: string; label: string }[]) => void) | undefined;
    const unsubscribe = vi.fn();
    const host = makeHost(vi.fn() as PluginHostApi["setIntegrationEnabled"]);
    const hostContext = host.context as PluginHostApi["context"] & {
      subscribeWorkspaceLabels?: (
        listener: (labels: readonly { id: string; label: string }[]) => void,
      ) => () => void;
      getWorkspaceLabels?: () => readonly { id: string; label: string }[];
    };
    hostContext.subscribeWorkspaceLabels = (listener) => {
      publishLabels = listener;
      return unsubscribe;
    };
    const resources = new PluginLoadResources(host.pluginId);
    const fenced = generationFencedHost(host, () => current, resources);
    const listener = vi.fn();
    const fencedContext = fenced.context as PluginHostApi["context"] & {
      subscribeWorkspaceLabels?: (
        listener: (labels: readonly { id: string; label: string }[]) => void,
      ) => () => void;
      getWorkspaceLabels?: () => readonly { id: string; label: string }[];
    };

    fencedContext.subscribeWorkspaceLabels?.(listener);
    publishLabels?.([{ id: WORKSPACE_ID, label: "Research" }]);
    current = false;
    resources.revoke();
    publishLabels?.([{ id: WORKSPACE_ID, label: "Renamed" }]);

    expect(listener).toHaveBeenCalledExactlyOnceWith([{ id: WORKSPACE_ID, label: "Research" }]);
    expect(unsubscribe).toHaveBeenCalledOnce();
    expect(fencedContext.getWorkspaceLabels?.()).toEqual([]);
  });
});

describe("generationFencedHost data resources", () => {
  it("returns the same fenced wrapper for repeated resource lookups", () => {
    const host = makeHost(vi.fn() as PluginHostApi["setIntegrationEnabled"]);
    const resource = {
      getSnapshot: () => ({ kind: "loading" as const }),
      subscribe: () => () => {},
      refetch: async () => {},
    };
    host.dataV1 = {
      selectedAgent: () => resource,
      tasks: () => resource,
      sessions: () => resource,
      openTask: async () => "unavailable",
      openChat: async () => "unavailable",
    };
    const fenced = generationFencedHost(host, () => true, new PluginLoadResources(host.pluginId));

    expect(fenced.dataV1?.selectedAgent()).toBe(fenced.dataV1?.selectedAgent());
    expect(fenced.dataV1?.tasks("workflow-1")).toBe(fenced.dataV1?.tasks("workflow-1"));
    expect(fenced.dataV1?.sessions("task-1")).toBe(fenced.dataV1?.sessions("task-1"));
  });
});

describe("generationFencedHost conversation state", () => {
  it("returns inert conversation capabilities after generation revocation", async () => {
    let current = true;
    const host = makeHost(vi.fn() as PluginHostApi["setIntegrationEnabled"]);
    const loadMore = vi.fn(async () => 1);
    const retry = vi.fn();
    host.conversation = {
      useSessionMessages: () => ({
        messages: [{ id: "message-1" }] as never,
        loading: false,
        hydrated: true,
        loadingMore: false,
        error: null,
        hasMore: true,
        removed: false,
        loadMore,
        retry,
      }),
      useSessionTurns: () => ({
        turns: [{ id: "turn-1" }] as never,
        loading: false,
        hydrated: true,
        error: null,
        removed: false,
        retry,
      }),
      useMessageFavorite: () => true,
    };
    const fenced = generationFencedHost(
      host,
      () => current,
      new PluginLoadResources(host.pluginId),
    );

    expect(
      fenced.conversation.useSessionMessages({ sessionId: "session-1" }).messages,
    ).toHaveLength(1);
    current = false;
    const staleMessages = fenced.conversation.useSessionMessages({ sessionId: "session-1" });
    const staleTurns = fenced.conversation.useSessionTurns("session-1");

    expect(staleMessages.messages).toEqual([]);
    expect(await staleMessages.loadMore()).toBe(0);
    staleMessages.retry();
    staleTurns.retry();
    expect(retry).not.toHaveBeenCalled();
    expect(fenced.conversation.useMessageFavorite("session-1", "message-1")).toBe(false);
  });
});
