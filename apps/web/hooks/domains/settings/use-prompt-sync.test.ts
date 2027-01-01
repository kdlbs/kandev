import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { PromptSyncConfig, PromptSyncConflict } from "@/lib/types/prompt-sync";

const mocks = vi.hoisted(() => ({
  host: undefined as string | undefined,
  toast: vi.fn(),
  get: vi.fn<() => Promise<PromptSyncConfig | null>>(),
  set: vi.fn<(payload: unknown) => Promise<unknown>>(),
  check: vi.fn<(payload?: unknown) => Promise<unknown>>(),
  kept: vi.fn<() => Promise<unknown>>(),
  remove: vi.fn<(payload?: unknown) => Promise<unknown>>(),
  run: vi.fn<() => Promise<unknown>>(),
}));

vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: mocks.toast }) }));
vi.mock("@/hooks/domains/github/use-github-status", () => ({
  useGitHubStatus: () => ({
    status: mocks.host ? { automation: { github_host: mocks.host } } : null,
  }),
}));
vi.mock("@/lib/api/domains/prompt-sync-api", () => ({
  getPromptSyncConfig: () => mocks.get(),
  setPromptSyncConfig: (payload: unknown) => mocks.set(payload),
  checkPromptSync: (payload?: unknown) => mocks.check(payload),
  getPromptSyncKeptVersions: () => mocks.kept(),
  deletePromptSyncConfig: (payload?: unknown) => mocks.remove(payload),
  runPromptSync: () => mocks.run(),
}));

import { usePromptSync } from "./use-prompt-sync";
import { INTEGRATION_STATUS_REFRESH_MS } from "@/hooks/domains/integrations/use-integration-availability";

const PROMPTS_PATH = ".kandev/prompts";
const PROJECT = "acme/prompts";

function makeConfig(overrides: Partial<PromptSyncConfig> = {}): PromptSyncConfig {
  return {
    workspace_id: "ws-1",
    provider: "gitlab",
    repo_owner: "",
    repo_name: "",
    project_path: PROJECT,
    branch: "main",
    path: PROMPTS_PATH,
    interval_seconds: 300,
    poll_enabled: true,
    last_ok: true,
    created_at: "2026-11-20T00:00:00Z",
    updated_at: "2026-11-20T00:00:00Z",
    ...overrides,
  };
}

const conflict = (name: string): PromptSyncConflict => ({
  name,
  path: `${PROMPTS_PATH}/${name}.md`,
  local_content: "Local",
  repository_content: "Repo",
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((settle) => (resolve = settle));
  return { promise, resolve };
}

async function renderReady() {
  const hook = renderHook(() => usePromptSync("ws-1"));
  await waitFor(() => expect(hook.result.current.loading).toBe(false));
  act(() => hook.result.current.setProvider("gitlab"));
  act(() => hook.result.current.setUrlInput(PROJECT));
  return hook;
}

async function renderConfigured() {
  const hook = renderHook(() => usePromptSync("ws-1"));
  await waitFor(() => expect(hook.result.current.config).not.toBeNull());
  return hook;
}

async function save(result: { current: ReturnType<typeof usePromptSync> }) {
  let saved = true;
  await act(async () => {
    saved = await result.current.handleSave();
  });
  return saved;
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.useRealTimers();
  mocks.host = undefined;
  mocks.get.mockResolvedValue(null);
  mocks.check.mockResolvedValue({ conflicts: [] });
  mocks.kept.mockResolvedValue({ prompts: [], repository_only: [] });
  mocks.remove.mockResolvedValue({ deleted: true });
  mocks.set.mockResolvedValue({ config: makeConfig(), result: { conflicts: [] } });
});

afterEach(() => {
  vi.useRealTimers();
});

