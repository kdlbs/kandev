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

const GIT_URL = "https://git.example.com/team/prompts.git";

const config: PromptSyncConfig = {
  workspace_id: "ws-1",
  provider: "gitlab",
  repo_owner: "",
  repo_name: "",
  project_path: "acme/eng",
  repo_url: "",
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
      repo_url: "",
      git_username: "",
      git_token: "",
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

afterEach(cleanup);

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

describe("PromptSyncSection git source", () => {
  function gitForm(overrides: Partial<ReturnType<typeof makeController>["form"]> = {}) {
    return {
      ...makeController().form,
      provider: "git" as const,
      repo_url: GIT_URL,
      ...overrides,
    };
  }

  it("shows the clone URL and credential fields when the form uses git", () => {
    renderSection(makeController({ form: gitForm(), url: GIT_URL }), true);
    expect(screen.getByTestId("prompt-sync-url-input")).toBeTruthy();
    expect(screen.getByTestId("prompt-sync-git-username-input")).toBeTruthy();
    expect(screen.getByTestId("prompt-sync-git-token-input")).toBeTruthy();
    expect(screen.queryByTestId("prompt-sync-git-credential-configured")).toBeNull();
  });

  it("notes a configured credential and never pre-fills it", () => {
    const controller = makeController({
      config: {
        ...config,
        provider: "git",
        project_path: "",
        repo_url: GIT_URL,
        git_credential_configured: true,
      },
      form: gitForm(),
      url: GIT_URL,
    });
    renderSection(controller, true);
    expect(screen.getByTestId("prompt-sync-git-credential-configured")).toBeTruthy();
    expect((screen.getByTestId("prompt-sync-git-token-input") as HTMLInputElement).value).toBe("");
  });
});

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-002.3
describe("PromptSyncSection — workspace hint per provider", () => {
  it("keeps the GitHub/GitLab connection hint for non-git providers", () => {
    renderSection(makeController(), true);
    expect(
      screen.getByText(
        "Prompt Sync reads the repository through this workspace's GitHub or GitLab connection.",
      ),
    ).toBeTruthy();
  });

  it("hides the connection hint for the git provider", () => {
    const base = makeController();
    renderSection(makeController({ form: { ...base.form, provider: "git" } }), true);
    expect(
      screen.queryByText(
        "Prompt Sync reads the repository through this workspace's GitHub or GitLab connection.",
      ),
    ).toBeNull();
  });
});
