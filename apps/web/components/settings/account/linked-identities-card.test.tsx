import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import {
  disconnectSignInIdentity,
  listSignInMethods,
  setInitialPassword,
} from "@/lib/api/domains/auth-api";
import { LinkedIdentitiesCard } from "./linked-identities-card";

vi.mock("@/lib/api/domains/auth-api", () => ({
  connectSignInIdentity: vi.fn(),
  disconnectSignInIdentity: vi.fn(),
  listSignInMethods: vi.fn(),
  setInitialPassword: vi.fn(),
}));

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

const identity = {
  id: "linked-one",
  plugin_id: "company",
  provider_id: "oidc",
  linked_at: "2026-01-02T03:04:05Z",
};
const offer = {
  key: "company/oidc",
  displayName: "Company",
  initiateUrl: "/api/v1/auth/sso/start/company/oidc",
};

it("retains the connected identity after the server refuses to remove the last usable method", async () => {
  vi.mocked(listSignInMethods).mockResolvedValue({
    identities: [identity],
    password_set: false,
    offers: [offer],
  });
  vi.mocked(disconnectSignInIdentity).mockRejectedValue(
    new ApiError("guarded", 409, { code: "last_sign_in_method" }),
  );
  render(<LinkedIdentitiesCard changePassword={<p>Existing password form</p>} />);
  fireEvent.click(await screen.findByRole("button", { name: "Disconnect" }));
  expect(screen.queryByRole("alert")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Confirm disconnect" }));
  expect((await screen.findByRole("alert")).textContent).toContain(
    "Keep at least one usable sign-in method",
  );
  expect(screen.getByText("Company")).not.toBeNull();
  expect(screen.queryByRole("button", { name: "Connect" })).toBeNull();
});

it("shows the change form only after the server reports a successfully set password", async () => {
  vi.mocked(listSignInMethods)
    .mockResolvedValueOnce({ identities: [identity], password_set: false })
    .mockResolvedValue({ identities: [identity], password_set: true });
  vi.mocked(setInitialPassword).mockResolvedValue(undefined);
  render(<LinkedIdentitiesCard changePassword={<p>Existing password form</p>} />);
  const field = await screen.findByLabelText("New password");
  fireEvent.change(field, { target: { value: "new-long-password" } });
  fireEvent.click(screen.getByRole("button", { name: "Set password" }));
  await screen.findByText("Existing password form");
  expect(screen.queryByRole("button", { name: "Set password" })).toBeNull();
});
