import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type {
  PromptRemovalReview,
  PromptSyncController,
} from "@/hooks/domains/settings/use-prompt-sync";
import type { PromptSyncConfig, PromptSyncConflict } from "@/lib/types/prompt-sync";
import { PROMPT_SYNC_RATE_LIMIT_ERROR_CODE } from "@/lib/types/prompt-sync";
import type { SyncProviderEntry } from "@/lib/types/workflow-sync";
import type { PromptConflictReview } from "@/hooks/domains/settings/use-prompt-conflict-review";

const storeState = vi.hoisted(() => ({
  prompts: [] as Array<{ id: string; name: string; source?: string; conflict?: boolean }>,
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      workspaces: { activeId: "ws-1", items: [{ id: "ws-1", name: "Core" }] },
      prompts: { items: storeState.prompts },
    }),
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: true }),
}));

import { PromptSyncSection } from "./prompt-sync-section";

// catalogState.providers drives the mocked catalog read: null keeps the read
// failing so the picker exercises its built-in fallback.
const catalogState = vi.hoisted(() => ({ providers: null as SyncProviderEntry[] | null }));
vi.mock("@/lib/api/domains/prompt-sync-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/domains/prompt-sync-api")>();
  return {
    ...actual,
    getPromptSyncProviders: () =>
      catalogState.providers
        ? Promise.resolve(catalogState.providers)
        : Promise.reject(new Error("catalog unavailable")),
  };
});

const config: PromptSyncConfig = {
  workspace_id: "ws-1",
  provider: "gitlab",
  repo_owner: "",
  repo_name: "",
  project_path: "acme/eng",
  branch: "main",
  path: ".kandev/prompts",
  interval_seconds: 300,
  poll_enabled: true,
  last_ok: true,
  last_synced_at: "2026-11-19T10:00:00Z",
  last_warnings: ['prompt "review" was kept'],
  created_at: "2026-11-19T10:00:00Z",
  updated_at: "2026-11-19T10:00:00Z",
};

const SAVE_TEST_ID = "prompt-sync-save";
const STATUS_TEST_ID = "prompt-sync-status";

function makeController(overrides: Partial<PromptSyncController> = {}): PromptSyncController {
  return {
    config: null,
    form: {
      workspace_id: "ws-1",
      provider: "github",
      github_host: "github.com",
      repo_owner: "",
      repo_name: "",
      project_path: "",
      git_remote: "",
      branch: "main",
      path: ".kandev/prompts",
      interval_seconds: 300,
      poll_enabled: true,
    },
    url: "",
    urlInvalid: false,
    loading: false,
    saving: false,
    syncing: false,
    update: vi.fn(),
    setUrlInput: vi.fn(),
    setProvider: vi.fn(),
    reset: vi.fn(),
    handleSave: vi.fn().mockResolvedValue(true),
    handleDelete: vi.fn().mockResolvedValue(true),
    handleSyncNow: vi.fn().mockResolvedValue(undefined),
    review: makeReview(),
    removal: makeRemoval(),
    startRemoval: vi.fn().mockResolvedValue("confirm"),
    backToFields: vi.fn(),
    ...overrides,
  };
}

const conflict: PromptSyncConflict = {
  name: "principles",
  path: ".kandev/prompts/principles.md",
  local_content: "Mine",
  repository_content: "Repo",
};

function makeReview(conflicts: PromptSyncConflict[] = []): PromptConflictReview {
  return {
    active: conflicts.length > 0,
    conflicts,
    choices: Object.fromEntries(conflicts.map((item) => [item.name, "local" as const])),
    open: vi.fn(),
    setChoice: vi.fn(),
    close: vi.fn(),
  };
}

function makeRemoval(
  conflicts: PromptSyncConflict[] = [],
  repositoryOnly: string[] = [],
): PromptRemovalReview {
  return {
    ...makeReview(conflicts),
    active: conflicts.length > 0 || repositoryOnly.length > 0,
    repositoryOnly,
    setRepositoryOnly: vi.fn(),
    deleteRepositoryOnly: false,
    setDeleteRepositoryOnly: vi.fn(),
  };
}

// The toolbar button owns the open state on the page; the section receives
// it. The harness mirrors that wiring so dialog open/close flows are real.
function renderSection(controller: PromptSyncController, dialogOpen = false) {
  function Harness() {
    const [open, setOpen] = useState(dialogOpen);
    return (
      <PromptSyncSection
        entry={{ sync: controller, dialogOpen: open, setDialogOpen: setOpen, open: vi.fn() }}
      />
    );
  }
  return render(
    <TooltipProvider>
      <Harness />
    </TooltipProvider>,
  );
}

afterEach(() => {
  cleanup();
  catalogState.providers = null;
});

