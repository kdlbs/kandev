import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";

const listPlugins = vi.hoisted(() => vi.fn());

vi.mock("@/lib/api/domains/plugins-api", () => ({ listPlugins }));
vi.mock("@/lib/i18n", () => ({ t: (key: string) => key }));

type PluginState = {
  items: unknown[];
  loading: boolean;
  loaded: boolean;
  error: string | null;
  setPlugins: (items: unknown[]) => void;
  setPluginsLoading: (loading: boolean) => void;
  setPluginsError: (error: string | null) => void;
};

let pluginState: PluginState;
let store: StoreApi<AppState>;

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: AppState) => unknown) => selector(storeState()),
  useAppStoreApi: () => storeApi(),
}));

function storeState(): AppState {
  return { plugins: pluginState } as unknown as AppState;
}

function storeApi(): StoreApi<AppState> {
  return store;
}

import { usePlugins } from "./use-plugins";

function makePluginState(
  overrides: Partial<Pick<PluginState, "items" | "loading" | "loaded" | "error">> = {},
): PluginState {
  return {
    items: [],
    loading: false,
    loaded: false,
    error: null,
    ...overrides,
    setPlugins: (items) => {
      pluginState.items = items;
      pluginState.loaded = true;
      pluginState.error = null;
    },
    setPluginsLoading: (loading) => {
      pluginState.loading = loading;
    },
    setPluginsError: (error) => {
      pluginState.error = error;
    },
  };
}

function createStore(): StoreApi<AppState> {
  const state = {
    plugins: pluginState,
    setPlugins: pluginState.setPlugins,
    setPluginsLoading: pluginState.setPluginsLoading,
    setPluginsError: pluginState.setPluginsError,
  };
  return {
    getState: () => state as unknown as AppState,
    setState: () => undefined,
    subscribe: () => () => undefined,
  } as unknown as StoreApi<AppState>;
}

beforeEach(() => {
  pluginState = makePluginState();
  store = createStore();
  listPlugins.mockReset();
});

describe("usePlugins shared load", () => {
  it("issues one request for concurrent hook mounts", async () => {
    let resolve!: (value: unknown) => void;
    listPlugins.mockReturnValue(new Promise((done) => (resolve = done)));

    renderHook(() => ({
      search: usePlugins(),
      menu: usePlugins(),
    }));

    expect(listPlugins).toHaveBeenCalledTimes(1);
    await act(async () => {
      resolve([{ id: "voice" }]);
      await Promise.resolve();
    });
    await waitFor(() => expect(pluginState.loaded).toBe(true));
    expect(pluginState.items).toEqual([{ id: "voice" }]);
  });

  it("refreshes a loaded store on a new mount", async () => {
    pluginState = makePluginState({ items: [{ id: "cached" }], loaded: true });
    store = createStore();
    listPlugins.mockResolvedValue([{ id: "fresh" }]);

    renderHook(() => usePlugins());
    await waitFor(() => expect(listPlugins).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(pluginState.items).toEqual([{ id: "fresh" }]));
  });
});

it("a post-mutation refresh supersedes a pending pre-mutation read", async () => {
  const prior = Promise.withResolvers<unknown[]>();
  listPlugins.mockReturnValueOnce(prior.promise).mockResolvedValueOnce([{ id: "night" }]);
  const { result } = renderHook(() => usePlugins());
  const refreshed = result.current.reload();
  expect(listPlugins).toHaveBeenCalledTimes(2);
  await refreshed;
  prior.resolve([]);
  await prior.promise;
  expect(pluginState.items).toEqual([{ id: "night" }]);
});
