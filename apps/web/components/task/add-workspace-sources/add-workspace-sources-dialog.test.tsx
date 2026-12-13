import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useEffect, useRef, useState } from "react";
import { AddWorkspaceSourcesDialog } from "./add-workspace-sources-dialog";
import { StateProvider, useAppStore, useAppStoreApi } from "@/components/state-provider";
import { sessionId as toSessionId, taskId as toTaskId } from "@/lib/types/http";
import type { Repository } from "@/lib/types/http";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { repositoryDiscoveryCoordinator } from "@/hooks/domains/workspace/use-repository-discovery";

let isMobile = false;
const ADD_SOURCES_LABEL = "Add sources";
const ADD_REPOSITORY_LABEL = "Add repository";
const LOCAL_OPTION_TEST_ID = "task-repository-local-option";
const SOURCE_ROW_TEST_ID = "workspace-source-row";
const REPO_CHIP_TRIGGER_TEST_ID = "repo-chip-trigger";
const ADD_WORKSPACE_SOURCES_SUBMIT_TEST_ID = "add-workspace-sources-submit";
const TEST_TIMESTAMP = "2026-01-01T00:00:00Z";
const DISCOVERY_CONTROLS_TEST_ID = "repository-discovery-controls";
const SURFACE_CASES = [
  ["desktop", false, "add-workspace-sources-dialog"],
  ["mobile", true, "add-workspace-sources-drawer"],
] as const;
const {
  attachTaskWorkspaceSources,
  discoverRepositoriesAction,
  getRepositoryDiscoveryAction,
  previewTaskWorkspaceSources,
  refreshRepositoryDiscoveryAction,
  addDesktopDiscoveryRootAction,
  refreshRepositories,
  savedRepositories,
} = vi.hoisted(() => {
  const discover = vi.fn().mockResolvedValue({ repositories: [], desktop_runtime: true });
  return {
    attachTaskWorkspaceSources: vi.fn(),
    discoverRepositoriesAction: discover,
    getRepositoryDiscoveryAction: discover,
    previewTaskWorkspaceSources: vi.fn().mockResolvedValue(null),
    refreshRepositoryDiscoveryAction: discover,
    addDesktopDiscoveryRootAction: vi.fn().mockResolvedValue({}),
    refreshRepositories: vi.fn().mockResolvedValue(undefined),
    savedRepositories: [] as Repository[],
  };
});

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: vi.fn() }),
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile, isFinePointer: !isMobile }),
}));
vi.mock("@/hooks/domains/workspace/use-repository-branches", () => ({
  useBranches: () => ({
    branches: [{ name: "main", type: "local" }],
    isLoaded: true,
    isLoading: false,
  }),
}));
vi.mock("@/hooks/domains/workspace/use-repositories", () => ({
  useRepositories: () => ({
    repositories: savedRepositories,
    isLoading: false,
    refresh: refreshRepositories,
  }),
}));
vi.mock("@/hooks/domains/integrations/use-remote-repositories", () => ({
  useRemoteRepositories: () => ({
    repos: [],
    availableProviders: [],
    providerCatalog: [],
    loading: false,
    error: null,
    sourceErrors: [],
    unavailable: false,
    search: vi.fn(),
    refresh: vi.fn(),
    matchesURL: (url: string) => url.startsWith("https://git.example.com/"),
  }),
}));
vi.mock("@/hooks/domains/github/use-branches-by-url", () => ({
  useBranchesByURL: () => ({
    ensure: vi.fn(),
    branches: () => [{ name: "main", type: "remote" }],
    loading: () => false,
    error: () => undefined,
  }),
}));
vi.mock("@/hooks/domains/github/use-pr-info-by-url", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  usePRInfoByURL: () => ({
    ensure: vi.fn(),
    settled: () => true,
    info: () => undefined,
    error: () => undefined,
  }),
}));
vi.mock("@/components/folder-picker", () => ({
  FolderPicker: ({ onChange }: { onChange: (path: string) => void }) => (
    <button type="button" onClick={() => onChange("/sources/docs")}>
      Choose local folder
    </button>
  ),
}));
vi.mock("@/components/repository-discovery-controls", () => ({
  RepositoryDiscoveryControls: ({ enabled }: { enabled?: boolean }) =>
    enabled !== false ? <div data-testid="repository-discovery-controls" /> : null,
}));
vi.mock("@/lib/api/domains/kanban-api", () => ({
  attachTaskWorkspaceSources,
  previewTaskWorkspaceSources,
}));
vi.mock("@/app/actions/workspaces", () => ({
  discoverRepositoriesAction,
  getRepositoryDiscoveryAction,
  refreshRepositoryDiscoveryAction,
  addDesktopDiscoveryRootAction,
}));

