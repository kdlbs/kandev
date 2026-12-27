import { beforeEach, expect, it, vi } from "vitest";
import { produce } from "immer";
import { createAppStore } from "@/lib/state/store";
import { defaultState } from "@/lib/state/default-state";
import { hydrateState } from "@/lib/state/hydration/hydrator";
import type { AppState } from "@/lib/state/store";

const { fetchRecentUseMock } = vi.hoisted(() => ({ fetchRecentUseMock: vi.fn() }));

vi.mock("@/lib/api/domains/repository-recent-use-api", () => ({
  fetchRepositoryRecentUse: fetchRecentUseMock,
}));

import { ensureRepositoryRecentUseLoaded } from "@/lib/repository-recent-use";

const WORKSPACE_ONE = "workspace-1";
const WORKSPACE_TWO = "workspace-2";
const OTHER_REPO_ID = "repo-other";

const record = (repositoryIds: string[], revision: number, workspaceId = WORKSPACE_ONE) => ({
  workspaceId,
  repositoryIds,
  revision,
  updatedAt: `revision-${revision}`,
});

beforeEach(() => {
  fetchRecentUseMock.mockReset();
});

// @covers AC-TASKS-REPO-PICKER-RANKING-003.2
it("hydrates boot records and rejects equal or older revisions per workspace", () => {
  const bootRecord = record(["repo-boot"], 4);
  const hydrated = produce(defaultState as AppState, (draft) => {
    hydrateState(draft, {
      repositoryRecentUse: {
        loaded: true,
        records: { [WORKSPACE_ONE]: bootRecord },
      },
    } as unknown as Partial<AppState>);
  });
  expect(hydrated.repositoryRecentUse.records[WORKSPACE_ONE]).toEqual(bootRecord);

  const store = createAppStore({ repositoryRecentUse: hydrated.repositoryRecentUse });
  store.getState().applyRepositoryRecentUse(WORKSPACE_ONE, record(["repo-stale"], 3));
  store.getState().applyRepositoryRecentUse(WORKSPACE_ONE, record(["repo-equal"], 4));
  expect(store.getState().repositoryRecentUse.records[WORKSPACE_ONE]).toEqual(bootRecord);

  store.getState().applyRepositoryRecentUse(WORKSPACE_ONE, record(["repo-new"], 5));
  store
    .getState()
    .applyRepositoryRecentUse(WORKSPACE_TWO, record([OTHER_REPO_ID], 1, WORKSPACE_TWO));
  expect(store.getState().repositoryRecentUse.records[WORKSPACE_ONE]).toEqual(
    record(["repo-new"], 5),
  );
  expect(store.getState().repositoryRecentUse.records[WORKSPACE_TWO]).toEqual(
    record([OTHER_REPO_ID], 1, WORKSPACE_TWO),
  );
});

it("leaves missing boot state unloaded so the picker can fall back to the API", () => {
  const store = createAppStore();
  expect(store.getState().repositoryRecentUse.loaded).toBe(false);
  fetchRecentUseMock.mockResolvedValue([
    {
      workspace_id: WORKSPACE_ONE,
      repository_ids: ["repo-api"],
      revision: 2,
      updated_at: "2026-12-17T10:00:00Z",
    },
  ]);

  return ensureRepositoryRecentUseLoaded(store).then(() => {
    expect(store.getState().repositoryRecentUse).toMatchObject({
      loaded: true,
      records: { [WORKSPACE_ONE]: { repositoryIds: ["repo-api"], revision: 2 } },
    });
  });
});

it("deduplicates fallback requests and keeps a newer live revision over the response", async () => {
  let resolveFetch!: (records: unknown[]) => void;
  fetchRecentUseMock.mockReturnValue(
    new Promise<unknown[]>((resolve) => {
      resolveFetch = resolve;
    }),
  );
  const store = createAppStore();
  const first = ensureRepositoryRecentUseLoaded(store);
  const second = ensureRepositoryRecentUseLoaded(store);
  expect(fetchRecentUseMock).toHaveBeenCalledOnce();

  store.getState().applyRepositoryRecentUse(WORKSPACE_ONE, record(["repo-live"], 7));
  resolveFetch([
    {
      workspace_id: WORKSPACE_ONE,
      repository_ids: ["repo-old"],
      revision: 6,
      updated_at: "2026-12-17T09:00:00Z",
    },
  ]);
  await Promise.all([first, second]);

  expect(store.getState().repositoryRecentUse.records[WORKSPACE_ONE]).toEqual(
    record(["repo-live"], 7),
  );
});

it("keeps a workspace-only live event unloaded until the full history fetch completes", async () => {
  const store = createAppStore();
  store.getState().applyRepositoryRecentUse(WORKSPACE_ONE, record(["repo-live"], 2));
  expect(store.getState().repositoryRecentUse.loaded).toBe(false);
  fetchRecentUseMock.mockResolvedValue([
    {
      workspace_id: WORKSPACE_ONE,
      repository_ids: ["repo-old"],
      revision: 1,
      updated_at: "older",
    },
    {
      workspace_id: WORKSPACE_TWO,
      repository_ids: [OTHER_REPO_ID],
      revision: 1,
      updated_at: "other",
    },
  ]);

  await ensureRepositoryRecentUseLoaded(store);

  expect(store.getState().repositoryRecentUse).toMatchObject({
    loaded: true,
    records: {
      [WORKSPACE_ONE]: record(["repo-live"], 2),
      [WORKSPACE_TWO]: {
        ...record([OTHER_REPO_ID], 1, WORKSPACE_TWO),
        updatedAt: "other",
      },
    },
  });
});

it("swallows a failed best-effort fallback without marking empty history as loaded", async () => {
  const store = createAppStore();
  fetchRecentUseMock.mockRejectedValueOnce(new Error("offline"));

  await expect(ensureRepositoryRecentUseLoaded(store)).resolves.toBeUndefined();
  expect(store.getState().repositoryRecentUse.loaded).toBe(false);
});
