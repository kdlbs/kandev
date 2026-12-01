import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { SsoProvider } from "@/lib/state/slices/auth/types";
import { SetupWizard } from "./setup-wizard";

const state = vi.hoisted(() => ({ auth: { ssoProviders: [] as SsoProvider[] } }));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (store: typeof state) => unknown) => select(state),
}));

afterEach(() => {
  cleanup();
  state.auth.ssoProviders = [];
});

it("offers only the provider from public setup boot and keeps the password fallback after denial", () => {
  const initiateUrl = "/api/v1/auth/sso/start/approved/oidc";
  state.auth.ssoProviders = [{ key: "approved/oidc", displayName: "Approved IdP", initiateUrl }];
  render(<SetupWizard feedback={<p role="alert">You cannot sign in using this account.</p>} />);
  expect(screen.getByRole("alert").textContent).toBe("You cannot sign in using this account.");
  const option = screen.getByRole("link", { name: "Continue with Approved IdP" });
  expect(option.getAttribute("href")).toBe(initiateUrl);
  expect(screen.getByRole("button", { name: /create admin/i })).not.toBeNull();
});

it("does not show an SSO choice or divider when the host has not admitted a provider", () => {
  render(<SetupWizard />);
  expect(screen.queryByRole("link", { name: /continue with/i })).toBeNull();
  expect(screen.queryByText(/or create an administrator with a password/i)).toBeNull();
  expect(screen.getByRole("button", { name: /create admin/i })).not.toBeNull();
});