async function finishClose(surface: HTMLElement, isDrawer: boolean) {
  await waitFor(() => expect(surface.getAttribute("data-state")).not.toBe("open"));
  if (isDrawer) fireEvent.animationEnd(surface);
  await waitFor(() => expect(surface.isConnected).toBe(false));
}

function openRepositoryPicker() {
  fireEvent.click(screen.getByTestId("add-repository"));
}

async function chooseLocalRepository(name: RegExp | string) {
  openRepositoryPicker();
  const options = await screen.findAllByTestId(LOCAL_OPTION_TEST_ID);
  const option = options.find((item) => new RegExp(name).test(item.textContent ?? ""));
  if (!option) throw new Error(`No local repository option matches ${name}`);
  const pickerDrawer = option.closest<HTMLElement>('[data-slot="drawer-content"]');
  fireEvent.click(option);
  if (pickerDrawer) await finishClose(pickerDrawer, true);
}

function pasteRemoteRepository(url: string) {
  openRepositoryPicker();
  const input = screen.getByTestId("task-repository-picker-input");
  fireEvent.change(input, { target: { value: url } });
  fireEvent.keyDown(input, { key: "Enter" });
}

function savedRepository(): Repository {
  return {
    id: "repo-1" as Repository["id"],
    workspace_id: "workspace-1" as Repository["workspace_id"],
    name: "payments",
    source_type: "local",
    local_path: "/projects/payments",
    provider: "",
    provider_repo_id: "",
    provider_owner: "",
    provider_name: "",
    default_branch: "main",
    worktree_branch_prefix: "task",
    pull_before_worktree: false,
    setup_script: "",
    cleanup_script: "",
    dev_script: "",
    copy_files: "",
    created_at: TEST_TIMESTAMP,
    updated_at: TEST_TIMESTAMP,
  };
}

function Harness(props: { makeTurnActive?: boolean; executorType?: string | null }) {
  const makeTurnActive = props.makeTurnActive ?? false;
  const executorType = Object.hasOwn(props, "executorType") ? props.executorType : "worktree";
  return (
    <StateProvider>
      <HarnessContent makeTurnActive={makeTurnActive} executorType={executorType} />
    </StateProvider>
  );
}

function HarnessContent({
  makeTurnActive,
  executorType,
}: {
  makeTurnActive: boolean;
  executorType: string | null | undefined;
}) {
  const [open, setOpen] = useState(false);
  const [opener, setOpener] = useState<HTMLElement | null>(null);
  const store = useAppStoreApi();
  const isBusy = useAppStore((state) => Boolean(state.turns.activeBySession["session-1"]));
  const activated = useRef(false);
  useEffect(() => {
    if (!open || !makeTurnActive || activated.current) return;
    activated.current = true;
    store.getState().addTurn({
      id: "turn-stale",
      session_id: toSessionId("session-1"),
      task_id: toTaskId("task-1"),
      started_at: "2026-07-23T00:00:00Z",
      created_at: "2026-07-23T00:00:00Z",
      updated_at: "2026-07-23T00:00:00Z",
    });
    store.getState().setActiveTurn("session-1", "turn-stale");
  }, [makeTurnActive, open, store]);
  return (
    <>
      <button
        type="button"
        disabled={isBusy}
        onClick={(event) => {
          setOpener(event.currentTarget);
          setOpen(true);
        }}
      >
        {ADD_SOURCES_LABEL}
      </button>
      <AddWorkspaceSourcesDialog
        open={open}
        onOpenChange={setOpen}
        taskId="task-1"
        executorType={executorType}
        workspaceId="workspace-1"
        opener={opener}
      />
    </>
  );
}

afterEach(() => {
  cleanup();
  repositoryDiscoveryCoordinator.dispose();
  isMobile = false;
  attachTaskWorkspaceSources.mockReset();
  previewTaskWorkspaceSources.mockReset().mockResolvedValue(null);
  discoverRepositoriesAction.mockClear();
  refreshRepositories.mockClear();
  savedRepositories.length = 0;
});

