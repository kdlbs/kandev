import { renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { DialogFormState, TaskWorkspaceSelection } from "./task-create-dialog-types";
import type { RemoteRepository } from "@/hooks/domains/integrations/use-remote-repositories";
import { useMixedRepositoryActions } from "./task-create-dialog-mixed-repository-actions";

const remoteRepository: RemoteRepository = {
  provider: "github",
  id: "acme/app",
  owner: "acme",
  name: "app",
  fullName: "acme/app",
  url: "https://github.com/acme/app",
  defaultBranch: "main",
  private: false,
};

function setup(selections: TaskWorkspaceSelection[]) {
  const appendRepositorySelection = vi.fn(() => "new-key");
  const fs = {
    repositorySelections: selections,
    repositories: [],
    remoteRepos: [],
    appendRepositorySelection,
    setNoRepository: vi.fn(),
  } as unknown as DialogFormState;
  const { result } = renderHook(() =>
    useMixedRepositoryActions({
      fs,
      accessible: { gitlabHost: "https://git.example.test:8443" },
      selectionCount: selections.length,
      isLocalExecutor: true,
    }),
  );
  return { actions: result.current, appendRepositorySelection };
}

describe("mixed repository add guards", () => {
  const local: TaskWorkspaceSelection = {
    kind: "local",
    key: "a",
    repositoryId: "repo-1",
    localPath: "/work/alpha/",
    branch: "",
  };

  it("ignores a local repository that is already selected by id or normalized path", () => {
    const { actions, appendRepositorySelection } = setup([local]);
    actions.addLocal({ repositoryId: "repo-1" });
    actions.addLocal({ localPath: "/work/alpha" });
    expect(appendRepositorySelection).not.toHaveBeenCalled();
    actions.addLocal({ repositoryId: "repo-2", localPath: "/work/beta" });
    expect(appendRepositorySelection).toHaveBeenCalledTimes(1);
  });

  it("ignores remote repositories and pasted URLs that are already selected", () => {
    const { actions, appendRepositorySelection } = setup([
      {
        kind: "remote",
        key: "r",
        url: "https://github.com/acme/app",
        branch: "main",
        provider: "github",
        providerRepoId: "acme/app",
      } as TaskWorkspaceSelection,
    ]);
    actions.addRemote(remoteRepository);
    actions.addPastedRemote("https://github.com/Acme/app.git");
    expect(appendRepositorySelection).not.toHaveBeenCalled();
    actions.addPastedRemote("https://github.com/acme/other");
    expect(appendRepositorySelection).toHaveBeenCalledTimes(1);
  });

  it("keeps configured GitLab identity when adding a URL beside a local repository", () => {
    const { actions, appendRepositorySelection } = setup([local]);
    const url = "https://git.example.test:8443/group/subgroup/project.git";
    actions.addPastedRemote(url);
    expect(appendRepositorySelection).toHaveBeenCalledWith(
      expect.objectContaining({
        kind: "remote",
        url,
        source: "paste",
        provider: "gitlab",
        providerHost: "https://git.example.test:8443",
        providerOwner: "group/subgroup",
        providerName: "project",
      }),
    );
  });
});
