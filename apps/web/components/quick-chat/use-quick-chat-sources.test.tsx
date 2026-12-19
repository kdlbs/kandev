import { renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { QuickChatLastUsedState } from "@/lib/state/slices/settings/types";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";

const { listDirectory, localProfileId } = vi.hoisted(() => ({
  listDirectory: vi.fn(),
  localProfileId: "local-profile",
}));

vi.mock("@/lib/api/domains/fs-api", () => ({
  listDirectory: (...args: unknown[]) => listDirectory(...args),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      executors: {
        items: [
          {
            profiles: [{ id: localProfileId, executor_type: "local" }],
          },
        ],
      },
    }),
}));

vi.mock("@/hooks/domains/workspace/use-repositories", () => ({
  useRepositories: () => ({ repositories: [], isLoading: false, refresh: async () => undefined }),
}));

vi.mock("@/hooks/domains/workspace/use-repository-discovery", () => ({
  useRepositoryDiscovery: () => ({ repositories: [], hasSnapshot: false, isRefreshing: false }),
}));

vi.mock("@/hooks/domains/workspace/use-repository-sets", () => ({
  useRepositorySets: () => ({ sets: [] }),
}));

vi.mock("@/hooks/domains/github/use-branches-by-url", () => ({
  useBranchesByURL: () => ({}),
}));

vi.mock("@/hooks/domains/github/use-pr-info-by-url", () => ({
  usePRInfoByURL: () => ({}),
}));

vi.mock("@/components/task-create-dialog-repository-sets-apply", () => ({
  useApplyRepositorySet: () => () => undefined,
}));

vi.mock("@/components/task-create-dialog-remote-provider-readiness", () => ({
  hasUnavailablePickerRemoteProvider: () => false,
}));

import { useQuickChatSources } from "./use-quick-chat-sources";

const WORKSPACE_ID = "workspace-1";
const REMEMBERED_FOLDER = "/tmp/qcqa/remembered-folder";

const draft: QuickChatSetupDraft = {
  message: "",
  attachments: [],
  agentProfileId: "agent-1",
  agentProfileExplicit: false,
  repositoriesExplicit: false,
  destinationExplicit: false,
  repositories: [],
  workspaceSources: [],
};

const lastUsed: QuickChatLastUsedState = {
  agentProfileId: "agent-1",
  executorId: "local-executor",
  executorProfileId: localProfileId,
  workspaceSources: [{ kind: "folder", local_path: REMEMBERED_FOLDER }],
};

describe("useQuickChatSources remembered folder validation", () => {
  beforeEach(() => {
    listDirectory.mockReset().mockRejectedValue(new Error("failed to list directory"));
  });

  it("invalidates a missing remembered folder and blocks Quick Chat submission", async () => {
    const { result } = renderHook(() =>
      useQuickChatSources({
        workspaceId: WORKSPACE_ID,
        kind: "chat",
        executorProfileId: localProfileId,
        draft,
        lastUsed,
        onDraftChange: vi.fn(),
      }),
    );

    await waitFor(() => expect(listDirectory).toHaveBeenCalledWith(REMEMBERED_FOLDER));
    await waitFor(() => expect(result.current.selectionInvalid).toBe(true));
    expect(result.current.rememberedInvalid).toBe(true);
    expect(result.current.validationMessage).toBe(
      "A saved setup item is no longer available. Review your selection before sending.",
    );
    expect(result.current.selections).toHaveLength(1);
    expect(result.current.sourcePickerProps.invalidFolderKeys).toEqual(
      result.current.selections.map(({ key }) => key),
    );
  });

  it("keeps an existing remembered folder valid", async () => {
    listDirectory.mockResolvedValue({ path: REMEMBERED_FOLDER, parent: "/tmp/qcqa", entries: [] });
    const { result } = renderHook(() =>
      useQuickChatSources({
        workspaceId: WORKSPACE_ID,
        kind: "chat",
        executorProfileId: localProfileId,
        draft,
        lastUsed,
        onDraftChange: vi.fn(),
      }),
    );

    await waitFor(() => expect(listDirectory).toHaveBeenCalledWith(REMEMBERED_FOLDER));
    await waitFor(() => expect(result.current.selectionInvalid).toBe(false));
    expect(result.current.rememberedInvalid).toBe(false);
    expect(result.current.sourcePickerProps.invalidFolderKeys).toEqual([]);
  });
});