describe("AddWorkspaceSourcesDialog consequences", () => {
  it.each(SURFACE_CASES)(
    "does not warn before selecting expansion on %s",
    async (_, mobile, surfaceTestId) => {
      isMobile = mobile;
      render(<Harness />);
      fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
      await screen.findByTestId(surfaceTestId);
      expect(screen.queryByTestId("workspace-change-consequences")).toBeNull();
      expect(screen.getByTestId("workspace-source-continuity")).toBeTruthy();
    },
  );
  it.each(["ssh", "k8s", "local"])(
    "does not warn for unchanged %s workspaces",
    async (executorType) => {
      render(<Harness executorType={executorType} />);
      fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
      await screen.findByTestId("workspace-source-continuity");
      expect(screen.queryByTestId("workspace-change-consequences")).toBeNull();
    },
  );
});

describe("AddWorkspaceSourcesDialog repository discovery", () => {
  it("mounts discovery controls only inside a saved repository selector", async () => {
    render(
      <TooltipProvider>
        <Harness />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
    expect(screen.queryByTestId(DISCOVERY_CONTROLS_TEST_ID)).toBeNull();
    savedRepositories.push(savedRepository());
    await chooseLocalRepository(/payments/);
    fireEvent.click(screen.getByTestId(REPO_CHIP_TRIGGER_TEST_ID));
    expect(screen.getByTestId("repository-discovery-settings-button")).toBeTruthy();
    expect(screen.queryByTestId(DISCOVERY_CONTROLS_TEST_ID)).toBeNull();

    fireEvent.click(screen.getByTestId("repository-discovery-settings-button"));
    expect(await screen.findByTestId(DISCOVERY_CONTROLS_TEST_ID)).toBeTruthy();
  });
});

describe("AddWorkspaceSourcesDialog repository selection", () => {
  it("opens repository discovery settings without any selected row", async () => {
    render(
      <TooltipProvider>
        <Harness />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));

    fireEvent.click(await screen.findByTestId("workspace-source-discovery-settings"));

    expect(await screen.findByTestId(DISCOVERY_CONTROLS_TEST_ID)).toBeTruthy();
  });

  it("offers one Add repository control instead of a source-kind menu", () => {
    render(<Harness />);
    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
    expect(screen.getAllByRole("button", { name: ADD_REPOSITORY_LABEL })).toHaveLength(1);
    fireEvent.click(screen.getByTestId("add-repository"));
    expect(screen.queryByRole("menuitem")).toBeNull();
    expect(screen.getByTestId("task-repository-source-local")).toBeTruthy();
  });

  it("maps a saved repository to a row with its default branch and ignores duplicates", async () => {
    savedRepositories.push(savedRepository());
    render(
      <TooltipProvider>
        <Harness />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));

    await chooseLocalRepository(/payments/);
    expect(screen.getAllByTestId(SOURCE_ROW_TEST_ID)).toHaveLength(1);
    expect(screen.getByTestId("repo-chip").getAttribute("data-repository-id")).toBe("repo-1");
    expect(screen.getByTestId("repo-chip").textContent).toContain("main");

    openRepositoryPicker();
    const option = (await screen.findAllByTestId(LOCAL_OPTION_TEST_ID))[0];
    expect(option.querySelector('[aria-label="Already added"]')).toBeTruthy();
    fireEvent.click(option);
    expect(screen.getAllByTestId(SOURCE_ROW_TEST_ID)).toHaveLength(1);
  });

  it("maps a discovered path to a local repository row", async () => {
    discoverRepositoriesAction.mockResolvedValue({
      repositories: [
        { path: "/projects/discovered-project", name: "discovered-project", default_branch: "dev" },
      ],
    });
    render(
      <TooltipProvider>
        <Harness />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
    await waitFor(() => expect(discoverRepositoriesAction).toHaveBeenCalled());

    await chooseLocalRepository(/discovered-project/);

    const chip = await screen.findByTestId("repo-chip");
    expect(chip.getAttribute("data-repository-id")).toBe("/projects/discovered-project");
    expect(chip.textContent).toContain("dev");
  });

  it("adds a pasted remote URL as a remote repository row and ignores a repeat", async () => {
    render(
      <TooltipProvider>
        <Harness />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));

    pasteRemoteRepository("https://git.example.com/acme/tools.git");
    const chip = await screen.findByTestId("remote-repo-chip");
    expect(chip.getAttribute("data-remote-url")).toBe("https://git.example.com/acme/tools.git");

    pasteRemoteRepository("https://git.example.com/acme/tools");
    expect(screen.getAllByTestId("remote-repo-chip")).toHaveLength(1);
  });

  it("removes a repository row from its chip", async () => {
    savedRepositories.push(savedRepository());
    render(
      <TooltipProvider>
        <Harness />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
    await chooseLocalRepository(/payments/);

    fireEvent.click(screen.getByTestId("remove-repo-chip"));
    expect(screen.queryByTestId(SOURCE_ROW_TEST_ID)).toBeNull();
  });
});

