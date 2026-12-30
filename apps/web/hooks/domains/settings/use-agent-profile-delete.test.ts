import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { deleteAgentProfileAction } from "@/app/actions/agents";
import { archiveTask } from "@/lib/api/domains/kanban-api";
import { useAgentProfileDelete } from "./use-agent-profile-delete";

vi.mock("@/app/actions/agents", () => ({ deleteAgentProfileAction: vi.fn() }));
vi.mock("@/lib/api/domains/kanban-api", () => ({ archiveTask: vi.fn() }));

const PROFILE_ID = "profile-1";
const TASK_ONE_ID = "task-1";
const TASK_TWO_ID = "task-2";
const QUICK_CHAT_ID = "quick-chat-1";
const TASK_CONFLICT = {
  status: "conflict" as const,
  activeSessions: [
    { task_id: TASK_ONE_ID, task_title: "First task", is_ephemeral: false },
    { task_id: TASK_TWO_ID, task_title: "Second task", is_ephemeral: false },
    { task_id: QUICK_CHAT_ID, task_title: "Quick chat", is_ephemeral: true },
  ],
  watchers: [],
  routingTiers: [],
  automations: [],
  utilityAgents: [],
  dynamicProfiles: [],
};

beforeEach(() => vi.resetAllMocks());

describe("useAgentProfileDelete force delete", () => {
  it("keeps dynamic references in conflicts and calls the owner after forced deletion", async () => {
    vi.mocked(deleteAgentProfileAction)
      .mockResolvedValueOnce({
        status: "conflict",
        activeSessions: [],
        watchers: [],
        routingTiers: [],
        automations: [],
        utilityAgents: [],
        dynamicProfiles: [{ id: "dynamic-1", name: "Balanced selector" }],
      })
      .mockResolvedValueOnce({ status: "ok" });
    const onDeleted = vi.fn();
    const toast = vi.fn();
    const { result } = renderHook(() =>
      useAgentProfileDelete({ profileId: PROFILE_ID, onDeleted, toast }),
    );

    await act(async () => {
      await expect(result.current.handleDeleteProfile()).resolves.toBe("conflict");
    });
    expect(result.current.conflict?.dynamicProfiles).toEqual([
      { id: "dynamic-1", name: "Balanced selector" },
    ]);
    expect(toast).not.toHaveBeenCalled();

    await act(async () => {
      await result.current.handleConflictConfirm(false);
    });
    expect(deleteAgentProfileAction).toHaveBeenNthCalledWith(1, PROFILE_ID);
    expect(deleteAgentProfileAction).toHaveBeenNthCalledWith(2, PROFILE_ID, true);
    expect(onDeleted).toHaveBeenCalledTimes(1);
    expect(result.current.conflict).toBeNull();
  });
});

describe("useAgentProfileDelete archive order", () => {
  it("archives each task once in order before one forced delete and ignores duplicate confirms", async () => {
    const events: string[] = [];
    let releaseFirstArchive: (() => void) | undefined;
    vi.mocked(archiveTask)
      .mockImplementationOnce(
        (taskId) =>
          new Promise<void>((resolve) => {
            events.push(`archive:${taskId}`);
            releaseFirstArchive = () => resolve();
          }),
      )
      .mockImplementationOnce(async (taskId) => {
        events.push(`archive:${taskId}`);
        throw new ApiError("Archive accepted and cleanup is pending", 503, { pending: true });
      });
    vi.mocked(deleteAgentProfileAction).mockResolvedValueOnce(TASK_CONFLICT);
    vi.mocked(deleteAgentProfileAction).mockImplementation(async (_profileId, force) => {
      events.push(`delete:${force ? "forced" : "normal"}`);
      return { status: "ok" };
    });
    const onDeleted = vi.fn();
    const { result } = renderHook(() =>
      useAgentProfileDelete({ profileId: PROFILE_ID, onDeleted, toast: vi.fn() }),
    );

    await act(async () => {
      await result.current.handleDeleteProfile();
    });
    act(() => {
      void result.current.handleConflictConfirm(true);
    });
    await vi.waitFor(() => expect(archiveTask).toHaveBeenCalledTimes(1));

    let duplicateConfirm: Promise<void> | undefined;
    act(() => {
      duplicateConfirm = result.current.handleConflictConfirm(true);
    });
    await act(async () => {
      await duplicateConfirm;
    });
    expect(archiveTask).toHaveBeenCalledTimes(1);

    await act(async () => {
      releaseFirstArchive?.();
      await vi.waitFor(() => expect(deleteAgentProfileAction).toHaveBeenCalledTimes(2));
    });

    expect(events).toEqual([`archive:${TASK_ONE_ID}`, `archive:${TASK_TWO_ID}`, "delete:forced"]);
    expect(archiveTask).toHaveBeenNthCalledWith(1, TASK_ONE_ID);
    expect(archiveTask).toHaveBeenNthCalledWith(2, TASK_TWO_ID);
    expect(archiveTask).toHaveBeenCalledTimes(2);
    expect(deleteAgentProfileAction).toHaveBeenNthCalledWith(2, PROFILE_ID, true);
    expect(onDeleted).toHaveBeenCalledTimes(1);
  });
});

