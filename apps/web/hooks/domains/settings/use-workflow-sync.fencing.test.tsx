import { act, cleanup, renderHook, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { INTEGRATION_STATUS_REFRESH_MS } from "@/hooks/domains/integrations/use-integration-availability";
import { useWorkflowSync } from "./use-workflow-sync";
import { config, Providers, transport } from "./workflow-sync.lifetime.test-helpers";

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
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("workflow sync config fencing", () => {
  it("lets a poll initialize the form when the initial read is superseded", async () => {
    vi.useFakeTimers();
    const initial = wire.hold("GET");
    const hook = renderHook(() => useWorkflowSync("A"), { wrapper: Providers });
    await act(async () => {});
    const poll = wire.hold("GET");
    act(() => vi.advanceTimersByTime(INTEGRATION_STATUS_REFRESH_MS));
    await act(async () => poll.resolve(config("A", { branch: "polled" })));
    expect(hook.result.current.form.branch).toBe("polled");
    await act(async () => initial.resolve(config("A", { branch: "initial" })));
    expect(hook.result.current.form.branch).toBe("polled");
  });

  it("does not let a poll suppress a pending save acknowledgement", async () => {
    vi.useFakeTimers();
    const hook = renderHook(() => useWorkflowSync("A"), { wrapper: Providers });
    await act(async () => {});
    expect(hook.result.current.loading).toBe(false);
    act(() => hook.result.current.update("branch", "draft"));
    const save = wire.hold("POST");
    let pending!: Promise<boolean>;
    act(() => {
      pending = hook.result.current.handleSave();
    });
    const poll = wire.hold("GET");
    act(() => vi.advanceTimersByTime(INTEGRATION_STATUS_REFRESH_MS));
    await act(async () => poll.resolve(config("A", { branch: "polled" })));
    await act(async () => {
      save.resolve(config("A", { branch: "saved" }));
      expect(await pending).toBe(true);
    });
    expect(hook.result.current.config?.branch).toBe("saved");
    expect(hook.result.current.form.branch).toBe("saved");
    expect(screen.getByText(/configuration saved/i)).toBeTruthy();
  });
});
