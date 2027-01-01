import { beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { createWorkspaceAccessRefresh } from "./refresh-workspace-access";

const readWorkspaces = vi.hoisted(() => vi.fn());
vi.mock("@/hooks/journey-metadata-resources", () => ({ readJourneyWorkspaces: readWorkspaces }));
vi.mock("@/lib/state/shared-resource-reads", () => ({ stateReadScopeIdentity: () => "scope" }));

function storeWith(workbench: boolean) {
  const state = {
    features: { workbench },
    workspaces: { activeId: "gone", items: [] },
    setActiveWorkspace: vi.fn(),
    setWorkspaces: vi.fn(),
  };
  return { state, store: { getState: () => state } as unknown as StoreApi<AppState> };
}

describe("createWorkspaceAccessRefresh", () => {
  beforeEach(() => {
    readWorkspaces.mockReset().mockResolvedValue({ workspaces: [] });
  });

  it("reads nothing when workspace apps are off", () => {
    const { state, store } = storeWith(false);
    createWorkspaceAccessRefresh(store).refresh();
    expect(readWorkspaces).not.toHaveBeenCalled();
    expect(state.setWorkspaces).not.toHaveBeenCalled();
  });

  it("drops a workspace the person can no longer open", async () => {
    const { state, store } = storeWith(true);
    createWorkspaceAccessRefresh(store).refresh();
    await vi.waitFor(() => expect(state.setWorkspaces).toHaveBeenCalledWith([]));
    expect(state.setActiveWorkspace).toHaveBeenCalledWith(null);
  });
});
