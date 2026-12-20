import { describe, expect, it } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";

import { createWorkspaceSlice } from "@/lib/state/slices/workspace/workspace-slice";
import type { WorkspaceSlice } from "@/lib/state/slices/workspace/types";
import type { Repository } from "@/lib/types/http";
import { registerRepositoriesHandlers } from "./repositories";

function makeStore() {
  return create<WorkspaceSlice>()(
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    immer((...a) => ({ ...(createWorkspaceSlice as any)(...a) })),
  );
}

function repository(overrides: Partial<Repository> = {}): Repository {
  return {
    id: "repo-1",
    workspace_id: "ws-1",
    name: "api",
    source_type: "local",
    local_path: "/src/api",
    provider: "",
    provider_repo_id: "",
    provider_owner: "",
    provider_name: "",
    default_branch: "main",
    scripts: [],
    worktree_branch_prefix: "",
    pull_before_worktree: false,
    setup_script: "",
    cleanup_script: "",
    dev_script: "",
    copy_files: "",
    secret_bindings: [{ key: "OLD", secret_id: "s-old" }],
    created_at: "",
    updated_at: "",
    ...overrides,
  } as Repository;
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function updated(store: any, payload: Record<string, unknown>) {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const handlers = registerRepositoriesHandlers(store) as Record<string, (m: any) => void>;
  handlers["repository.updated"]({ payload });
}

describe("repository.updated handler", () => {
  it("replaces bindings and keeps fields the event omits", () => {
    const store = makeStore();
    store.getState().setRepositories("ws-1", [repository()]);

    updated(store, {
      id: "repo-1",
      workspace_id: "ws-1",
      name: "api",
      secret_bindings: [{ key: "NEW", secret_id: "s-new" }],
    });

    const [stored] = store.getState().repositories.itemsByWorkspaceId["ws-1"];
    expect(stored.secret_bindings).toEqual([{ key: "NEW", secret_id: "s-new" }]);
    expect(stored.scripts).toEqual([]);
  });

  it("ignores repositories that are not loaded", () => {
    const store = makeStore();
    updated(store, { id: "repo-1", workspace_id: "ws-1", secret_bindings: [] });
    expect(store.getState().repositories.itemsByWorkspaceId["ws-1"]).toBeUndefined();
  });
});
