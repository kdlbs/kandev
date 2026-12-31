import { afterEach, describe, expect, it, vi } from "vitest";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { ReviewedPluginLoadError, loadReviewedPlugin, unloadPlugin } from "./host";
import { pluginRegistry } from "./registry";
import type { ActivePlugin, PluginHostApi, PluginRegistry } from "./types";

const NOOP_TOAST = new Proxy(() => 0, {
  get: () => () => 0,
}) as unknown as PluginHostApi["toast"];

vi.mock("@/lib/config", () => ({
  getBackendConfig: () => ({ apiBaseUrl: "" }),
}));

type FakeWindow = Window & {
  registerKandevPlugin: (id: string, plugin: unknown, moduleUrl?: string) => void;
};

function makeHostFactory(pluginId: string): PluginHostApi {
  return {
    pluginId,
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
    i18n: {
      locale: "en",
      t: (key) => key,
      useTranslation: () => ({ locale: "en", t: (key) => key }),
    },
    ui: {} as PluginHostApi["ui"],
    useResponsiveBreakpoint,
    theme: "light",
    onThemeChange: () => () => {},
    navigate: () => {},
    openModal: () => ({ close: () => {} }),
    openTaskLinkDialog: () => ({ close: () => {} }),
    openTaskReview: () => {},
    toast: NOOP_TOAST,
    useSettingsSaveContributor: () => {},
    setIntegrationEnabled: () => {},
    utils: {
      cn: () => "",
      generateUUID: () => "uuid",
      formatRelativeTime: () => "",
      integrationStatusRefreshMs: 90000,
    },
    storage: {
      get: async () => undefined,
      set: async () => ({ updatedAt: "" }),
      delete: async () => {},
      list: async () => [],
      subscribe: () => () => {},
    },
  };
}

function activePlugin(overrides: Partial<ActivePlugin> = {}): ActivePlugin {
  return {
    id: "plugin-a",
    name: "Plugin A",
    bundleUrl: "/api/plugins/plugin-a/bundle",
    ...overrides,
  };
}

function registerFake(id: string, plugin: unknown, moduleUrl?: string) {
  (window as unknown as FakeWindow).registerKandevPlugin(id, plugin, moduleUrl);
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("reviewed loader preview", () => {
  it("accepts a reviewed module that registers without a module URL", async () => {
    const id = "card-no-url";
    const load = loadReviewedPlugin(
      activePlugin({ id, bundleUrl: "blob:card-no-url" }),
      makeHostFactory,
      { confirm: async () => {} },
      async () => {
        registerFake(id, {
          initialize(registry: PluginRegistry) {
            registry.registerRoute(`/plugins/${id}`, () => null);
          },
        });
      },
    );
    try {
      await load;
      expect(pluginRegistry.getRoutes().some((route) => route.pluginId === id)).toBe(true);
    } finally {
      unloadPlugin(id, { evictCache: true });
    }
  });

  it("runs a reviewed preview after initialize registration and before confirm", async () => {
    const id = "card-preview";
    const events: string[] = [];
    const Component = () => null;
    const load = loadReviewedPlugin(
      activePlugin({ id, bundleUrl: "/card-preview.js" }),
      makeHostFactory,
      {
        preview: (routes) => {
          events.push(`preview:${routes.map((route) => route.path).join(",")}`);
          expect(pluginRegistry.getRoutes().some((route) => route.pluginId === id)).toBe(false);
        },
        confirm: async () => {
          events.push("confirm");
        },
      },
      async (url) =>
        registerFake(
          id,
          {
            initialize(registry: PluginRegistry) {
              events.push("initialize");
              registry.registerRoute(`/plugins/${id}`, Component);
            },
          },
          url,
        ),
    );
    try {
      await load;
      expect(events).toEqual(["initialize", `preview:/plugins/${id}`, "confirm"]);
      expect(pluginRegistry.getRoutes()).toContainEqual(
        expect.objectContaining({ pluginId: id, path: `/plugins/${id}` }),
      );
    } finally {
      unloadPlugin(id, { evictCache: true });
    }
  });
});

describe("reviewed loader failures", () => {
  it("classifies reviewed load, start and preview failures", async () => {
    const cases: Array<{
      id: string;
      phase: "load" | "start" | "render";
      bundle: (id: string) => unknown;
      preview?: () => void;
    }> = [
      {
        id: "card-load-fail",
        phase: "load",
        bundle: () => {
          throw new Error("import failed");
        },
      },
      {
        id: "card-start-fail",
        phase: "start",
        bundle: (id) => ({
          initialize(registry: PluginRegistry) {
            registry.registerRoute(`/plugins/${id}`, () => null);
            throw new Error("initialize failed");
          },
        }),
      },
      {
        id: "card-render-fail",
        phase: "render",
        bundle: (id) => ({
          initialize(registry: PluginRegistry) {
            registry.registerRoute(`/plugins/${id}`, () => null);
          },
        }),
        preview: () => {
          throw new Error("preview failed");
        },
      },
    ];
    for (const tc of cases) {
      const load = loadReviewedPlugin(
        activePlugin({ id: tc.id, bundleUrl: `/${tc.id}.js` }),
        makeHostFactory,
        {
          preview: tc.preview,
          confirm: async () => {},
        },
        async (url) => registerFake(tc.id, tc.bundle(tc.id), url),
      );
      await expect(load).rejects.toBeInstanceOf(ReviewedPluginLoadError);
      await load.catch((error: unknown) => {
        expect((error as ReviewedPluginLoadError).phase).toBe(tc.phase);
      });
      unloadPlugin(tc.id, { evictCache: true });
    }
  });
});
