import { renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Repository } from "@/lib/types/http";

const state = vi.hoisted(() => ({
  items: [] as { id: string; workspaceId: string }[],
  hiddenLoaded: false,
  userSettings: {} as Record<string, unknown>,
}));

vi.mock("@/components/state-provider", () => {
  const getState = () => ({
    workflows: {
      items: state.items,
      hiddenLoadedByWorkspaceId: state.hiddenLoaded ? { "ws-1": true } : {},
    },
    userSettings: state.userSettings,
  });
  return {
    useAppStore: (selector: (s: unknown) => unknown) => selector(getState()),
    useAppStoreApi: () => ({ getState }),
  };
});

import { usePruneStaleSelections } from "./use-user-display-settings";

type Settings = Parameters<typeof usePruneStaleSelections>[0];

function settings(workflowFilterIds: string[]): Settings {
  const value = {
    loaded: true,
    workspaceId: "ws-1",
    selectionWorkspaceId: "ws-1",
    workflowFilterIds,
    repositoryIds: [],
  };
  state.userSettings = value;
  return value as unknown as Settings;
}

async function runPrune(userSettings: Settings, commit: (next: unknown) => void) {
  renderHook(() =>
    usePruneStaleSelections(userSettings, "ws-1", [] as Repository[], false, commit),
  );
  await Promise.resolve();
}

describe("usePruneStaleSelections", () => {
  beforeEach(() => {
    state.items = [{ id: "wf-a", workspaceId: "ws-1" }];
    state.hiddenLoaded = false;
    window.history.replaceState({}, "", "/");
  });
  afterEach(() => window.history.replaceState({}, "", "/"));

  it("never prunes against a visible-only workflow list", async () => {
    const commit = vi.fn();
    await runPrune(settings(["wf-a", "hidden-b"]), commit);
    expect(commit).not.toHaveBeenCalled();
  });

  it("drops only the id a hidden-inclusive list does not contain, once", async () => {
    state.hiddenLoaded = true;
    const commit = vi.fn();
    await runPrune(settings(["wf-a", "gone"]), commit);
    expect(commit).toHaveBeenCalledTimes(1);
    expect(commit).toHaveBeenCalledWith(
      expect.objectContaining({ workflowFilterIds: ["wf-a"], workspaceId: "ws-1" }),
    );
  });

  it("does not prune on the Tasks list route", async () => {
    state.hiddenLoaded = true;
    window.history.replaceState({}, "", "/tasks");
    const commit = vi.fn();
    await runPrune(settings(["wf-a", "gone"]), commit);
    expect(commit).not.toHaveBeenCalled();
  });
});
