import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { TaskSession } from "@/lib/types/http";
import { ProviderWaitNotice } from "./provider-wait-notice";

// The hook returns its context for every composer with a provider, with or
// without an active recovery card.
const IDLE_RECOVERY = { model: null, bootstrapSetupError: null };
const recovery = vi.hoisted(() => ({ current: null as object | null }));
const activity = vi.hoisted(() => vi.fn());
const request = vi.hoisted(() => vi.fn());
const isAdmin = vi.hoisted(() => ({ value: true }));

vi.mock("./session-recovery-context", () => ({
  useSessionComposerRecovery: () => recovery.current,
}));
vi.mock("./composer-disclosure", () => ({ useComposerActivity: activity }));
const connection = vi.hoisted(() => ({ status: "connected" }));
vi.mock("@/hooks/domains/auth/use-org-config-manage", () => ({
  useCanManageOrgConfig: () => isAdmin.value,
}));
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ request, getStatus: () => connection.status }),
}));

const FUTURE = "2999-01-01T00:00:00Z";

function session(wait: Record<string, unknown> | null): TaskSession {
  return {
    id: "session-1",
    state: "WAITING_FOR_INPUT",
    metadata: {
      fixed_profile_resource_wait: wait && { incarnation_id: "one", scope: "credential", ...wait },
    },
  } as unknown as TaskSession;
}

function notice() {
  return screen.queryByTestId("provider-wait-notice");
}

afterEach(() => {
  cleanup();
  recovery.current = IDLE_RECOVERY;
  isAdmin.value = true;
  activity.mockClear();
  request.mockReset();
});

describe("ProviderWaitNotice", () => {
  beforeEach(() => {
    recovery.current = IDLE_RECOVERY;
  });

  it.each([
    ["quota_limited", FUTURE, "Claude usage limit reached", "Resets at"],
    ["rate_limited", FUTURE, "Claude rate limit reached", "Resets at"],
    ["provider_overloaded", FUTURE, "Claude is unavailable", "Resets at"],
    ["quota_limited", "2000-01-01T00:00:00Z", "Claude usage limit reached", "Checking whether"],
    ["account_blocked", undefined, "Claude account needs attention", "account hold is released"],
  ])("explains %s with reset %s", (code, reset_at, title, detail) => {
    render(<ProviderWaitNotice session={session({ code, reset_at, provider_name: "Claude" })} />);

    expect(notice()?.textContent).toContain(title);
    expect(notice()?.textContent).toContain(detail);
    if (reset_at === undefined) {
      const link = screen.getByRole("link", { name: "View held profiles" });
      expect(link.getAttribute("href")).toBe("/settings/agents");
      expect(screen.queryByRole("button", { name: "Try now" })).toBeNull();
    } else {
      expect(screen.getByRole("button", { name: "Try now" })).toBeTruthy();
    }
    expect(activity).toHaveBeenLastCalledWith({ required: true });
  });

  it("gives other viewers contact guidance without a release action for holds", () => {
    isAdmin.value = false;
    render(
      <ProviderWaitNotice
        session={session({ code: "account_blocked", reset_at: undefined, provider_name: "Claude" })}
      />,
    );
    expect(notice()?.textContent).toContain("settings configuration access");
    expect(screen.queryByRole("link", { name: "View held profiles" })).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
    isAdmin.value = true;
  });

  it("uses general wording without a provider name", () => {
    render(<ProviderWaitNotice session={session({ code: "quota_limited", reset_at: FUTURE })} />);

    expect(notice()?.textContent).toContain("Provider usage limit reached");
  });

  it.each([
    ["no wait", null, IDLE_RECOVERY],
    ["an invalid record", { reset_at: FUTURE }, IDLE_RECOVERY],
    [
      "an active recovery card",
      { code: "quota_limited", reset_at: FUTURE },
      { model: {}, bootstrapSetupError: null },
    ],
  ])("renders nothing with %s", (_name, wait, activeRecovery) => {
    recovery.current = activeRecovery;
    render(<ProviderWaitNotice session={session(wait)} />);

    expect(notice()).toBeNull();
    expect(activity).toHaveBeenLastCalledWith({ required: false });
  });

  it("fails at once while disconnected instead of queuing the request", async () => {
    connection.status = "disconnected";
    request.mockClear();
    render(<ProviderWaitNotice session={session({ code: "quota_limited", reset_at: FUTURE })} />);
    fireEvent.click(screen.getByRole("button", { name: "Try now" }));
    expect((await screen.findByRole("alert")).textContent).toContain("Could not try again");
    expect(request).not.toHaveBeenCalled();
    connection.status = "connected";
  });

  it("requests an attempt, reports a failure and allows another", async () => {
    let fail = (_error: Error) => {};
    request.mockImplementationOnce(() => new Promise((_resolve, reject) => (fail = reject)));
    request.mockResolvedValueOnce({ route_generation: 0, state: "ready" });
    render(<ProviderWaitNotice session={session({ code: "quota_limited", reset_at: FUTURE })} />);

    fireEvent.click(screen.getByRole("button", { name: "Try now" }));

    expect(request).toHaveBeenCalledWith(
      "session.route_action",
      { session_id: "session-1", action: "retry", expected_generation: 0 },
      30000,
    );
    expect((screen.getByRole("button", { name: "Try now" }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    fail(new Error("offline"));
    expect((await screen.findByRole("alert")).textContent).toContain("Could not try again");

    fireEvent.click(screen.getByRole("button", { name: "Try now" }));

    await waitFor(() => expect(screen.getByRole("button", { name: "Try now" })).toBeTruthy());
    expect(screen.queryByRole("alert")).toBeNull();
    expect(request).toHaveBeenCalledTimes(2);
  });
});
