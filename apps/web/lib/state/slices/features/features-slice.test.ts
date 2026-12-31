import { describe, expect, it } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import { createAppStore } from "@/lib/state/store";
import { createFeaturesSlice, defaultFeaturesState } from "./features-slice";
import { defaultFeatureFlags } from "./types";
import type { FeatureFlags, FeaturesSlice } from "./types";

function makeStore() {
  return create<FeaturesSlice>()(immer((set) => createFeaturesSlice(set)));
}

function flagsWith(value: boolean): FeatureFlags {
  return Object.fromEntries(
    Object.keys(defaultFeatureFlags).map((name) => [name, value]),
  ) as FeatureFlags;
}

describe("features slice", () => {
  // Dynamic agent routing and usage history ship on by explicit product
  // decision. All other release toggles stay off in the frontend fallback
  // state until SSR hydrates the backend's effective values.
  it("defaults only shipped-on flags to true", () => {
    const store = makeStore();
    const shippedOn = new Set(["dynamicAgentRouting", "usageHistory"]);
    for (const [name, value] of Object.entries(defaultFeaturesState.features)) {
      expect(value, `default of features.${name}`).toBe(shippedOn.has(name));
    }
    expect(store.getState().features).toEqual({
      ...flagsWith(false),
      dynamicAgentRouting: true,
      usageHistory: true,
    });
  });

  it("setFeatures replaces the whole flag map", () => {
    const store = makeStore();
    store.getState().setFeatures(flagsWith(true));
    expect(store.getState().features).toEqual(flagsWith(true));
    store.getState().setFeatures(flagsWith(false));
    expect(store.getState().features).toEqual(flagsWith(false));
  });

  it("composes with hydrated flags in the app store", () => {
    const bootFlags = flagsWith(true);
    const store = createAppStore({ features: bootFlags });
    const unrelatedAuthState = store.getState().auth;
    const unrelatedWorkspaceState = store.getState().workspaces;

    expect(store.getState().features).toEqual(bootFlags);
    store.getState().setFeatures(flagsWith(false));
    expect(store.getState().features).toEqual(flagsWith(false));
    expect(store.getState().auth).toBe(unrelatedAuthState);
    expect(store.getState().workspaces).toBe(unrelatedWorkspaceState);
  });
});
