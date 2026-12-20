import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const mockGetTaskDeletePreflight = vi.fn();

vi.mock("@/lib/api", () => ({
  getTaskDeletePreflight: (...args: unknown[]) => mockGetTaskDeletePreflight(...args),
}));

import { useTaskDeletePreflight } from "./use-task-delete-preflight";

beforeEach(() => {
  mockGetTaskDeletePreflight.mockReset();
});

async function assertRetainPreviewPreservesDeleteInspection() {
  const scope = {
    folder_only_host: true,
    folders: [{ display_name: "Downloads", local_path: "/home/me/Downloads" }],
    folder_count: 1,
    folder_task_count: 1,
    locations: ["host"],
    cleanup_executor_counts: {},
    task: null,
  };
  let resolveRetain!: (value: {
    requires_discard_consent: boolean;
    workspace_inspection: "not_requested";
    confirmation_id: string;
    scope: typeof scope;
  }) => void;
  mockGetTaskDeletePreflight
    .mockResolvedValueOnce({
      requires_discard_consent: true,
      workspace_inspection: "unknown",
      confirmation_id: "delete-ticket",
      scope,
    })
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveRetain = resolve;
        }),
    )
    .mockImplementation(() => new Promise(() => {}));

  const { result, rerender } = renderHook(
    ({ keepFiles }: { keepFiles: boolean }) =>
      useTaskDeletePreflight(true, "task-1", undefined, false, { keepFiles }),
    { initialProps: { keepFiles: false } },
  );

  await waitFor(() => expect(result.current.status).toBe("resolved"));
  rerender({ keepFiles: true });
  await waitFor(() => expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(2));

  await act(async () => {
    resolveRetain({
      requires_discard_consent: false,
      workspace_inspection: "not_requested",
      confirmation_id: "retain-ticket",
      scope,
    });
  });

  await waitFor(() => expect(result.current.hideKeepFiles).toBe(false));
  expect(result.current.effectiveKeepFiles).toBe(true);
  expect(result.current.workspaceInspection).toBe("not_requested");
  expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(2);
}

describe("useTaskDeletePreflight", () => {
  it("uses the cached folder-only scope to avoid a retain request", async () => {
    mockGetTaskDeletePreflight.mockResolvedValue({
      requires_discard_consent: false,
      workspace_inspection: "complete",
      confirmation_id: "ticket",
      scope: {
        folder_only_host: true,
        folders: [{ display_name: "Downloads", local_path: "/home/me/Downloads" }],
        folder_count: 1,
        folder_task_count: 1,
        locations: ["host"],
        cleanup_executor_counts: {},
        task: null,
      },
    });
    const { result, rerender } = renderHook(
      ({ keepFiles }: { keepFiles: boolean }) =>
        useTaskDeletePreflight(true, "task-1", undefined, false, { keepFiles }),
      { initialProps: { keepFiles: false } },
    );

    await waitFor(() => expect(result.current.status).toBe("resolved"));
    rerender({ keepFiles: true });

    expect(result.current.hideKeepFiles).toBe(true);
    expect(result.current.effectiveKeepFiles).toBe(false);
    expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(1);
    expect(mockGetTaskDeletePreflight).toHaveBeenLastCalledWith(["task-1"], false, false);
  });

  it("retains the server scope while keep-files requests change", async () => {
    const scope = {
      folder_only_host: true,
      folders: [{ display_name: "Downloads", local_path: "/home/me/Downloads" }],
      folder_count: 1,
      folder_task_count: 1,
      locations: ["host"],
      cleanup_executor_counts: {},
      task: null,
    };
    mockGetTaskDeletePreflight.mockResolvedValue({
      requires_discard_consent: false,
      confirmation_id: "ticket",
      scope,
    });
    const { result, rerender } = renderHook(
      ({ workspaceCleanup }: { workspaceCleanup: "delete" | "retain" }) =>
        useTaskDeletePreflight(true, "task-1", undefined, false, { workspaceCleanup }),
      { initialProps: { workspaceCleanup: "delete" as "delete" | "retain" } },
    );

    await waitFor(() => expect(result.current.status).toBe("resolved"));
    expect(result.current.scope).toEqual(scope);
    rerender({ workspaceCleanup: "retain" });
    await waitFor(() => expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(2));
    expect(result.current.scope).toEqual(scope);
  });

  it("keeps delete inspection state when the retain preview says inspection was not requested", async () => {
    await assertRetainPreviewPreservesDeleteInspection();
  });
});

