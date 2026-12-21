import { cleanup, fireEvent, render, screen, waitFor, act } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ComponentProps } from "react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type {
  WorkflowSyncController,
  WorkflowSyncFormState,
} from "@/hooks/domains/settings/use-workflow-sync";
import type { WorkflowSyncConfig } from "@/lib/types/workflow-sync";
import { WorkflowSyncDialog } from "./workflow-sync-dialog";

afterEach(() => {
  cleanup();
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 1024 });
});

const WORKFLOWS_DIR = ".kandev/workflows";
const REMOVE_TEST_ID = "workflow-sync-remove";
const REMOVE_CONFIRMATION_TEST_ID = "workflow-sync-remove-confirmation";
const REMOVE_CONFIRM_TEST_ID = "workflow-sync-remove-confirm";
const GIT_URL = "https://git.example.com/team/repo.git";
const GIT_USERNAME_INPUT_TEST_ID = "workflow-sync-git-username-input";
const GIT_TOKEN_INPUT_TEST_ID = "workflow-sync-git-token-input";

const EMPTY_FORM: WorkflowSyncFormState = {
  github_host: "github.com",
  provider: "github",
  repo_owner: "",
  repo_name: "",
  project_path: "",
  repo_url: "",
  git_username: "",
  git_token: "",
  branch: "main",
  path: WORKFLOWS_DIR,
  interval_seconds: 300,
  poll_enabled: true,
};

function config(overrides: Partial<WorkflowSyncConfig> = {}): WorkflowSyncConfig {
  return {
    workspace_id: "workspace-1",
    provider: "github",
    repo_owner: "acme",
    repo_name: "flows",
    project_path: "",
    repo_url: "",
    branch: "main",
    path: WORKFLOWS_DIR,
    interval_seconds: 300,
    poll_enabled: true,
    last_ok: true,
    created_at: "2026-08-01T00:00:00Z",
    updated_at: "2026-08-01T00:00:00Z",
    ...overrides,
  };
}

function formForConfig(currentConfig: WorkflowSyncConfig | null): WorkflowSyncFormState {
  if (!currentConfig) return { ...EMPTY_FORM };
  return {
    provider: currentConfig.provider,
    github_host:
      currentConfig.provider === "github" ? (currentConfig.github_host ?? "github.com") : "",
    repo_owner: currentConfig.repo_owner,
    repo_name: currentConfig.repo_name,
    project_path: currentConfig.project_path,
    repo_url: currentConfig.repo_url,
    git_username: "",
    git_token: "",
    branch: currentConfig.branch,
    path: currentConfig.path,
    interval_seconds: currentConfig.interval_seconds,
    poll_enabled: currentConfig.poll_enabled,
  };
}

function controllerUrl(currentConfig: WorkflowSyncConfig | null): string {
  if (!currentConfig) return "";
  return currentConfig.provider === "git"
    ? currentConfig.repo_url
    : "https://github.com/acme/flows";
}

function controller(overrides: Partial<WorkflowSyncController> = {}): WorkflowSyncController {
  const currentConfig = overrides.config === undefined ? config() : overrides.config;
  return {
    lifetime: Symbol(),
    config: currentConfig,
    form: formForConfig(currentConfig),
    url: controllerUrl(currentConfig),
    urlInvalid: false,
    loading: false,
    saving: false,
    syncing: false,
    refreshing: false,
    refreshFailed: false,
    pendingBlockerTaskId: null,
    blockerErrorTaskId: null,
    refreshConfig: vi.fn().mockResolvedValue(true),
    archiveBlocker: vi.fn().mockResolvedValue(true),
    loadExecutorType: vi.fn().mockResolvedValue(null),
    clearBlockerError: vi.fn(),
    update: vi.fn(),
    setUrlInput: vi.fn(),
    setProvider: vi.fn(),
    handleSave: vi.fn(async (onDraftAccepted?: () => void) => {
      onDraftAccepted?.();
      return true;
    }),
    handleDelete: vi.fn().mockResolvedValue(true),
    handleSyncNow: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  };
}