// @covers AC-INTEGRATIONS-PROMPT-SYNC-001.1 AC-INTEGRATIONS-PROMPT-SYNC-001.3 AC-INTEGRATIONS-PROMPT-SYNC-003.7
describe("PromptSyncSection", () => {
  it("renders nothing visible when unconfigured", () => {
    renderSection(makeController());
    expect(screen.queryByTestId(STATUS_TEST_ID)).toBeNull();
    expect(screen.queryByTestId("prompt-sync-dialog")).toBeNull();
  });

  it("opens the setup dialog when unconfigured and requires a repository before saving", () => {
    renderSection(makeController(), true);
    expect(screen.getByTestId("prompt-sync-dialog")).toBeTruthy();
    expect(screen.getByTestId("prompt-sync-workspace-select")).toBeTruthy();
    expect((screen.getByTestId(SAVE_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
    expect(screen.queryByTestId("prompt-sync-remove")).toBeNull();
  });

  // @covers AC-INTEGRATIONS-PROMPT-SYNC-004.3
  it("shows the status card only when configured", () => {
    const view = renderSection(makeController());
    expect(screen.queryByTestId(STATUS_TEST_ID)).toBeNull();
    view.unmount();
    renderSection(makeController({ config }));
    expect(screen.getByTestId("prompt-sync-section")).toBeTruthy();
    expect(screen.getByTestId(STATUS_TEST_ID).getAttribute("data-state")).toBe("ok");
  });

  it("saves a complete form and closes the dialog", async () => {
    const controller = makeController({
      form: { ...makeController().form, repo_owner: "acme", repo_name: "eng" },
    });
    renderSection(controller, true);
    const save = screen.getByTestId(SAVE_TEST_ID) as HTMLButtonElement;
    expect(save.disabled).toBe(false);
    fireEvent.click(save);
    expect(controller.handleSave).toHaveBeenCalled();
    await waitFor(() => expect(screen.queryByTestId("prompt-sync-dialog")).toBeNull());
  });

  it("shows status, warnings, and Sync now when configured", () => {
    const controller = makeController({ config });
    renderSection(controller);
    expect(screen.getByTestId(STATUS_TEST_ID).getAttribute("data-state")).toBe("ok");
    expect(screen.getByTestId("prompt-sync-warnings").textContent).toContain("review");
    fireEvent.click(screen.getByTestId("prompt-sync-now"));
    expect(controller.handleSyncNow).toHaveBeenCalled();
  });

  it("shows localized retry guidance for a saved GitHub quota block", () => {
    renderSection(
      makeController({
        config: {
          ...config,
          last_ok: false,
          last_error_class: PROMPT_SYNC_RATE_LIMIT_ERROR_CODE,
          last_error: "GitHub quota is temporarily unavailable",
        },
      }),
    );
    expect(screen.getByTestId(STATUS_TEST_ID).textContent).toContain(
      "GitHub quota is unavailable. Try again after quota resets.",
    );
  });
});

// @covers AC-INTEGRATIONS-PROMPT-SYNC-007.5
describe("PromptSyncSection overrides", () => {
  it("lists prompts overridden locally apart from warnings", () => {
    storeState.prompts = [
      { id: "1", name: "hook", source: "override" },
      { id: "2", name: "rule", source: "sync" },
    ];
    renderSection(makeController({ config }));
    const list = screen.getByTestId("prompt-sync-overridden");
    expect(list.textContent).toContain("@hook");
    expect(list.textContent).not.toContain("@rule");
    storeState.prompts = [];
  });
});

// @covers AC-INTEGRATIONS-PROMPT-SYNC-008.2
describe("PromptSyncSection conflict review before saving", () => {
  it("replaces the fields with the review step and goes back without saving", () => {
    const controller = makeController({ review: makeReview([conflict]) });
    renderSection(controller, true);
    expect(screen.queryByTestId("prompt-sync-workspace-select")).toBeNull();
    const item = screen.getByTestId("prompt-conflict-item");
    expect(item.getAttribute("data-prompt-name")).toBe("principles");
    fireEvent.click(screen.getByTestId("prompt-conflict-compare"));
    expect(screen.getByTestId("prompt-conflict-local-content").textContent).toBe("Mine");
    expect(screen.getByTestId("prompt-conflict-repository-content").textContent).toBe("Repo");
    fireEvent.click(screen.getByTestId("prompt-sync-review-back"));
    expect(controller.backToFields).toHaveBeenCalled();
    expect(controller.handleSave).not.toHaveBeenCalled();
  });
});

// @covers AC-INTEGRATIONS-PROMPT-SYNC-008.2
describe("PromptConflictReviewList", () => {
  it("explains the two versions once and gives each prompt one switch row", () => {
    const second = { ...conflict, name: "notes", path: ".kandev/prompts/notes.md" };
    renderSection(makeController({ review: makeReview([conflict, second]) }), true);
    expect(screen.getAllByTestId("prompt-conflict-legend")).toHaveLength(1);
    expect(screen.getAllByText(/stays in use as a local override/)).toHaveLength(1);
    const rows = screen.getAllByTestId("prompt-conflict-item");
    expect(rows.map((row) => row.getAttribute("data-prompt-name"))).toEqual([
      "principles",
      "notes",
    ]);
    expect(screen.getAllByTestId("prompt-conflict-switch")).toHaveLength(2);
  });
});

// @covers AC-INTEGRATIONS-PROMPT-SYNC-009.5
describe("PromptSyncSection removal with kept local versions", () => {
  it("asks for the plain confirmation when no prompt keeps a local version", async () => {
    const controller = makeController({ config });
    renderSection(controller, true);
    fireEvent.click(screen.getByTestId("prompt-sync-remove"));
    await waitFor(() => expect(screen.getByTestId("prompt-sync-remove-confirmation")).toBeTruthy());
    expect(controller.startRemoval).toHaveBeenCalled();
  });

  it("lists prompts with both versions as switch rows and removes from that step", async () => {
    const controller = makeController({
      config,
      removal: { ...makeRemoval([conflict]), choices: { principles: "repository" } },
    });
    renderSection(controller, true);
    expect(screen.queryByTestId("prompt-sync-workspace-select")).toBeNull();
    expect(screen.getByTestId("prompt-conflict-legend").textContent).toContain(
      "keeps the repository version",
    );
    const toggle = screen.getByRole("switch", {
      name: "Use the repository version of @principles",
    });
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(toggle);
    expect(controller.removal.setChoice).toHaveBeenCalledWith("principles", "local");
    fireEvent.click(screen.getByTestId("prompt-sync-removal-back"));
    expect(controller.removal.close).toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("prompt-sync-removal-confirm"));
    await waitFor(() => expect(controller.handleDelete).toHaveBeenCalled());
  });

  // @covers AC-INTEGRATIONS-PROMPT-SYNC-009.6
  it("offers deleting the prompts that only came from the repository", async () => {
    const controller = makeController({
      config,
      removal: makeRemoval([], ["release-notes", "principles"]),
    });
    renderSection(controller, true);
    expect(screen.queryByTestId("prompt-conflict-legend")).toBeNull();
    expect(screen.getByTestId("prompt-removal-repository-only-names").textContent).toBe(
      "@release-notes, @principles",
    );
    const checkbox = screen.getByRole("checkbox", {
      name: "Also delete 2 prompts that only came from the repository",
    });
    expect(checkbox.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(checkbox);
    expect(controller.removal.setDeleteRepositoryOnly).toHaveBeenCalledWith(true);
  });
});

// @covers AC-INTEGRATIONS-PLUGIN-SYNC-001.2
describe("PromptSyncSection plugin-contributed providers", () => {
  it("shows the Git remote field without credential input for a saved plugin source", () => {
    const remote = "https://dev.azure.com/contoso/_git/project";
    const controller = makeController({
      config: { ...config, provider: "azure_devops", project_path: "", git_remote: remote },
      form: { ...makeController().form, provider: "azure_devops", git_remote: remote },
      url: remote,
    });
    renderSection(controller, true);
    expect(screen.getByLabelText("Git remote URL")).toBe(
      screen.getByTestId("prompt-sync-url-input"),
    );
    expect((screen.getByTestId("prompt-sync-url-input") as HTMLInputElement).value).toBe(remote);
    expect(
      screen.getByText(
        "Paste the repository's Git HTTPS URL. Sync uses the workspace's provider connection.",
      ),
    ).toBeTruthy();
    expect(screen.queryByLabelText("Project path or link")).toBeNull();
    // "Credential workspace" is the pre-existing workspace picker, not a
    // credential field; the assertion targets token/secret inputs only.
    expect(screen.queryByLabelText(/token|secret|password/i)).toBeNull();
  });

  it("selects a catalog plugin provider from the picker", async () => {
    catalogState.providers = [
      { id: "github", plugin_contributed: false },
      { id: "gitlab", plugin_contributed: false },
      { id: "azure_devops", plugin_contributed: true, plugin_id: "kandev-plugin-azure-devops" },
    ];
    const controller = makeController();
    renderSection(controller, true);
    const tab = await screen.findByRole("tab", { name: "Azure Devops. Contributed by a plugin" });
    fireEvent.mouseDown(tab, { button: 0, ctrlKey: false });
    expect(controller.setProvider).toHaveBeenCalledWith("azure_devops");
  });
});