describe("useAgentProfileDelete archive recovery", () => {
  it("keeps the profile after a partial archive and retries only the failed task", async () => {
    const events: string[] = [];
    vi.mocked(archiveTask)
      .mockImplementationOnce(async (taskId) => {
        events.push(`archive:${taskId}`);
      })
      .mockImplementationOnce(async (taskId) => {
        events.push(`archive:${taskId}`);
        throw new ApiError("Task not found", 404, {});
      })
      .mockImplementationOnce(async (taskId) => {
        events.push(`archive:${taskId}`);
      });
    vi.mocked(deleteAgentProfileAction).mockResolvedValueOnce(TASK_CONFLICT);
    vi.mocked(deleteAgentProfileAction).mockImplementation(async (_profileId, force) => {
      events.push(`delete:${force ? "forced" : "normal"}`);
      return { status: "ok" };
    });
    const onDeleted = vi.fn();
    const { result } = renderHook(() =>
      useAgentProfileDelete({ profileId: PROFILE_ID, onDeleted, toast: vi.fn() }),
    );

    await act(async () => {
      await result.current.handleDeleteProfile();
    });
    await act(async () => {
      await result.current.handleConflictConfirm(true);
    });
    expect(events).toEqual([`archive:${TASK_ONE_ID}`, `archive:${TASK_TWO_ID}`]);
    expect(deleteAgentProfileAction).toHaveBeenCalledTimes(1);
    expect(result.current.conflict?.activeSessions.map((session) => session.task_id)).toEqual([
      TASK_TWO_ID,
      QUICK_CHAT_ID,
    ]);
    expect(result.current.failedTaskIds).toEqual([TASK_TWO_ID]);
    expect(result.current.isBusy).toBe(false);

    await act(async () => {
      await result.current.handleConflictConfirm(true);
    });

    expect(events).toEqual([
      `archive:${TASK_ONE_ID}`,
      `archive:${TASK_TWO_ID}`,
      `archive:${TASK_TWO_ID}`,
      "delete:forced",
    ]);
    expect(deleteAgentProfileAction).toHaveBeenCalledTimes(2);
    expect(onDeleted).toHaveBeenCalledTimes(1);
  });

  it("does not treat a 503 without pending as a successful archive", async () => {
    vi.mocked(archiveTask).mockRejectedValueOnce(new ApiError("Unavailable", 503, {}));
    vi.mocked(deleteAgentProfileAction).mockResolvedValueOnce(TASK_CONFLICT);
    const onDeleted = vi.fn();
    const { result } = renderHook(() =>
      useAgentProfileDelete({ profileId: PROFILE_ID, onDeleted, toast: vi.fn() }),
    );

    await act(async () => {
      await result.current.handleDeleteProfile();
    });
    await act(async () => {
      await result.current.handleConflictConfirm(true);
    });
    expect(deleteAgentProfileAction).toHaveBeenCalledTimes(1);
    expect(result.current.conflict?.activeSessions.map((session) => session.task_id)).toEqual([
      TASK_ONE_ID,
      QUICK_CHAT_ID,
    ]);
    expect(result.current.failedTaskIds).toEqual([TASK_ONE_ID]);
    expect(onDeleted).not.toHaveBeenCalled();
  });
});

describe("useAgentProfileDelete archive option", () => {
  it("sends no archive request when the archive option is off", async () => {
    vi.mocked(deleteAgentProfileAction)
      .mockResolvedValueOnce(TASK_CONFLICT)
      .mockResolvedValueOnce({ status: "ok" });
    const onDeleted = vi.fn();
    const { result } = renderHook(() =>
      useAgentProfileDelete({ profileId: PROFILE_ID, onDeleted, toast: vi.fn() }),
    );

    await act(async () => {
      await result.current.handleDeleteProfile();
      await result.current.handleConflictConfirm(false);
    });
    expect(archiveTask).not.toHaveBeenCalled();
    expect(deleteAgentProfileAction).toHaveBeenNthCalledWith(1, PROFILE_ID);
    expect(deleteAgentProfileAction).toHaveBeenNthCalledWith(2, PROFILE_ID, true);
    expect(onDeleted).toHaveBeenCalledTimes(1);
  });
});
