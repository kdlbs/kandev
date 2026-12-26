import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { StateProvider } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type {
  AgentSubscription,
  TaskAgentSubscriptions,
} from "@/lib/api/domains/agent-subscriptions-api";
import type { TaskCIAutomationOptions } from "@/lib/types/github";
import type { TaskMRAutomationOptions } from "@/lib/types/gitlab";

const api = vi.hoisted(() => ({
  getTaskAgentSubscriptions: vi.fn(),
  removeAgentSubscription: vi.fn(),
}));

vi.mock("@/lib/api/domains/agent-subscriptions-api", () => api);

import { useTaskSubscriptions } from "./use-task-subscriptions";

type TestWindow = Window & {
  __KANDEV_E2E_EXPOSE_STORE__?: boolean;
  __KANDEV_E2E_STORE__?: StoreApi<AppState>;
};

const taskId = "task-1";
const subscriptionId = "subscription-1";

function row(overrides: Partial<AgentSubscription> = {}): AgentSubscription {
  return {
    id: subscriptionId,
    subscriber_task_id: taskId,
    subscriber_session_id: "session-1",
    target_kind: "session",
    target_key: "session:worker",
    target_task_id: taskId,
    target_session_id: "worker",
    events: ["settled"],
    status: "active",
    revision: 1,
    wake_count: 0,
    created_at: "2026-12-24T00:00:00Z",
    updated_at: "2026-12-24T00:00:00Z",
    ...overrides,
  };
}

function snapshot(
  watching: AgentSubscription[],
  history: AgentSubscription[] = [],
): TaskAgentSubscriptions {
  return { watching, watched_by: [], history, pr_automation: [] };
}

function testStore(): StoreApi<AppState> {
  const store = (window as TestWindow).__KANDEV_E2E_STORE__;
  if (!store) throw new Error("test store is not available");
  return store;
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((resolvePromise) => {
    resolve = resolvePromise;
  });
  return { promise, resolve };
}

function wrapper({ children }: { children: React.ReactNode }) {
  return <StateProvider>{children}</StateProvider>;
}

beforeEach(() => {
  api.getTaskAgentSubscriptions.mockReset().mockResolvedValue(snapshot([row()]));
  api.removeAgentSubscription.mockReset().mockResolvedValue({ ended: true });
  const win = window as TestWindow;
  win.__KANDEV_E2E_EXPOSE_STORE__ = true;
  delete win.__KANDEV_E2E_STORE__;
});

afterEach(() => {
  cleanup();
  delete (window as TestWindow).__KANDEV_E2E_STORE__;
  delete (window as TestWindow).__KANDEV_E2E_EXPOSE_STORE__;
});

describe("useTaskSubscriptions", () => {
  it("loads the current task snapshot", async () => {
    const expected = snapshot([row()]);
    api.getTaskAgentSubscriptions.mockResolvedValueOnce(expected);

    const { result } = renderHook(() => useTaskSubscriptions(taskId), { wrapper });

    await waitFor(() => expect(result.current.status).toBe("ready"));
    expect(api.getTaskAgentSubscriptions).toHaveBeenCalledWith(taskId, { cache: "no-store" });
    expect(result.current.data).toEqual(expected);
  });
});

