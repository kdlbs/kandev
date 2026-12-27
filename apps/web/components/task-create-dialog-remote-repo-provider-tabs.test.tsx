import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type {
  RemoteRepository,
  RemoteRepositoryProvider,
  UseRemoteRepositoriesResult,
} from "@/hooks/domains/integrations/use-remote-repositories";
import { RemoteRepoChip } from "./task-create-dialog-remote-repo-chip";
import { RemoteRepositoryProviderIcon } from "./task-create-dialog-remote-repo-provider-tabs";
import { pluginRegistry } from "@/lib/plugins/registry";

const GITLAB_REPO_NAME = "acme/worker";

const GITHUB_REPO: RemoteRepository = {
  provider: "github",
  id: "acme/site",
  owner: "acme",
  name: "site",
  fullName: "acme/site",
  url: "https://github.com/acme/site",
  defaultBranch: "main",
  private: false,
};

const GITLAB_REPO: RemoteRepository = {
  provider: "gitlab",
  id: "gitlab-worker",
  owner: "acme",
  name: "worker",
  fullName: GITLAB_REPO_NAME,
  url: "https://gitlab.com/acme/worker",
  defaultBranch: "main",
  private: false,
};

const BITBUCKET_REPO: RemoteRepository = {
  provider: "bitbucket",
  id: "web-42",
  owner: "PLATFORM",
  name: "web",
  fullName: "PLATFORM/web",
  url: "https://bitbucket.example.test/bitbucket/scm/PLATFORM/web.git",
  defaultBranch: "main",
  private: true,
};

function PluginProviderIcon({ className }: { className?: string }) {
  return <svg className={className} data-testid="plugin-provider-icon" />;
}

afterEach(() => {
  cleanup();
  pluginRegistry.unregisterPlugin("bitbucket-plugin");
  pluginRegistry.unregisterPlugin("azure-devops-plugin");
});

function accessibleRepos(
  repos: RemoteRepository[],
  availableProviders: RemoteRepositoryProvider[],
): UseRemoteRepositoriesResult {
  return {
    repos,
    availableProviders,
    loading: false,
    unavailable: false,
    error: null,
    search: () => undefined,
  };
}

function renderPicker(accessible: UseRemoteRepositoriesResult) {
  render(
    <TooltipProvider>
      <RemoteRepoChip
        row={{ key: "remote-0", url: "", branch: "", source: "paste" }}
        branches={[]}
        branchesLoading={false}
        accessibleRepos={accessible}
        onURLChange={vi.fn()}
        onBranchChange={() => undefined}
        onRemove={() => undefined}
      />
    </TooltipProvider>,
  );
  fireEvent.click(screen.getByTestId("remote-repo-chip-trigger"));
}

function activateProvider(name: string) {
  fireEvent.mouseDown(screen.getByRole("tab", { name }), { button: 0, ctrlKey: false });
}

describe("RemoteRepoChip provider tabs", () => {
  it("uses a registered provider icon in native repository surfaces", () => {
    pluginRegistry.forPlugin("bitbucket-plugin").registerRepositoryProvider({
      id: "bitbucket",
      label: "Bitbucket",
      icon: PluginProviderIcon,
      listRepositories: async () => [],
      matchesURL: () => false,
      listBranches: async () => [],
      inspectURL: async () => null,
    });

    render(<RemoteRepositoryProviderIcon provider="bitbucket" />);

    expect(screen.getByTestId("plugin-provider-icon")).not.toBeNull();
  });

  it("renders a registered-provider-style tab without requiring a built-in union member", () => {
    renderPicker(accessibleRepos([GITHUB_REPO, BITBUCKET_REPO], ["github", "bitbucket"]));

    expect(screen.getByRole("tab", { name: "Bitbucket" })).toBeTruthy();
    activateProvider("Bitbucket");
    expect(screen.getByText("PLATFORM/web")).toBeTruthy();
  });

  it("shows bottom tabs and filters repositories when multiple providers are available", () => {
    renderPicker(
      accessibleRepos(
        [GITHUB_REPO, GITLAB_REPO, BITBUCKET_REPO],
        ["github", "gitlab", "bitbucket"],
      ),
    );

    expect(screen.getAllByRole("tab")).toHaveLength(3);
    expect(screen.getByRole("tab", { name: "GitHub" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.getByText("GitHub")).toBeTruthy();
    expect(screen.getByText("GitLab")).toBeTruthy();
    expect(screen.getByTestId("remote-repo-provider-tabs").className).toContain("overflow-hidden");
    expect(screen.getByText("acme/site")).toBeTruthy();
    expect(screen.queryByText(GITLAB_REPO_NAME)).toBeNull();

    activateProvider("GitLab");
    expect(screen.getByText(GITLAB_REPO_NAME)).toBeTruthy();

    activateProvider("Bitbucket");
    expect(screen.queryByText("acme/site")).toBeNull();
    expect(screen.getByText("PLATFORM/web")).toBeTruthy();
  });

  it("compacts tabs to icons only when four providers are available", () => {
    pluginRegistry.forPlugin("bitbucket-plugin").registerRepositoryProvider({
      id: "bitbucket",
      label: "Bitbucket",
      icon: PluginProviderIcon,
      listRepositories: async () => [],
      matchesURL: () => false,
      listBranches: async () => [],
      inspectURL: async () => null,
    });
    pluginRegistry.forPlugin("azure-devops-plugin").registerRepositoryProvider({
      id: "azure_devops",
      label: "Azure DevOps",
      icon: PluginProviderIcon,
      listRepositories: async () => [],
      matchesURL: () => false,
      listBranches: async () => [],
      inspectURL: async () => null,
    });

    renderPicker(accessibleRepos([GITHUB_REPO], ["github", "gitlab", "bitbucket", "azure_devops"]));

    expect(screen.getAllByRole("tab")).toHaveLength(4);
    expect(screen.queryByText("GitHub")).toBeNull();
    expect(screen.queryByText("Azure DevOps")).toBeNull();
    expect(screen.getByRole("tab", { name: "GitHub" })).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Azure DevOps" })).toBeTruthy();
  });

  it("keeps a tab for an available provider that currently has no repositories", () => {
    renderPicker(accessibleRepos([GITHUB_REPO], ["github", "gitlab"]));

    expect(screen.getByText("GitHub")).toBeTruthy();
    expect(screen.getByText("GitLab")).toBeTruthy();
    activateProvider("GitLab");
    expect(screen.getByText("No repositories found.")).toBeTruthy();
  });

  it("does not show provider tabs when only one provider is available", () => {
    renderPicker(accessibleRepos([GITLAB_REPO], ["gitlab"]));

    expect(screen.queryByRole("tab")).toBeNull();
    expect(screen.getByText(GITLAB_REPO_NAME)).toBeTruthy();
  });
});
