import { act, renderHook, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { getRepositoryUsage } from "@/lib/api/domains/repository-usage-api";
import { useRepositoryUsage } from "./use-repository-order";
vi.mock("@/lib/api/domains/repository-usage-api", () => ({ getRepositoryUsage: vi.fn() }));

// @covers AC-TASKS-REPO-ORDER-002.1, AC-TASKS-REPO-ORDER-002.5
it("drops obsolete history, skips alphabetical reads and retries on reopen", async () => {
  const api = vi.mocked(getRepositoryUsage);
  const slow = Promise.withResolvers<Awaited<ReturnType<typeof getRepositoryUsage>>>();
  const current = [{ repository_id: "b", task_count: 1, last_used_at: "2026-03-01T10:00:00Z" }];
  api.mockReturnValueOnce(slow.promise).mockResolvedValue(current);
  const { result, rerender, unmount } = renderHook(
    ({ workspace, user, enabled }) => useRepositoryUsage(workspace, user, enabled),
    { initialProps: { workspace: "1", user: "a", enabled: true } },
  );
  rerender({ workspace: "1", user: "b", enabled: true });
  await waitFor(() => expect(result.current.usage).toEqual(current));
  expect(api.mock.calls[0][1].aborted).toBe(true);
  await act(async () => slow.resolve([]));
  expect(result.current.usage).toEqual(current);
  rerender({ workspace: "2", user: "b", enabled: false });
  act(() => result.current.refresh());
  expect(result.current.usage).toEqual([]);
  expect(api).toHaveBeenCalledTimes(2);
  api.mockRejectedValueOnce(new Error("offline"));
  await act(async () => rerender({ workspace: "2", user: "b", enabled: true }));
  expect(result.current.usage).toEqual([]);
  rerender({ workspace: "2", user: "b", enabled: false });
  rerender({ workspace: "2", user: "b", enabled: true });
  await waitFor(() => expect(result.current.usage).toEqual(current));
  expect(api).toHaveBeenCalledTimes(4);
  unmount();
});