describe("useTaskSubscriptions PR automation refresh", () => {
  it.each(["github", "gitlab"] as const)(
    "refreshes PR automation summaries after %s settings change",
    async (provider) => {
      const summary = {
        provider,
        number: 42,
        url: `https://${provider}.test/project/42`,
        switches: ["auto_fix"],
      };
      const refreshed = { ...snapshot([]), pr_automation: [summary] };
      api.getTaskAgentSubscriptions
        .mockResolvedValueOnce(snapshot([]))
        .mockResolvedValueOnce(refreshed);
      const { result } = renderHook(() => useTaskSubscriptions(taskId), { wrapper });
      await waitFor(() => expect(result.current.status).toBe("ready"));

      act(() => {
        const state = testStore().getState();
        if (provider === "github") {
          state.setTaskCIAutomationOptions(taskId, {
            task_id: taskId,
            auto_fix_enabled: false,
            auto_merge_enabled: false,
            auto_fix_prompt_override: null,
            effective_auto_fix_prompt: "",
            using_default_prompt: true,
            updated_at: "2026-12-26T10:01:00Z",
            pr_states: [],
            pr_options: [],
          } satisfies TaskCIAutomationOptions);
        } else {
          state.setTaskMRAutomationOptions(taskId, {
            task_id: taskId,
            automation_revision: 2,
            auto_fix_enabled: false,
            auto_merge_enabled: false,
            auto_fix_max_rounds: 1,
            effective_auto_fix_prompt: "",
            using_default_prompt: true,
            prompt_on_review_requested: false,
            prompt_on_merged: false,
            prompt_on_closed: false,
            review_reviewer_username: "",
            updated_at: "2026-12-26T10:01:00Z",
            mr_states: [],
            mr_options: [],
          } satisfies TaskMRAutomationOptions);
        }
      });

      await waitFor(() => expect(api.getTaskAgentSubscriptions).toHaveBeenCalledTimes(2));
      await waitFor(() => expect(result.current.data.pr_automation).toEqual([summary]));
    },
  );
});

describe("useTaskSubscriptions", () => {
  it("retries a failed read", async () => {
    api.getTaskAgentSubscriptions
      .mockRejectedValueOnce(new Error("offline"))
      .mockResolvedValueOnce(snapshot([row()]));
    const { result } = renderHook(() => useTaskSubscriptions(taskId), { wrapper });

    await waitFor(() => expect(result.current.status).toBe("error"));
    await act(async () => result.current.retry());
    await waitFor(() => expect(result.current.status).toBe("ready"));
    expect(api.getTaskAgentSubscriptions).toHaveBeenCalledTimes(2);
  });

  it("does not apply a read captured before a subscription change", async () => {
    const stale = deferred<TaskAgentSubscriptions>();
    const fresh = deferred<TaskAgentSubscriptions>();
    api.getTaskAgentSubscriptions
      .mockReturnValueOnce(stale.promise)
      .mockReturnValueOnce(fresh.promise);
    const { result } = renderHook(() => useTaskSubscriptions(taskId), { wrapper });
    await waitFor(() => expect(api.getTaskAgentSubscriptions).toHaveBeenCalledTimes(1));

    await act(async () => {
      testStore().getState().markAgentSubscriptionChanged({
        workspace_id: "workspace-1",
        subscription_id: subscriptionId,
        subscriber_task_id: taskId,
        subscriber_session_id: "session-1",
        target_task_id: taskId,
        status: "ended",
        revision: 2,
      });
    });
    await waitFor(() => expect(api.getTaskAgentSubscriptions).toHaveBeenCalledTimes(2));

    const ended = row({ status: "ended", end_reason: "removed_by_user", revision: 2 });
    fresh.resolve(snapshot([], [ended]));
    await waitFor(() => expect(result.current.data.history).toEqual([ended]));

    stale.resolve(snapshot([row()]));
    await act(async () => stale.promise);
    expect(result.current.data.watching).toEqual([]);
    expect(result.current.data.history).toEqual([ended]);
  });

  it("refetches after the WebSocket reconnects and after removal", async () => {
    const { result } = renderHook(() => useTaskSubscriptions(taskId), { wrapper });
    await waitFor(() => expect(result.current.status).toBe("ready"));
    const store = testStore();

    act(() => store.getState().setConnectionStatus("disconnected"));
    act(() => store.getState().setConnectionStatus("connected"));
    await waitFor(() => expect(api.getTaskAgentSubscriptions).toHaveBeenCalledTimes(2));

    await act(async () => result.current.remove(subscriptionId));
    expect(api.removeAgentSubscription).toHaveBeenCalledWith(subscriptionId, {
      cache: "no-store",
    });
    await waitFor(() => expect(api.getTaskAgentSubscriptions).toHaveBeenCalledTimes(3));
  });
});
