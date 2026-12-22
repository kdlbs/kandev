import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import type { WorkspaceSourceRow } from "@/components/workspace-source-picker/workspace-source-state";

const attachTaskWorkspaceSources = vi.fn();
vi.mock("@/lib/api/domains/kanban-api", async () => {
  const actual = await vi.importActual<typeof import("@/lib/api/domains/kanban-api")>(
    "@/lib/api/domains/kanban-api",
  );
  return {
    ...actual,
    attachTaskWorkspaceSources: (...args: unknown[]) => attachTaskWorkspaceSources(...args),
  };
});

import { useSubmitWorkspaceSources } from "./use-submit-workspace-sources";

const rows: WorkspaceSourceRow[] = [
  {
    key: "source-1",
    kind: "repository",
    sourceType: "saved_repository",
    repositoryId: "repo-1",
    baseBranch: "main",
  },
];

function renderSubmit() {
  const setSubmitError = vi.fn();
  const hook = renderHook(() =>
    useSubmitWorkspaceSources({
      errors: {},
      onOpenChange: vi.fn(),
      onSuccess: vi.fn(),
      reconcileWorkspaceSourcesAdopted: vi.fn(),
      rows,
      setSubmitting: vi.fn(),
      setSubmitError,
      submitting: false,
      taskId: "task-1",
    }),
  );
  return { result: hook.result, setSubmitError };
}

describe("useSubmitWorkspaceSources repository selection errors", () => {
  it("renders the localized insecure HTTP guidance instead of raw backend copy", async () => {
    attachTaskWorkspaceSources.mockRejectedValueOnce(
      new ApiError("The selected repository could not be verified.", 400, {
        error: "The selected repository could not be verified.",
        error_code: "repository_selection_insecure_http",
      }),
    );
    const { result, setSubmitError } = renderSubmit();

    await act(async () => {
      await result.current();
    });

    expect(setSubmitError).toHaveBeenCalledWith(
      "This plugin repository requires HTTPS. Enable insecure HTTP for the plugin in Settings > Plugins to allow it.",
    );
  });

  it("shows localized guidance for a managed task-worktree folder rejection", async () => {
    attachTaskWorkspaceSources.mockRejectedValueOnce(
      new ApiError("raw backend message", 400, {
        error: "raw backend message",
        error_code: "workspace_folder_managed_task_root",
      }),
    );
    const { result, setSubmitError } = renderSubmit();

    await act(async () => {
      await result.current();
    });

    expect(setSubmitError).toHaveBeenCalledWith(
      "This folder is inside a Kandev-managed task workspace, which is removed when that task is deleted. Choose a folder outside Kandev's workspace directory.",
    );
  });
});