describe("usePromptSync", () => {
  it("defaults the form to the prompts directory and the given workspace", async () => {
    const { result } = renderHook(() => usePromptSync("ws-default"));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.config).toBeNull();
    expect(result.current.form.path).toBe(PROMPTS_PATH);
    expect(result.current.form.workspace_id).toBe("ws-default");
  });

  it("loads the saved config into the form", async () => {
    mocks.get.mockResolvedValue(makeConfig({ workspace_id: "ws-9" }));
    const { result } = renderHook(() => usePromptSync("ws-default"));
    await waitFor(() => expect(result.current.config).not.toBeNull());
    expect(result.current.form.workspace_id).toBe("ws-9");
    expect(result.current.url).toBe(PROJECT);
  });

  it("saves the workspace with the repository payload", async () => {
    const { result } = renderHook(() => usePromptSync("ws-1"));
    await waitFor(() => expect(result.current.loading).toBe(false));
    act(() => result.current.setProvider("gitlab"));
    act(() => result.current.setUrlInput(PROJECT));
    expect(await save(result)).toBe(true);
    expect(mocks.set).toHaveBeenCalledWith(
      expect.objectContaining({ workspace_id: "ws-1", provider: "gitlab", project_path: PROJECT }),
    );
    expect(result.current.config?.project_path).toBe(PROJECT);
  });

  it("runs a sync and surfaces warnings and errors", async () => {
    mocks.get.mockResolvedValue(makeConfig());
    mocks.run
      .mockResolvedValueOnce({
        config: makeConfig({ last_warnings: ["w"] }),
        result: { warnings: ["w"] },
      })
      .mockResolvedValueOnce({
        config: makeConfig({ last_ok: false }),
        error: "Prompt sync failed",
      });
    const { result } = renderHook(() => usePromptSync("ws-1"));
    await waitFor(() => expect(result.current.config).not.toBeNull());
    await act(async () => result.current.handleSyncNow());
    expect(result.current.config?.last_warnings).toEqual(["w"]);
    expect(mocks.toast).toHaveBeenLastCalledWith(expect.objectContaining({ variant: "default" }));

    await act(async () => result.current.handleSyncNow());
    expect(mocks.toast).toHaveBeenLastCalledWith(expect.objectContaining({ variant: "error" }));
  });

  it("removes the config and resets the form", async () => {
    mocks.get.mockResolvedValue(makeConfig());
    const { result } = renderHook(() => usePromptSync("ws-1"));
    await waitFor(() => expect(result.current.config).not.toBeNull());
    let removed = false;
    await act(async () => {
      removed = await result.current.handleDelete();
    });
    expect(removed).toBe(true);
    expect(result.current.config).toBeNull();
    expect(result.current.form.project_path).toBe("");
  });
});

describe("usePromptSync conflict review", () => {
  it("checks the source before saving and saves straight away without conflicts", async () => {
    const { result } = await renderReady();
    expect(await save(result)).toBe(true);
    expect(mocks.check).toHaveBeenCalledWith(expect.objectContaining({ project_path: PROJECT }));
    expect(mocks.set).toHaveBeenCalledWith(expect.objectContaining({ resolutions: {} }));
    expect(mocks.check.mock.invocationCallOrder[0]).toBeLessThan(
      mocks.set.mock.invocationCallOrder[0]!,
    );
  });

  it("stops on the review step when the check finds conflicts, then saves the choices", async () => {
    mocks.check.mockResolvedValueOnce({ conflicts: [conflict("principles"), conflict("notes")] });
    const { result } = await renderReady();
    expect(await save(result)).toBe(false);
    expect(mocks.set).not.toHaveBeenCalled();
    expect(result.current.review.active).toBe(true);
    expect(result.current.review.choices).toEqual({ principles: "local", notes: "local" });

    act(() => result.current.review.setChoice("notes", "repository"));
    expect(await save(result)).toBe(true);
    expect(mocks.check).toHaveBeenCalledTimes(1);
    expect(mocks.set).toHaveBeenCalledWith(
      expect.objectContaining({ resolutions: { principles: "local", notes: "repository" } }),
    );
    expect(result.current.review.active).toBe(false);
  });

  it("saves nothing when the check fails", async () => {
    mocks.check.mockRejectedValueOnce(new Error("Repository not found"));
    const { result } = await renderReady();
    expect(await save(result)).toBe(false);
    expect(mocks.set).not.toHaveBeenCalled();
    expect(mocks.toast).toHaveBeenLastCalledWith(expect.objectContaining({ variant: "error" }));
  });

  it("returns to the review step for conflicts the sync found after the check", async () => {
    mocks.set.mockResolvedValueOnce({ config: makeConfig(), result: { conflicts: ["late"] } });
    mocks.check
      .mockResolvedValueOnce({ conflicts: [] })
      .mockResolvedValueOnce({ conflicts: [conflict("late")] });
    const { result } = await renderReady();
    expect(await save(result)).toBe(false);
    expect(mocks.check).toHaveBeenLastCalledWith(undefined);
    expect(result.current.config?.project_path).toBe(PROJECT);
    expect(result.current.review.conflicts.map((item) => item.name)).toEqual(["late"]);
  });

  it("goes back to the fields with the draft intact", async () => {
    mocks.check.mockResolvedValueOnce({ conflicts: [conflict("principles")] });
    const { result } = await renderReady();
    await save(result);
    act(() => result.current.backToFields());
    expect(result.current.review.active).toBe(false);
    expect(result.current.form.project_path).toBe(PROJECT);
  });

  it("keeps the saved configuration when the sync after saving fails", async () => {
    mocks.set.mockResolvedValueOnce({
      config: makeConfig({ last_ok: false }),
      error: "Prompt sync failed",
    });
    const { result } = await renderReady();
    expect(await save(result)).toBe(true);
    expect(result.current.config?.last_ok).toBe(false);
    expect(mocks.toast).toHaveBeenLastCalledWith(expect.objectContaining({ variant: "error" }));
  });
});

