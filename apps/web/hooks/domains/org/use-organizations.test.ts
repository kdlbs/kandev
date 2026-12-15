import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";

const mocks = vi.hoisted(() => ({
  getCurrentOrg: vi.fn(),
  listOrgs: vi.fn(),
  updateOrg: vi.fn(),
  toast: vi.fn(),
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: mocks.toast }),
}));

vi.mock("@/lib/api/domains/org-api", () => ({
  createOrg: vi.fn(),
  createOrgAdmin: vi.fn(),
  deleteOrg: vi.fn(),
  getCurrentOrg: mocks.getCurrentOrg,
  listOrgs: mocks.listOrgs,
  updateOrg: mocks.updateOrg,
}));

import { useOrganizations } from "./use-organizations";

const OWN = {
  id: "own-id",
  name: "Acme",
  slug: "acme",
  status: "active",
  is_default: true,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};
const OTHER = { ...OWN, id: "other-id", name: "Globex", slug: "globex", is_default: false };

beforeEach(() => {
  vi.clearAllMocks();
  mocks.getCurrentOrg.mockResolvedValue({ org: OWN, is_operator: true });
  mocks.listOrgs.mockResolvedValue({ orgs: [OWN, OTHER], total: 2 });
  mocks.updateOrg.mockResolvedValue(OWN);
});

afterEach(cleanup);

describe("useOrganizations self-action conflict", () => {
  it("shows the explanation and refreshes current state after a stale rejection", async () => {
    mocks.updateOrg.mockRejectedValueOnce(
      new ApiError("cannot suspend or delete your own organization", 409, {
        error: "cannot suspend or delete your own organization",
        error_code: "organization_self_action_forbidden",
      }),
    );
    const { result } = renderHook(() => useOrganizations());
    await waitFor(() => expect(result.current.currentOrg?.id).toBe(OWN.id));

    act(() => result.current.suspend(OWN.id));

    await waitFor(() => expect(mocks.updateOrg).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(mocks.getCurrentOrg).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(mocks.listOrgs).toHaveBeenCalledTimes(2));
    expect(mocks.toast).toHaveBeenCalledWith({
      title: "You can't suspend or delete your own organization.",
      variant: "error",
    });
  });
});