// The provider tab row is compact (icon + tooltip) with three providers, so
// every render needs the Radix tooltip provider.
function renderDialog(props: ComponentProps<typeof WorkflowSyncDialog>) {
  return render(
    <TooltipProvider>
      <WorkflowSyncDialog {...props} />
    </TooltipProvider>,
  );
}

describe("WorkflowSyncDialog phone removal confirmation", () => {
  it("does not dismiss a replacement dialog when an unmounted removal completes", async () => {
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 });
    let finish!: (result: boolean) => void;
    const sync = controller({
      handleDelete: vi.fn(
        () =>
          new Promise<boolean>((resolve) => {
            finish = resolve;
          }),
      ),
    });
    const onOpenChange = vi.fn();
    const { rerender } = render(
      <TooltipProvider>
        <WorkflowSyncDialog key="original" open onOpenChange={onOpenChange} sync={sync} />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByTestId(REMOVE_TEST_ID));
    fireEvent.click(screen.getByTestId(REMOVE_CONFIRM_TEST_ID));
    await waitFor(() => expect(sync.handleDelete).toHaveBeenCalledTimes(1));
    rerender(
      <TooltipProvider>
        <WorkflowSyncDialog
          key="replacement"
          open
          onOpenChange={onOpenChange}
          sync={controller()}
        />
      </TooltipProvider>,
    );
    await act(async () => finish(true));
    expect(onOpenChange).not.toHaveBeenCalled();
    expect(screen.getByTestId(REMOVE_TEST_ID)).toBeTruthy();
  });

  it("uses one phone dialog, preserves its draft, and retries a failed removal", async () => {
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 });
    let finish!: (result: boolean) => void;
    const sync = controller({
      handleDelete: vi
        .fn()
        .mockImplementationOnce(
          () =>
            new Promise<boolean>((resolve) => {
              finish = resolve;
            }),
        )
        .mockResolvedValue(true),
    });
    const onOpenChange = vi.fn();
    renderDialog({ open: true, onOpenChange, sync });
    const dialog = screen.getByTestId("workflow-sync-dialog");
    const originalId = dialog.id;
    const input = screen.getByTestId("workflow-sync-branch-input");
    const trigger = screen.getByTestId(REMOVE_TEST_ID);
    fireEvent.click(trigger);
    expect(screen.getByRole("button", { name: "Back" })).toBeTruthy();
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    expect(dialog.id).toBe(originalId);
    expect(input.closest("[inert]")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    await waitFor(() => expect(document.activeElement).toBe(trigger));
    expect(screen.getByTestId("workflow-sync-branch-input")).toBe(input);
    expect(sync.handleDelete).not.toHaveBeenCalled();
    fireEvent.click(trigger);
    const confirm = screen.getByTestId(REMOVE_CONFIRM_TEST_ID);
    fireEvent.click(confirm);
    fireEvent.click(confirm);
    await waitFor(() => expect(sync.handleDelete).toHaveBeenCalledTimes(1));
    expect((confirm as HTMLButtonElement).disabled).toBe(true);
    await act(async () => finish(false));
    await waitFor(() =>
      expect((screen.getByTestId(REMOVE_CONFIRM_TEST_ID) as HTMLButtonElement).disabled).toBe(
        false,
      ),
    );
    expect(onOpenChange).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId(REMOVE_CONFIRM_TEST_ID));
    await waitFor(() => expect(sync.handleDelete).toHaveBeenCalledTimes(2));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});