describe("usePromptSync removal review", () => {
  it("opens a review starting on the version each prompt uses now", async () => {
    mocks.get.mockResolvedValue(makeConfig());
    mocks.kept.mockResolvedValue({
      prompts: [
        { ...conflict("house-rules"), in_use: "repository" },
        { ...conflict("notes"), in_use: "local" },
      ],
      repository_only: [],
    });
    const { result } = await renderConfigured();
    let opened = "";
    await act(async () => {
      opened = await result.current.startRemoval();
    });
    expect(opened).toBe("review");
    expect(result.current.removal.choices).toEqual({ "house-rules": "repository", notes: "local" });

    act(() => result.current.removal.setChoice("house-rules", "local"));
    let removed = false;
    await act(async () => {
      removed = await result.current.handleDelete();
    });
    expect(removed).toBe(true);
    expect(mocks.remove).toHaveBeenCalledWith({
      choices: { "house-rules": "local", notes: "local" },
      delete_repository_only: [],
    });
    expect(result.current.removal.active).toBe(false);
    expect(result.current.config).toBeNull();
  });

  it("asks for the plain confirmation when no prompt keeps a local version", async () => {
    mocks.get.mockResolvedValue(makeConfig());
    const { result } = await renderConfigured();
    let opened = "";
    await act(async () => {
      opened = await result.current.startRemoval();
    });
    expect(opened).toBe("confirm");
    expect(result.current.removal.active).toBe(false);
    await act(async () => result.current.handleDelete());
    expect(mocks.remove).toHaveBeenCalledWith({ choices: {}, delete_repository_only: [] });
  });

  it("offers deleting the prompts that only came from the repository, off by default", async () => {
    mocks.get.mockResolvedValue(makeConfig());
    mocks.kept.mockResolvedValue({ prompts: [], repository_only: ["principles", "release-notes"] });
    const { result } = await renderConfigured();
    let opened = "";
    await act(async () => {
      opened = await result.current.startRemoval();
    });
    expect(opened).toBe("review");
    expect(result.current.removal.active).toBe(true);
    expect(result.current.removal.repositoryOnly).toEqual(["principles", "release-notes"]);
    expect(result.current.removal.deleteRepositoryOnly).toBe(false);

    act(() => result.current.removal.setDeleteRepositoryOnly(true));
    await act(async () => result.current.handleDelete());
    expect(mocks.remove).toHaveBeenCalledWith({
      choices: {},
      delete_repository_only: ["principles", "release-notes"],
    });
    expect(result.current.removal.active).toBe(false);
    expect(result.current.removal.deleteRepositoryOnly).toBe(false);
  });

  it("closing the removal step resets the checkbox", async () => {
    mocks.get.mockResolvedValue(makeConfig());
    mocks.kept.mockResolvedValue({ prompts: [], repository_only: ["principles"] });
    const { result } = await renderConfigured();
    await act(async () => result.current.startRemoval());
    act(() => result.current.removal.setDeleteRepositoryOnly(true));
    act(() => result.current.removal.close());
    expect(result.current.removal.active).toBe(false);
    expect(result.current.removal.deleteRepositoryOnly).toBe(false);
  });

  it("removes nothing when the kept versions cannot be read", async () => {
    mocks.get.mockResolvedValue(makeConfig());
    mocks.kept.mockRejectedValue(new Error("boom"));
    const { result } = await renderConfigured();
    let opened = "";
    await act(async () => {
      opened = await result.current.startRemoval();
    });
    expect(opened).toBe("failed");
    expect(mocks.remove).not.toHaveBeenCalled();
    expect(mocks.toast).toHaveBeenLastCalledWith(expect.objectContaining({ variant: "error" }));
  });
});

