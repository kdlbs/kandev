import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AuthGatedScreen, useAuthGateDecision } from "@/src/auth-gate";

const state = vi.hoisted(() => ({
  auth: {
    mode: "enabled",
    authenticated: false,
    localLogin: "all",
    ssoProviders: [] as { key: string; displayName: string; initiateUrl: string }[],
  },
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (store: typeof state) => unknown) => select(state),
}));

function AuthGate() {
  const decision = useAuthGateDecision();
  return decision === "app" ? <main>Workbench</main> : <AuthGatedScreen decision={decision} />;
}

afterEach(() => {
  cleanup();
  state.auth.mode = "enabled";
  state.auth.authenticated = false;
  state.auth.localLogin = "all";
  state.auth.ssoProviders = [];
  window.history.replaceState(null, "", "/");
});

describe("SSO callback outcome", () => {
  it("keeps feedback on the clean outcome path without replacing an active session", () => {
    state.auth.authenticated = true;
    window.history.replaceState(null, "", "/login/sso-outcome?sso_error=expired&state=secret");
    const { rerender } = render(<AuthGate />);
    expect(window.location.pathname).toBe("/login/sso-outcome");
    expect(window.location.search).toBe("");
    rerender(<AuthGate />);
    expect(screen.getByRole("alert").textContent).toBe("Sign-in expired. Try again.");
    expect(screen.queryByRole("main")).toBeNull();
    expect(screen.queryByLabelText("Password")).toBeNull();
    expect(screen.getByRole("link", { name: "Return to Kandev" }).getAttribute("href")).toBe("/");
  });

  it("keeps the setup form available after an SSO failure in setup mode", () => {
    state.auth.mode = "setup";
    window.history.replaceState(null, "", "/login/sso-outcome?sso_error=not_allowed");
    render(<AuthGate />);
    expect(screen.getByRole("alert").textContent).toBe("You cannot sign in using this account.");
    expect(screen.getByRole("button", { name: /create admin/i })).toBeDefined();
    expect(window.location.search).toBe("");
  });

  it.each(["https://example.test/untrusted", "expired&sso_error=not_allowed"])(
    "uses generic feedback for invalid or ambiguous code %s",
    (value) => {
      window.history.replaceState(null, "", `/login/sso-outcome?sso_error=${value}`);
      render(<AuthGate />);
      expect(screen.getByRole("alert").textContent).toBe("Single sign-on failed. Try again.");
      expect(screen.getByLabelText("Password")).toBeDefined();
      expect(window.location.search).toBe("");
    },
  );
});

describe("Password sign-in policy", () => {
  const provider = {
    key: "fixture/oidc",
    displayName: "Fixture OIDC",
    initiateUrl: "/api/v1/auth/sso/start/fixture/oidc",
  };

  it("offers only SSO when password sign-in is disabled", () => {
    state.auth.localLogin = "none";
    state.auth.ssoProviders = [provider];
    render(<AuthGate />);
    expect(screen.getByRole("link", { name: "Continue with Fixture OIDC" })).toBeDefined();
    expect(screen.queryByLabelText("Password")).toBeNull();
  });

  it("keeps the admin outage recovery form behind a disclosure", () => {
    state.auth.localLogin = "admins";
    render(<AuthGate />);
    const summary = screen.getByText("Administrator sign-in");
    const details = summary.closest("details");
    expect(details?.hasAttribute("open")).toBe(false);
    expect(details?.contains(screen.getByLabelText("Password"))).toBe(true);
  });
});
