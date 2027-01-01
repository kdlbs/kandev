/**
 * Integration coverage for applying a repository set while the workspace's
 * last-used contents snapshot is active.
 *
 * Applying a set is a user edit, and the rows it writes must survive the
 * open-form hydration effect re-running: `repositorySelectionsTouched` is the
 * effect's only protection. The regression this guards against: set apply
 * wrote through the pristine `reset` action, which left the draft untouched
 * and let the snapshot effect replace the applied rows with the saved
 * contents — wiping the picker back to "An empty scratch workspace will be
 * created".
 */
import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { Repository, RepositorySet } from "@/lib/types/http";
import type { TaskCreateLastUsedSourceApi } from "@/lib/types/http-user-settings";
import { repositoryId, workspaceId } from "@/lib/types/ids";
import type { TaskCreateDialogProps } from "./task-create-dialog";
import type { DialogFormState, TaskCreateEffectsArgs } from "./task-create-dialog-types";
import { useRepositorySelectionState } from "./task-create-dialog-repositories-state";
import { useRepositorySetsForTaskCreateDialog } from "./task-create-dialog-repository-sets-setup";
import { useLastUsedWorkspaceSourcesEffect } from "./task-create-dialog-workspace-defaults-effect";

const toast = vi.fn();

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@/hooks/domains/workspace/use-repository-sets", () => ({
  useRepositorySets: () => ({ sets: [] }),
}));

const WORKSPACE_ID = "ws-1";

const repositories: Repository[] = [
  { id: repositoryId("repo-1"), name: "Repo 1" } as unknown as Repository,
  { id: repositoryId("repo-2"), name: "Repo 2" } as unknown as Repository,
];

const repositorySet: RepositorySet = {
  id: "set-1",
  workspace_id: workspaceId(WORKSPACE_ID),
  name: "Set 1",
  description: "",
  repositories: [
    { repository_id: repositoryId("repo-1"), position: 0 },
    { repository_id: repositoryId("repo-2"), position: 1 },
  ],
  created_at: "2026-08-17T09:00:00Z",
  updated_at: "2026-08-17T09:00:00Z",
};

type HarnessSetters = {
  setNoRepository: (value: boolean) => void;
  setUseRemote: (value: boolean) => void;
  setWorkspacePath: (value: string) => void;
};

function useSetApplyHarness(
  setters: HarnessSetters,
  snapshotSources: TaskCreateLastUsedSourceApi[],
) {
  const selectionState = useRepositorySelectionState();
  const fs = {
    ...selectionState,
    noRepository: false,
    useRemote: false,
    ...setters,
  } as unknown as DialogFormState;
  const repositorySets = useRepositorySetsForTaskCreateDialog(
    { workspaceId: WORKSPACE_ID, open: true } as TaskCreateDialogProps,
    fs,
    repositories,
    {} as unknown as Parameters<typeof useRepositorySetsForTaskCreateDialog>[3],
    true,
  );
  useLastUsedWorkspaceSourcesEffect(fs, {
    open: true,
    workspaceId: WORKSPACE_ID,
    restoreWorkspaceContents: true,
    userSettingsLoaded: true,
    workspaceSourcesByWorkspace: { [WORKSPACE_ID]: snapshotSources },
    hasWorkspaceSourcesSnapshot: true,
  } as unknown as TaskCreateEffectsArgs);
  return { ...selectionState, onApply: repositorySets?.onApply };
}

function renderHarness(snapshotSources: TaskCreateLastUsedSourceApi[]) {
  const setters: HarnessSetters = {
    setNoRepository: vi.fn(),
    setUseRemote: vi.fn(),
    setWorkspacePath: vi.fn(),
  };
  const rendered = renderHook(() => useSetApplyHarness(setters, snapshotSources));
  return { ...rendered, setters };
}

describe("repository set apply with a last-used contents snapshot", () => {
  it("keeps the applied rows when the workspace snapshot is empty", () => {
    const { result } = renderHarness([]);

    // Opening the dialog seeds the empty snapshot; the draft starts empty.
    expect(result.current.repositories).toEqual([]);

    act(() => result.current.addRepository());
    expect(result.current.repositories).toHaveLength(1);

    act(() => result.current.onApply?.(repositorySet));

    expect(result.current.repositories.map((row) => row.repositoryId)).toEqual([
      "repo-1",
      "repo-2",
    ]);
  });

  it("does not replace applied rows with a stale snapshot", () => {
    const { result } = renderHarness([
      { kind: "repository", repository_id: "repo-9", checkout_branch: "main" },
    ]);

    // The saved contents seed one row on open.
    expect(result.current.repositories).toHaveLength(1);

    act(() => result.current.addRepository());
    act(() => result.current.onApply?.(repositorySet));

    expect(result.current.repositories.map((row) => row.repositoryId)).toEqual([
      "repo-9",
      "repo-1",
      "repo-2",
    ]);
  });
});
