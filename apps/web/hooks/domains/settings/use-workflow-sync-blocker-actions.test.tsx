import { act, cleanup, renderHook, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { useWorkflowSync } from "./use-workflow-sync";
import { config, Providers, transport } from "./workflow-sync.lifetime.test-helpers";

const TASK_ID = "task-1";
const TASK_URL = `/api/v1/tasks/${TASK_ID}`;
const { fetchJson } = vi.hoisted(() => ({ fetchJson: vi.fn() }));
vi.mock("@/lib/api/client", async (original) => ({
  ...(await original<typeof import("@/lib/api/client")>()),
  fetchJson,
}));

let wire: ReturnType<typeof transport>;
beforeEach(() => {
  wire = transport();
  fetchJson.mockImplementation(wire.fetch);
});
afterEach(async () => {
  cleanup();
  await act(async () => wire.drain());
  vi.restoreAllMocks();
});

async function mount() {
  const hook = renderHook(() => useWorkflowSync("A"), { wrapper: Providers });
  await waitFor(() => expect(hook.result.current.loading).toBe(false));
  return hook;
}

describe("workflow sync blocker refresh recovery", () => {
  it("keeps the archived result but offers refresh retry when the reload fails", async () => {
    const hook = await mount();
    const archive = wire.hold("POST", `${TASK_URL}/archive`);
    const refresh = wire.hold("GET");
    let pending!: Promise<boolean>;
    act(() => {
      pending = hook.result.current.archiveBlocker(TASK_ID, "wf-old");
    });
    act(() => archive.resolve(undefined));
    await waitFor(() =>
      expect(
        wire.requests.some(
          (request) =>
            request.method === "GET" && request.path.startsWith("/api/v1/workflow-sync/config"),
        ),
      ).toBe(true),
    );
    await act(async () => {
      refresh.reject(new Error("refresh failed"));
      expect(await pending).toBe(true);
    });
    expect(hook.result.current.refreshFailed).toBe(true);
    expect(hook.result.current.config?.workspace_id).toBe("A");
    expect(hook.result.current.pendingBlockerTaskId).toBeNull();

    const retry = wire.hold("GET");
    let recovered!: Promise<boolean>;
    act(() => {
      recovered = hook.result.current.refreshConfig();
    });
    await act(async () => {
      retry.resolve(config("A", { last_error: "recovered" }));
      expect(await recovered).toBe(true);
    });
    expect(hook.result.current.refreshFailed).toBe(false);
    expect(hook.result.current.config?.last_error).toBe("recovered");
  });

  it("does not let an older refresh overwrite a newer response", async () => {
    const hook = await mount();
    const older = wire.hold("GET");
    let first!: Promise<boolean>;
    act(() => {
      first = hook.result.current.refreshConfig();
    });
    const newer = wire.hold("GET");
    let second!: Promise<boolean>;
    act(() => {
      second = hook.result.current.refreshConfig();
    });
    await act(async () => {
      newer.resolve(config("A", { last_error: "newer" }));
      expect(await second).toBe(true);
    });
    await act(async () => {
      older.resolve(config("A", { last_error: "older" }));
      expect(await first).toBe(false);
    });
    expect(hook.result.current.config?.last_error).toBe("newer");
  });

  it("refreshes instead of archiving a task that left the blocker workflow", async () => {
    const hook = await mount();
    wire.setTask(TASK_ID, {
      id: TASK_ID,
      workspace_id: "A",
      workflow_id: "wf-elsewhere",
      workflow_step_id: "step-other",
      title: "Review logs",
      archived_at: null,
    });
    const refresh = wire.hold("GET");
    let outcome!: Promise<boolean>;
    act(() => {
      outcome = hook.result.current.archiveBlocker(TASK_ID, "wf-old");
    });
    await waitFor(() =>
      expect(
        wire.requests.some(
          (request) =>
            request.method === "GET" && request.path.startsWith("/api/v1/workflow-sync/config"),
        ),
      ).toBe(true),
    );
    await act(async () => {
      refresh.resolve(config("A"));
      expect(await outcome).toBe(false);
    });
    expect(
      wire.requests.some(
        (request) => request.method === "POST" && request.path.startsWith(`${TASK_URL}/archive`),
      ),
    ).toBe(false);
    expect(screen.queryByText(/Task archived/)).toBeNull();
  });
});

describe("workflow sync blocker archive payload", () => {
  it("refreshes when the archive placement guard loses", async () => {
    const hook = await mount();
    const archive = wire.hold("POST", `${TASK_URL}/archive`);
    const refresh = wire.hold("GET");
    let outcome!: Promise<boolean>;
    act(() => {
      outcome = hook.result.current.archiveBlocker(TASK_ID, "wf-old");
    });
    act(() => archive.reject(new ApiError("task changed", 409, { code: "task_version_conflict" })));
    await waitFor(() =>
      expect(
        wire.requests.some(
          (request) =>
            request.method === "GET" && request.path.startsWith("/api/v1/workflow-sync/config"),
        ),
      ).toBe(true),
    );
    await act(async () => {
      refresh.resolve(config("A"));
      expect(await outcome).toBe(false);
    });
    expect(screen.getByText(/This task changed/)).toBeTruthy();
  });

  it("passes the confirmed cascade choice to the archive request", async () => {
    const hook = await mount();
    await act(async () => {
      await expect(hook.result.current.archiveBlocker(TASK_ID, "wf-old")).resolves.toBe(true);
    });
    const plain = wire.requests.find(
      (request) => request.method === "POST" && request.path.startsWith(`${TASK_URL}/archive`),
    );
    expect(plain?.path).toContain("expected_workflow_id=wf-old");
    expect(plain?.path).toContain("expected_updated_at=2026-01-01T00%3A00%3A00Z");
    expect(plain?.path).not.toContain("cascade=true");

    await act(async () => {
      await expect(
        hook.result.current.archiveBlocker(TASK_ID, "wf-old", { cascade: true }),
      ).resolves.toBe(true);
    });
    const cascaded = wire.requests.find(
      (request) =>
        request.method === "POST" && request.path.startsWith(`${TASK_URL}/archive?cascade=true`),
    );
    expect(cascaded).toBeDefined();
  });
});