describe("usePromptSync request and draft fixes", () => {
  it("ignores a status refresh that started before Remove", async () => {
    vi.useFakeTimers();
    mocks.get.mockResolvedValueOnce(makeConfig());
    const { result } = renderHook(() => usePromptSync("ws-1"));
    await act(async () => {});
    expect(result.current.config).not.toBeNull();

    const stale = deferred<PromptSyncConfig | null>();
    mocks.get.mockReturnValueOnce(stale.promise);
    await act(async () => {
      vi.advanceTimersByTime(INTEGRATION_STATUS_REFRESH_MS);
    });
    await act(async () => result.current.handleDelete());
    await act(async () => stale.resolve(makeConfig({ branch: "old" })));
    expect(result.current.config).toBeNull();
  });

  it("keeps edits made while Save is in flight", async () => {
    mocks.get.mockResolvedValue(makeConfig());
    const { result } = renderHook(() => usePromptSync("ws-1"));
    await waitFor(() => expect(result.current.config).not.toBeNull());

    const pending = deferred<unknown>();
    mocks.set.mockReturnValueOnce(pending.promise);
    let saving!: Promise<boolean>;
    act(() => {
      saving = result.current.handleSave();
    });
    act(() => result.current.update("branch", "edited-after-save"));
    let accepted = true;
    await act(async () => {
      await waitFor(() => expect(mocks.set).toHaveBeenCalled());
      pending.resolve({ config: makeConfig() });
      accepted = await saving;
    });
    expect(accepted).toBe(false);
    expect(result.current.form.branch).toBe("edited-after-save");
    expect(result.current.config?.branch).toBe("main");
  });

  it("re-parses a pasted Enterprise link once the host is known", async () => {
    const { result, rerender } = renderHook(() => usePromptSync("ws-1"));
    await waitFor(() => expect(result.current.loading).toBe(false));
    act(() => result.current.setUrlInput("https://git.company.example/acme/eng"));
    expect(result.current.form.repo_owner).toBe("");

    mocks.host = "git.company.example";
    rerender();
    await waitFor(() => expect(result.current.form.repo_owner).toBe("acme"));
    expect(result.current.form.repo_name).toBe("eng");
    expect(result.current.urlInvalid).toBe(false);
  });

  it("clears the repository when the link input is emptied", async () => {
    const { result } = renderHook(() => usePromptSync("ws-1"));
    await waitFor(() => expect(result.current.loading).toBe(false));
    act(() => result.current.setUrlInput("https://github.com/acme/eng"));
    expect(result.current.form.repo_owner).toBe("acme");
    act(() => result.current.update("branch", "release"));
    act(() => result.current.setUrlInput(""));
    expect(result.current.form.repo_owner).toBe("");
    expect(result.current.form.repo_name).toBe("");
    expect(result.current.form.branch).toBe("release");
    expect(result.current.form.workspace_id).toBe("ws-1");
  });

  it("does not overwrite edits when the host arrives after a parsed link", async () => {
    const { result, rerender } = renderHook(() => usePromptSync("ws-1"));
    await waitFor(() => expect(result.current.loading).toBe(false));
    act(() => result.current.setUrlInput("https://github.com/acme/eng/tree/main/docs"));
    act(() => result.current.update("branch", "edited"));
    mocks.host = "github.com";
    rerender();
    expect(result.current.form.branch).toBe("edited");
  });
});