describe("AddWorkspaceSourcesDialog", () => {
  it("validates mixed folder and remote rows without tabs", async () => {
    isMobile = true;
    render(
      <TooltipProvider>
        <Harness />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
    expect(screen.queryByTestId("source-mode-local")).toBeNull();
    expect(screen.queryByTestId("source-mode-remote")).toBeNull();
    const submit = screen.getByTestId(ADD_WORKSPACE_SOURCES_SUBMIT_TEST_ID);
    expect((submit as HTMLButtonElement).disabled).toBe(true);

    fireEvent.click(screen.getByRole("button", { name: "Add folder" }));
    expect((submit as HTMLButtonElement).disabled).toBe(false);
    expect(screen.getByText("Folder")).toBeTruthy();
    expect(screen.queryByText("Choose a folder.")).toBeNull();

    fireEvent.click(submit);

    const form = screen.getByTestId("add-workspace-sources-form");
    expect(form.querySelectorAll('[role="alert"]')).toHaveLength(1);
  });

  it.each([null, undefined])(
    "shows Add folder disabled with a touch-visible reason while the executor is unresolved (%s)",
    async (executorType) => {
      render(<Harness executorType={executorType} />);

      fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
      const addFolder = screen.getByRole("button", { name: /Add folder/ }) as HTMLButtonElement;
      expect(addFolder.disabled).toBe(true);
      const hint = screen.getByText("Waiting to confirm this task's executor supports folders");
      expect(hint.className).toContain("text-xs");
    },
  );

  it("keeps Add folder absent once the executor is known not to support folders", async () => {
    render(<Harness executorType="local_docker" />);

    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
    expect(screen.queryByRole("button", { name: /Add folder/ })).toBeNull();
  });
});

describe("AddWorkspaceSourcesDialog focus restoration", () => {
  it.each(SURFACE_CASES)(
    "returns focus to the external %s opener after Cancel",
    async (_, mobile, surfaceTestId) => {
      isMobile = mobile;
      render(<Harness />);

      const opener = screen.getByRole("button", { name: ADD_SOURCES_LABEL });
      fireEvent.click(opener);
      const surface = await screen.findByTestId(surfaceTestId);
      fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

      await finishClose(surface, mobile);
      expect(attachTaskWorkspaceSources).not.toHaveBeenCalled();
      await waitFor(() => expect(document.activeElement).toBe(opener));
    },
  );

  it.each(SURFACE_CASES)(
    "reconciles adopted stale work before returning focus to the enabled %s opener",
    async (_, mobile, surfaceTestId) => {
      isMobile = mobile;
      attachTaskWorkspaceSources.mockResolvedValueOnce({
        task_id: "task-1",
        repositories: [],
        workspace_folders: [],
        workspace_path: "/workspace/task-1",
        adopted_session_ids: ["session-1"],
        session_ids: [],
      });
      render(<Harness makeTurnActive />);

      const opener = screen.getByRole("button", {
        name: ADD_SOURCES_LABEL,
      }) as HTMLButtonElement;
      fireEvent.click(opener);
      const surface = await screen.findByTestId(surfaceTestId);
      await waitFor(() => expect(opener.disabled).toBe(true));
      fireEvent.click(screen.getByRole("button", { name: "Add folder" }));
      previewTaskWorkspaceSources.mockResolvedValue({
        revision: "revision-1",
        workspace_path: "/workspace/task-1",
        sources: [],
        supported_placements: [{ placement: "current_root", enabled: true }],
      });
      fireEvent.click(screen.getByRole("button", { name: "Choose local folder" }));
      fireEvent.click(screen.getByRole("radio", { name: /Inside the current/ }));
      await waitFor(() =>
        expect(
          (screen.getByTestId(ADD_WORKSPACE_SOURCES_SUBMIT_TEST_ID) as HTMLButtonElement).disabled,
        ).toBe(false),
      );
      fireEvent.click(screen.getByTestId(ADD_WORKSPACE_SOURCES_SUBMIT_TEST_ID));

      await waitFor(() => expect(opener.disabled).toBe(false));
      await waitFor(() => expect(surface.getAttribute("data-state")).not.toBe("open"));
      await finishClose(surface, mobile);
      expect(screen.queryByTestId(surfaceTestId)).toBeNull();
      await waitFor(() => expect(document.activeElement).toBe(opener));
      expect(attachTaskWorkspaceSources).toHaveBeenCalledOnce();
    },
  );
});

describe("AddWorkspaceSourcesDialog saved repository picker", () => {
  it("reuses discovered repository, refresh, and create controls from task creation", async () => {
    discoverRepositoriesAction.mockResolvedValueOnce({
      repositories: [
        {
          path: "/projects/discovered-project",
          name: "discovered-project",
          default_branch: "main",
        },
      ],
    });
    render(
      <TooltipProvider>
        <Harness />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
    await waitFor(() => expect(discoverRepositoriesAction).toHaveBeenCalledWith("workspace-1"));
    openRepositoryPicker();

    expect(await screen.findByText("discovered-project")).toBeTruthy();
    expect(await screen.findByTestId("create-local-repository-button")).toBeTruthy();
    fireEvent.click(screen.getByTestId("task-repository-picker-refresh"));
    await waitFor(() => expect(refreshRepositories).toHaveBeenCalledOnce());
  });

  it.each(SURFACE_CASES)(
    "shows the required placement choice on %s",
    async (_, mobile, surfaceTestId) => {
      isMobile = mobile;
      savedRepositories.push(savedRepository());
      render(
        <TooltipProvider>
          <Harness />
        </TooltipProvider>,
      );

      fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
      await screen.findByTestId(surfaceTestId);
      await chooseLocalRepository(/payments/);

      expect(screen.getByTestId("workspace-source-placement")).toBeTruthy();
      expect((await screen.findByRole("alert")).textContent).toContain(
        "Choose where to add the sources.",
      );
      expect(
        (screen.getByTestId(ADD_WORKSPACE_SOURCES_SUBMIT_TEST_ID) as HTMLButtonElement).disabled,
      ).toBe(true);
    },
  );
});

describe("AddWorkspaceSourcesDialog placement validation", () => {
  it("keeps submit disabled when the selected placement becomes unsupported", async () => {
    savedRepositories.push(savedRepository());
    previewTaskWorkspaceSources.mockImplementation((_taskId, payload) =>
      Promise.resolve({
        task_id: "task-1",
        revision: "revision-1",
        workspace_path: "/workspace/task-1",
        placement: payload.repository_placement ?? "",
        sources: [
          {
            repository_id: "repo-1",
            repository_name: "payments",
            workspace_relative_path: "payments",
          },
        ],
        supported_placements: [
          {
            placement: "kandev_directory",
            enabled: payload.repository_placement !== "kandev_directory",
            reason: "destination is occupied",
          },
          { placement: "current_root", enabled: true },
          { placement: "expand_root", enabled: false, reason: "recovery is required" },
        ],
      }),
    );

    render(
      <TooltipProvider>
        <Harness />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: ADD_SOURCES_LABEL }));
    await chooseLocalRepository(/payments/);
    await waitFor(() => expect(previewTaskWorkspaceSources).toHaveBeenCalledOnce());

    fireEvent.click((await screen.findAllByRole("radio"))[0]);
    await waitFor(() => expect(previewTaskWorkspaceSources).toHaveBeenCalledTimes(2));
    await waitFor(() => {
      expect(
        (screen.getByTestId(ADD_WORKSPACE_SOURCES_SUBMIT_TEST_ID) as HTMLButtonElement).disabled,
      ).toBe(true);
    });
  });
});
