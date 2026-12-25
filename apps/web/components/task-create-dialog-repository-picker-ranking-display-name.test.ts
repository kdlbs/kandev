import { expect, it } from "vitest";
import type { RemoteRepository } from "@/hooks/domains/integrations/use-remote-repositories";
import { rankRepositoryPickerChoices } from "./task-create-dialog-repository-picker-ranking";

function remoteRepository(overrides: Partial<RemoteRepository>): RemoteRepository {
  return {
    provider: "github",
    id: "remote-default",
    owner: "acme",
    name: "default",
    fullName: "acme/default",
    url: "https://github.com/acme/default.git",
    providerHost: "https://github.com",
    defaultBranch: "main",
    private: false,
    ...overrides,
  };
}

// @covers AC-TASKS-REPO-PICKER-RANKING-002.1
it("ranks a GitLab display-name match after a path match", () => {
  const choices = rankRepositoryPickerChoices({
    repositories: [],
    discoveredRepositories: [],
    remoteRepositories: [
      remoteRepository({
        id: "display-only",
        provider: "gitlab",
        name: "portal",
        fullName: "acme/portal",
        displayName: "Billing Portal",
      }),
      remoteRepository({ id: "path-match", name: "mybilling", fullName: "acme/mybilling" }),
    ],
    activeSource: "",
    readyProviderIds: ["github", "gitlab"],
    query: "billing",
  });

  const ids = choices.map((choice) => (choice.kind === "remote" ? choice.repository.id : ""));
  expect(ids).toEqual(["path-match", "display-only"]);
});