describe("WorkflowSyncDialog wider removal confirmation", () => {
  it("keeps removal inline in the existing dialog without a second overlay", () => {
    const sync = controller();
    renderDialog({ open: true, onOpenChange: vi.fn(), sync });

    fireEvent.click(screen.getByTestId(REMOVE_TEST_ID));

    expect(screen.getByTestId(REMOVE_CONFIRMATION_TEST_ID)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeTruthy();
    expect(screen.getByTestId(REMOVE_CONFIRM_TEST_ID)).toBeTruthy();
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    expect(sync.handleDelete).not.toHaveBeenCalled();
  });

  it("cancels without mutating sync state", () => {
    const sync = controller();
    const onOpenChange = vi.fn();
    renderDialog({ open: true, onOpenChange, sync });

    fireEvent.click(screen.getByTestId(REMOVE_TEST_ID));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    expect(sync.handleDelete).not.toHaveBeenCalled();
    expect(onOpenChange).not.toHaveBeenCalled();
    expect(screen.queryByTestId(REMOVE_CONFIRMATION_TEST_ID)).toBeNull();
    expect(screen.getByTestId(REMOVE_TEST_ID)).toBeTruthy();
  });

  it("prevents saves while removal confirmation is active", () => {
    const sync = controller();
    renderDialog({ open: true, onOpenChange: vi.fn(), sync });

    fireEvent.click(screen.getByTestId(REMOVE_TEST_ID));

    const save = screen.getByTestId<HTMLButtonElement>("workflow-sync-save");
    expect(save.disabled).toBe(true);
    fireEvent.click(save);
    expect(sync.handleSave).not.toHaveBeenCalled();
  });

  it("confirms removal once and closes after successful mutation", async () => {
    const sync = controller();
    const onOpenChange = vi.fn();
    renderDialog({ open: true, onOpenChange, sync });

    fireEvent.click(screen.getByTestId(REMOVE_TEST_ID));
    fireEvent.click(screen.getByTestId(REMOVE_CONFIRM_TEST_ID));

    await waitFor(() => expect(sync.handleDelete).toHaveBeenCalledTimes(1));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("keeps inline actions available when removal fails", async () => {
    const sync = controller({ handleDelete: vi.fn().mockResolvedValue(false) });
    const onOpenChange = vi.fn();
    renderDialog({ open: true, onOpenChange, sync });

    fireEvent.click(screen.getByTestId(REMOVE_TEST_ID));
    fireEvent.click(screen.getByTestId(REMOVE_CONFIRM_TEST_ID));

    await waitFor(() => expect(sync.handleDelete).toHaveBeenCalledTimes(1));
    expect(onOpenChange).not.toHaveBeenCalled();
    expect(screen.getByTestId(REMOVE_CONFIRMATION_TEST_ID)).toBeTruthy();
  });

  it("clears inline state when the dialog closes or target changes", async () => {
    const sync = controller();
    const { rerender } = renderDialog({ open: true, onOpenChange: vi.fn(), sync });

    fireEvent.click(screen.getByTestId(REMOVE_TEST_ID));
    expect(screen.getByTestId(REMOVE_CONFIRMATION_TEST_ID)).toBeTruthy();

    rerender(
      <TooltipProvider>
        <WorkflowSyncDialog open={false} onOpenChange={vi.fn()} sync={sync} />
      </TooltipProvider>,
    );
    rerender(
      <TooltipProvider>
        <WorkflowSyncDialog open onOpenChange={vi.fn()} sync={sync} />
      </TooltipProvider>,
    );
    expect(screen.queryByTestId(REMOVE_CONFIRMATION_TEST_ID)).toBeNull();

    fireEvent.click(screen.getByTestId(REMOVE_TEST_ID));
    const nextSync = controller({ config: config({ repo_name: "new-flows" }) });
    rerender(
      <TooltipProvider>
        <WorkflowSyncDialog open onOpenChange={vi.fn()} sync={nextSync} />
      </TooltipProvider>,
    );
    await waitFor(() => expect(screen.queryByTestId(REMOVE_CONFIRMATION_TEST_ID)).toBeNull());
  });

  it("clears inline state when the user edits the repository URL", async () => {
    const sync = controller();
    const { rerender } = renderDialog({ open: true, onOpenChange: vi.fn(), sync });

    fireEvent.click(screen.getByTestId(REMOVE_TEST_ID));
    fireEvent.change(screen.getByTestId("workflow-sync-url-input"), {
      target: { value: "https://github.com/acme/other-flows" },
    });
    expect(sync.setUrlInput).toHaveBeenCalledWith("https://github.com/acme/other-flows");

    const editedSync = controller({
      form: { ...sync.form, repo_name: "other-flows" },
      url: "https://github.com/acme/other-flows",
    });
    rerender(
      <TooltipProvider>
        <WorkflowSyncDialog open onOpenChange={vi.fn()} sync={editedSync} />
      </TooltipProvider>,
    );

    await waitFor(() => expect(screen.queryByTestId(REMOVE_CONFIRMATION_TEST_ID)).toBeNull());
    expect(screen.getByTestId(REMOVE_TEST_ID)).toBeTruthy();
  });
});

describe("WorkflowSyncDialog git source", () => {
  function gitController(overrides: Partial<WorkflowSyncController> = {}) {
    const saved = config({
      provider: "git",
      repo_owner: "",
      repo_name: "",
      project_path: "",
      repo_url: GIT_URL,
      git_credential_configured: true,
    });
    return controller({
      config: saved,
      form: { ...EMPTY_FORM, provider: "git", repo_url: GIT_URL },
      url: GIT_URL,
      ...overrides,
    });
  }

  it("shows the clone URL and credential fields for the git provider", () => {
    renderDialog({ open: true, onOpenChange: vi.fn(), sync: gitController() });
    expect(screen.getByTestId("workflow-sync-url-input")).toBeTruthy();
    expect(screen.getByTestId(GIT_USERNAME_INPUT_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId(GIT_TOKEN_INPUT_TEST_ID)).toBeTruthy();
    expect(screen.getByTestId("workflow-sync-git-credential-configured")).toBeTruthy();
  });

  it("hides the credential fields for GitHub and GitLab", () => {
    renderDialog({ open: true, onOpenChange: vi.fn(), sync: controller() });
    expect(screen.queryByTestId(GIT_USERNAME_INPUT_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(GIT_TOKEN_INPUT_TEST_ID)).toBeNull();
  });

  it("never pre-fills a saved credential", () => {
    renderDialog({ open: true, onOpenChange: vi.fn(), sync: gitController() });
    expect((screen.getByTestId(GIT_USERNAME_INPUT_TEST_ID) as HTMLInputElement).value).toBe("");
    expect((screen.getByTestId(GIT_TOKEN_INPUT_TEST_ID) as HTMLInputElement).value).toBe("");
    expect((screen.getByTestId(GIT_TOKEN_INPUT_TEST_ID) as HTMLInputElement).type).toBe("password");
  });

  it("blocks saving with an incomplete credential pair", () => {
    const sync = gitController({
      form: { ...EMPTY_FORM, provider: "git", repo_url: GIT_URL, git_username: "tester" },
    });
    renderDialog({ open: true, onOpenChange: vi.fn(), sync });
    expect((screen.getByTestId("workflow-sync-save") as HTMLButtonElement).disabled).toBe(true);
    expect(screen.getByTestId("workflow-sync-git-credential-incomplete")).toBeTruthy();
  });

  it("allows saving a complete git form with typed credentials", () => {
    const sync = gitController({
      form: {
        ...EMPTY_FORM,
        provider: "git",
        repo_url: GIT_URL,
        git_username: "tester",
        git_token: "tok",
      },
    });
    renderDialog({ open: true, onOpenChange: vi.fn(), sync });
    expect((screen.getByTestId("workflow-sync-save") as HTMLButtonElement).disabled).toBe(false);
  });
});
