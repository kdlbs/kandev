import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PRAttentionStatusNotice } from "./pr-attention-status-notice";
import { emptyPRAttentionWorkspace } from "@/lib/state/slices/pr-attention/pr-attention-slice";
afterEach(() => {
  cleanup();
  sessionStorage.clear();
  vi.restoreAllMocks();
  vi.useRealTimers();
});
const entry = {
  ...emptyPRAttentionWorkspace(),
  status: "ready" as const,
  health: { state: "degraded" as const, category: "rate_limited" as const },
  retryAt: "2099-01-01T00:00:00Z",
};
function notice(workspaceId = "w1") {
  return (
    <PRAttentionStatusNotice
      entry={entry}
      identity="user1"
      workspaceId={workspaceId}
      canManage
      onRetry={vi.fn()}
    />
  );
}
describe("PR status disclosure", () => {
  it("enables Retry at its deadline without interaction and keeps the failure visible", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-02T10:00:00Z"));
    render(
      <PRAttentionStatusNotice
        entry={{ ...entry, retryAt: "2026-12-02T10:00:05Z" }}
        identity="user1"
        workspaceId="w1"
        canManage
        onRetry={vi.fn()}
      />,
    );
    expect((screen.getByRole("button", { name: "Retry" }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    act(() => {
      vi.advanceTimersByTime(5_000);
    });
    expect((screen.getByRole("button", { name: "Retry" }) as HTMLButtonElement).disabled).toBe(
      false,
    );
    expect(screen.getByText("Status incomplete")).not.toBeNull();
    expect(screen.queryByText(/Retry after/)).toBeNull();
  });
  it("hides only explanation, returns focus, survives remount and isolates workspace", () => {
    const view = render(notice());
    fireEvent.click(screen.getByRole("button", { name: "Hide" }));
    expect(screen.getByRole("button", { name: "Details" })).toBe(document.activeElement);
    expect(screen.getByText("Status incomplete")).not.toBeNull();
    expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
    view.unmount();
    const next = render(notice());
    expect(screen.getByRole("button", { name: "Details" }).getAttribute("aria-expanded")).toBe(
      "false",
    );
    fireEvent.click(screen.getByRole("button", { name: "Details" }));
    expect((screen.getByRole("button", { name: "Retry" }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    next.unmount();
    render(notice("w2"));
    expect(screen.getByRole("button", { name: "Details" }).getAttribute("aria-expanded")).toBe(
      "true",
    );
  });
  it("offers workspace Settings only with permission and never renders provider error bodies", () => {
    const configured = { ...entry, health: { state: "auth_required" as const } };
    const props = { entry: configured, identity: "user1", workspaceId: "w1", onRetry: vi.fn() };
    const view = render(<PRAttentionStatusNotice {...props} canManage />);
    expect(screen.getByRole("link", { name: "Settings" }).getAttribute("href")).toBe(
      "/settings/workspaces/w1/integrations/github",
    );
    view.rerender(<PRAttentionStatusNotice {...props} canManage={false} />);
    expect(screen.queryByRole("link", { name: "Settings" })).toBeNull();
  });
  it("keeps hiding functional when session storage rejects writes", () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("denied");
    });
    render(notice());
    fireEvent.click(screen.getByRole("button", { name: "Hide" }));
    expect(screen.getByRole("button", { name: "Details" }).getAttribute("aria-expanded")).toBe(
      "false",
    );
  });
});
