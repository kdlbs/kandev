import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import {
  listSsoProviders,
  getLocalLoginSettings,
  saveLocalLoginSettings,
  replaceSsoPins,
  type SsoProviderPolicy,
} from "@/lib/api/domains/auth-api";
import { ApiError } from "@/lib/api/client";
import { SingleSignOnSettings } from "./single-sign-on-settings";

const store = vi.hoisted(() => ({ auth: { mode: "disabled" } }));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (state: typeof store) => unknown) => select(store),
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({ useFeature: () => false }));
vi.mock("@/lib/api/domains/auth-api", () => ({
  listSsoProviders: vi.fn(),
  saveSsoProvider: vi.fn(),
  replaceSsoPins: vi.fn(),
  getLocalLoginSettings: vi.fn(),
  saveLocalLoginSettings: vi.fn(),
}));

const policy: SsoProviderPolicy = {
  plugin_id: "fixture-one",
  provider_id: "oidc",
  display_name: "Company sign-in",
  issuer: "https://idp.example.test",
  authorization_endpoint: "https://idp.example.test/old",
  org_id: "",
  setup_default_org: false,
  enabled: true,
  default_role: "member",
  allowed_domains: ["example.test"],
  role_rules: [{ group: "operators", role: "admin" }],
  sync_role: false,
  trust_unverified_email: false,
  revision: 3,
  redirect_uri: "https://kandev.example.test:8443/api/v1/auth/sso/callback/fixture-one/oidc",
};

afterEach(() => {
  cleanup();
  store.auth.mode = "disabled";
  vi.resetAllMocks();
});

it("shows the configured callback and warns about grants on the selected provider", async () => {
  const second = {
    ...policy,
    plugin_id: "fixture-two",
    display_name: "Other",
    role_rules: [],
    redirect_uri: policy.redirect_uri.replace("/fixture-one/", "/fixture-two/"),
  };
  vi.mocked(listSsoProviders).mockResolvedValue([policy, second]);
  render(<SingleSignOnSettings />);
  await screen.findByRole("heading", { name: "Company sign-in" });
  expect(screen.getByText(policy.redirect_uri, { exact: true })).not.toBeNull();
  expect(screen.getAllByRole("alert")).toHaveLength(1);
  expect(screen.getByRole("alert").textContent).toContain("who becomes an administrator");
  expect(screen.getByRole("heading", { name: "Other" })).not.toBeNull();
  expect(screen.getByText(second.redirect_uri, { exact: true })).not.toBeNull();
});

it("does not replace an endpoint until link removal is explicitly confirmed", async () => {
  vi.mocked(listSsoProviders).mockResolvedValue([policy]);
  const nextEndpoint = "https://idp.example.test/replacement";
  vi.mocked(replaceSsoPins).mockResolvedValue({
    ...policy,
    authorization_endpoint: nextEndpoint,
    revision: 4,
  });
  render(<SingleSignOnSettings />);
  const trigger = await screen.findByRole("button", { name: "Replace approved endpoints" });
  expect(screen.getByLabelText("Issuer", { exact: true }).hasAttribute("readonly")).toBe(true);
  fireEvent.click(trigger);
  const removal = screen.getByRole("checkbox", {
    name: /remove this provider's existing account links/i,
  });
  const repinForm = removal.closest("form");
  if (!repinForm) throw new Error("Missing re-pin form");
  fireEvent.change(within(repinForm).getByLabelText("Authorization endpoint"), {
    target: { value: nextEndpoint },
  });
  const confirm = within(repinForm).getByRole("button", { name: "Replace approved endpoints" });
  expect((confirm as HTMLButtonElement).disabled).toBe(true);
  fireEvent.submit(repinForm);
  expect(replaceSsoPins).not.toHaveBeenCalled();
  fireEvent.click(removal);
  fireEvent.click(confirm);
  await screen.findByDisplayValue(nextEndpoint);
  expect(replaceSsoPins).toHaveBeenCalledWith(policy, {
    issuer: policy.issuer,
    authorization_endpoint: nextEndpoint,
  });
});

it("shows the forced effective policy without offering edits", async () => {
  store.auth.mode = "enabled";
  vi.mocked(listSsoProviders).mockResolvedValue([]);
  vi.mocked(getLocalLoginSettings).mockResolvedValue({
    value: "all",
    effective: "admins",
    envForced: true,
  });
  render(<SingleSignOnSettings />);
  const radio = (await screen.findByRole("radio", { name: "Admins" })) as HTMLInputElement;
  expect(radio.checked).toBe(true);
  expect(radio.matches(":disabled")).toBe(true);
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
});

it("explains rejected restrictions without committing the choice", async () => {
  store.auth.mode = "enabled";
  vi.mocked(listSsoProviders).mockResolvedValue([]);
  vi.mocked(getLocalLoginSettings).mockResolvedValue({
    value: "all",
    effective: "all",
    envForced: false,
  });
  vi.mocked(saveLocalLoginSettings).mockRejectedValue(
    new ApiError("conflict", 409, { code: "sso_recovery_required" }),
  );
  render(<SingleSignOnSettings />);
  fireEvent.click(await screen.findByRole("radio", { name: "Nobody" }));
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  expect((await screen.findByRole("alert")).textContent).toContain("recovery password");
  expect((screen.getByRole("button", { name: "Save" }) as HTMLButtonElement).disabled).toBe(false);
});