describe("useTaskDeletePreflight request lifecycle", () => {
  it("resolves clean workspaces without discard consent", async () => {
    mockGetTaskDeletePreflight.mockResolvedValue({ requires_discard_consent: false });
    const { result } = renderHook(() => useTaskDeletePreflight(true, "task-1"));

    await waitFor(() => expect(result.current.status).toBe("resolved"));
    expect(result.current.requiresDiscardConsent).toBe(false);
    expect(mockGetTaskDeletePreflight).toHaveBeenCalledWith(["task-1"], false, false);
  });

  it("fails closed and retries an unavailable inspection", async () => {
    mockGetTaskDeletePreflight.mockRejectedValueOnce(new Error("unavailable"));
    mockGetTaskDeletePreflight.mockResolvedValueOnce({ requires_discard_consent: true });
    const { result } = renderHook(() => useTaskDeletePreflight(true, "task-1"));

    await waitFor(() => expect(result.current.status).toBe("error"));
    expect(result.current.requiresDiscardConsent).toBe(false);
    act(() => result.current.retry());
    await waitFor(() => expect(result.current.status).toBe("resolved"));
    expect(result.current.requiresDiscardConsent).toBe(true);
    expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(2);
  });

  it("ignores a stale response after the delete scope changes", async () => {
    let resolveFirst!: (value: { requires_discard_consent: boolean }) => void;
    mockGetTaskDeletePreflight
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveFirst = resolve;
          }),
      )
      .mockResolvedValueOnce({ requires_discard_consent: true });
    const { result, rerender } = renderHook(({ taskId }) => useTaskDeletePreflight(true, taskId), {
      initialProps: { taskId: "task-1" },
    });

    rerender({ taskId: "task-2" });
    await waitFor(() => expect(result.current.status).toBe("resolved"));
    expect(result.current.requiresDiscardConsent).toBe(true);
    resolveFirst({ requires_discard_consent: false });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(result.current.requiresDiscardConsent).toBe(true);
  });

  it("does not enable deletion for an empty selection", async () => {
    const { result } = renderHook(() => useTaskDeletePreflight(true));

    await waitFor(() => expect(result.current.status).toBe("error"));
    expect(mockGetTaskDeletePreflight).not.toHaveBeenCalled();
  });

  it("starts a fresh inspection when the dialog is reopened", async () => {
    mockGetTaskDeletePreflight.mockResolvedValue({ requires_discard_consent: false });
    const { result, rerender } = renderHook(({ open }) => useTaskDeletePreflight(open, "task-1"), {
      initialProps: { open: true },
    });

    await waitFor(() => expect(result.current.status).toBe("resolved"));
    rerender({ open: false });
    rerender({ open: true });
    await waitFor(() => {
      expect(mockGetTaskDeletePreflight).toHaveBeenCalledTimes(2);
      expect(result.current.status).toBe("resolved");
    });
  });
});

it("replaces a failed workspace check with a separate retain confirmation", async () => {
  mockGetTaskDeletePreflight.mockRejectedValueOnce(new Error("damaged marker"));
  mockGetTaskDeletePreflight.mockResolvedValueOnce({
    requires_discard_consent: false,
    confirmation_id: "retain-ticket",
  });
  const { result, rerender } = renderHook(
    ({ mode }: { mode: "delete" | "retain" }) =>
      useTaskDeletePreflight(true, "task-1", undefined, false, { workspaceCleanup: mode }),
    { initialProps: { mode: "delete" as "delete" | "retain" } },
  );
  await waitFor(() => expect(result.current.status).toBe("error"));
  rerender({ mode: "retain" });
  await waitFor(() => expect(result.current.confirmationId).toBe("retain-ticket"));
  expect(mockGetTaskDeletePreflight).toHaveBeenLastCalledWith(["task-1"], false, false, undefined, {
    workspaceCleanup: "retain",
  });
});

it("binds unknown-workspace acknowledgement to a fresh preview", async () => {
  mockGetTaskDeletePreflight.mockResolvedValue({
    requires_discard_consent: true,
    workspace_inspection: "unknown",
    confirmation_id: "initial",
  });
  const { result, rerender } = renderHook(
    ({ ack }) =>
      useTaskDeletePreflight(true, "task-1", undefined, false, {
        discardWorktreeChanges: ack,
        allowUnverifiedWorkspaceChanges: ack,
      }),
    { initialProps: { ack: false } },
  );
  await waitFor(() => expect(result.current.status).toBe("resolved"));
  expect(result.current.workspaceInspection).toBe("unknown");
  mockGetTaskDeletePreflight.mockResolvedValue({
    requires_discard_consent: true,
    workspace_inspection: "unknown",
    confirmation_id: "acknowledged",
  });
  rerender({ ack: true });
  await waitFor(() => expect(result.current.confirmationId).toBe("acknowledged"));
  expect(mockGetTaskDeletePreflight).toHaveBeenLastCalledWith(["task-1"], false, true, undefined, {
    workspaceCleanup: "delete",
    allowUnverifiedWorkspaceChanges: true,
  });
});
