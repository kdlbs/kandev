import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { useCallback, useState } from "react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import {
  buildWorkspaceSourcesPayload,
  getWorkspaceSourceValidation,
  updateWorkspaceSourceRow,
  type WorkspaceSourceRow,
} from "@/components/workspace-source-picker/workspace-source-state";
import { getWorkspaceSourceCapabilities } from "@/components/workspace-source-picker/executor-capabilities";
import { pluginRegistry } from "@/lib/plugins/registry";
import { SourceForm } from "./workspace-source-form";

const gitlab = vi.hoisted(() => ({
  host: "https://gitlab.example.test:8443",
  url: "https://gitlab.example.test:8443/group/subgroup/project",
}));
const PLUGIN_ID = "declining-gitlab-source-plugin";

vi.mock("@/hooks/domains/integrations/use-remote-repositories", () => ({
  useRemoteRepositories: () => ({
    repos: [],
    availableProviders: [],
    loading: false,
    unavailable: false,
    error: null,
    search: () => undefined,
    gitlabHost: gitlab.host,
    matchesURL: (url: string) => url.startsWith(gitlab.host),
  }),
}));
vi.mock("@/hooks/domains/github/use-branches-by-url", () => ({
  useBranchesByURL: () => ({
    branches: () => [{ name: "develop", type: "remote" }],
    loading: () => false,
    error: () => undefined,
    ensure: () => undefined,
    clear: () => undefined,
  }),
}));

function Harness({ initialRows }: { initialRows: WorkspaceSourceRow[] }) {
  const [rows, setRows] = useState(initialRows);
  const onUpdate = useCallback((key: string, patch: Partial<WorkspaceSourceRow>) => {
    setRows((current) => updateWorkspaceSourceRow(current, key, patch));
  }, []);
  return (
    <>
      <SourceForm
        rows={rows}
        repositories={[]}
        discoveredRepositories={[]}
        workspaceId="workspace-1"
        repositoriesRefreshing={false}
        onRefreshRepositories={() => undefined}
        errors={getWorkspaceSourceValidation(rows)}
        capabilities={getWorkspaceSourceCapabilities("worktree")}
        onAdd={() => undefined}
        onRemove={() => undefined}
        onUpdate={onUpdate}
        onRepositoryPlacementChange={() => undefined}
        isMobile={false}
      />
      <output data-testid="source-rows">{JSON.stringify(rows)}</output>
      <output data-testid="source-payload">
        {JSON.stringify(buildWorkspaceSourcesPayload(rows))}
      </output>
    </>
  );
}

function renderedRows(): WorkspaceSourceRow[] {
  return JSON.parse(screen.getByTestId("source-rows").textContent ?? "[]") as WorkspaceSourceRow[];
}

beforeEach(() => {
  pluginRegistry.forPlugin(PLUGIN_ID).registerRepositoryProvider({
    id: "declining",
    label: "Declining",
    listRepositories: async () => [],
    matchesURL: (url) => url.startsWith(gitlab.host),
    inspectURL: async () => null,
    listBranches: async () => [],
  });
});

afterEach(() => {
  cleanup();
  pluginRegistry.unregisterPlugin(PLUGIN_ID);
});

describe("SourceForm configured GitLab fallback", () => {
  it("applies the configured origin after a declining plugin and keeps the selected branch", async () => {
    render(
      <StateProvider>
        <TooltipProvider>
          <Harness
            initialRows={[
              {
                key: "remote-1",
                kind: "repository",
                sourceType: "remote_repository",
                remoteUrl: gitlab.url,
                baseBranch: "",
              },
            ]}
          />
        </TooltipProvider>
      </StateProvider>,
    );

    await waitFor(() => {
      expect(renderedRows()[0]).toMatchObject({
        provider: "gitlab",
        providerOwner: "group/subgroup",
        providerName: "project",
        baseBranch: "develop",
      });
    });

    expect(getWorkspaceSourceValidation(renderedRows())).toEqual({});
    expect(screen.queryByRole("alert")).toBeNull();
    expect(JSON.parse(screen.getByTestId("source-payload").textContent ?? "{}")).toEqual({
      sources: [
        {
          kind: "repository",
          remote_url: gitlab.url,
          provider: "gitlab",
          provider_owner: "group/subgroup",
          provider_name: "project",
          base_branch: "develop",
        },
      ],
    });
  });
});
