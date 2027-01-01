import { describe, expect, it } from "vitest";
import {
  isRepositoryAlreadySelected,
  localChoiceToSource,
  pastedRemoteToSource,
  remoteRepositoryToSource,
} from "./workspace-source-picker-mapping";
import {
  addWorkspaceSourceRow,
  buildWorkspaceSourcesPayload,
} from "@/components/workspace-source-picker/workspace-source-state";

function rowFrom({ sourceType, patch }: ReturnType<typeof localChoiceToSource>) {
  return addWorkspaceSourceRow([], sourceType, "worktree", patch);
}

describe("workspace source picker mapping", () => {
  it("maps a saved repository choice to a saved_repository payload", () => {
    const rows = rowFrom(localChoiceToSource({ repositoryId: "repo-1", defaultBranch: "main" }));
    expect(buildWorkspaceSourcesPayload(rows).sources).toEqual([
      { kind: "repository", repository_id: "repo-1", base_branch: "main" },
    ]);
  });

  it("maps a bare path to a local_repository row and keeps clone-source branches", () => {
    const branches = [{ name: "release", type: "remote" as const }];
    const [row] = rowFrom(
      localChoiceToSource({
        localPath: "/work/app/",
        defaultBranch: "release",
        checkoutSource: "remote_origin",
        remoteBranches: branches,
      }),
    );
    expect(row.sourceType).toBe("local_repository");
    expect(row.remoteBranches).toBe(branches);
    expect(buildWorkspaceSourcesPayload([row]).sources).toEqual([
      { kind: "repository", local_path: "/work/app", base_branch: "release" },
    ]);
  });

  it("maps provider and pasted remotes to remote_repository payloads", () => {
    const [picked] = rowFrom(
      remoteRepositoryToSource({
        provider: "github",
        id: "42",
        owner: "acme",
        name: "tools",
        fullName: "acme/tools",
        url: "https://github.com/acme/tools",
        defaultBranch: "trunk",
        private: false,
      }),
    );
    expect(buildWorkspaceSourcesPayload([picked]).sources).toEqual([
      {
        kind: "repository",
        remote_url: "https://github.com/acme/tools",
        provider: "github",
        provider_repo_id: "42",
        provider_owner: "acme",
        provider_name: "tools",
        base_branch: "trunk",
      },
    ]);
    const [pasted] = rowFrom(pastedRemoteToSource("https://git.example.com/a/b"));
    expect(pasted).toMatchObject({ remoteUrl: "https://git.example.com/a/b", baseBranch: "" });
  });

  it("detects duplicates by repository regardless of branch or URL spelling", () => {
    const rows = [
      ...rowFrom(localChoiceToSource({ repositoryId: "repo-1", defaultBranch: "main" })),
      ...rowFrom(localChoiceToSource({ localPath: "/work/app", defaultBranch: "main" })),
      ...rowFrom(pastedRemoteToSource("https://github.com/acme/tools.git")),
    ];
    expect(isRepositoryAlreadySelected(rows, { repositoryId: "repo-1" })).toBe(true);
    expect(isRepositoryAlreadySelected(rows, { localPath: "/work/app/" })).toBe(true);
    expect(isRepositoryAlreadySelected(rows, { remoteUrl: "https://github.com/acme/tools" })).toBe(
      true,
    );
    expect(isRepositoryAlreadySelected(rows, { repositoryId: "repo-2" })).toBe(false);
  });
});
