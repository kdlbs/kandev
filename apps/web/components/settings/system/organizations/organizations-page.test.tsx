import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Org } from "@/lib/types/org";

const mocks = vi.hoisted(() => ({
  organizations: {
    orgs: [] as Org[],
    currentOrg: null as Org | null,
    isOperator: null as boolean | null,
    busy: false,
    create: vi.fn(),
    rename: vi.fn(),
    suspend: vi.fn(),
    resume: vi.fn(),
    remove: vi.fn(),
    addAdmin: vi.fn(),
  },
  isMobile: false,
}));

vi.mock("@/hooks/domains/org/use-organizations", () => ({
  useOrganizations: () => mocks.organizations,
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: mocks.isMobile }),
}));

vi.mock("./create-org-card", () => ({
  CreateOrgCard: () => null,
}));

vi.mock("./delete-org-dialog", () => ({
  DeleteOrgDialog: () => null,
}));

vi.mock("./org-admin-dialog", () => ({
  OrgAdminDialog: () => null,
}));

import { OrganizationsPage } from "./organizations-page";

const OWN = makeOrg({ id: "own-id", name: "Acme", slug: "acme", is_default: true });
const OTHER = makeOrg({ id: "other-id", name: "Globex", slug: "globex" });

function makeOrg(overrides: Partial<Org>): Org {
  return {
    id: "org-id",
    name: "Organization",
    slug: "organization",
    status: "active",
    is_default: false,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    ...overrides,
  };
}

function orgRow(org: Org): HTMLElement {
  const row = screen
    .getAllByTestId("organization-row")
    .find((candidate) => candidate.textContent?.includes(org.name));
  if (!row) throw new Error(`organization row not found: ${org.name}`);
  return row;
}

beforeEach(() => {
  mocks.isMobile = false;
  Object.assign(mocks.organizations, {
    orgs: [OWN, OTHER],
    currentOrg: OWN,
    isOperator: true,
    busy: false,
  });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("OrganizationsPage self-action guard", () => {
  it("disables suspend and delete on the operator's own organization with a reason", () => {
    render(<OrganizationsPage />);

    const ownRow = orgRow(OWN);
    expect(
      (within(ownRow).getByRole("button", { name: "Suspend" }) as HTMLButtonElement).disabled,
    ).toBe(true);
    expect(
      (within(ownRow).getByRole("button", { name: "Delete organization" }) as HTMLButtonElement)
        .disabled,
    ).toBe(true);
    expect(within(ownRow).getByTestId("organization-self-action-reason").textContent).toBe(
      "You can't suspend or delete your own organization.",
    );

    const otherRow = orgRow(OTHER);
    expect(
      (within(otherRow).getByRole("button", { name: "Suspend" }) as HTMLButtonElement).disabled,
    ).toBe(false);
    expect(
      (within(otherRow).getByRole("button", { name: "Delete organization" }) as HTMLButtonElement)
        .disabled,
    ).toBe(false);
    expect(within(otherRow).queryByTestId("organization-self-action-reason")).toBeNull();
  });

  it("keeps the same reason and disabled actions on phones", () => {
    mocks.isMobile = true;
    render(<OrganizationsPage />);

    const ownRow = orgRow(OWN);
    expect(
      (within(ownRow).getByRole("button", { name: "Suspend" }) as HTMLButtonElement).disabled,
    ).toBe(true);
    expect(
      (within(ownRow).getByRole("button", { name: "Delete organization" }) as HTMLButtonElement)
        .disabled,
    ).toBe(true);
    expect(within(ownRow).getByTestId("organization-self-action-reason").textContent).toBe(
      "You can't suspend or delete your own organization.",
    );
  });

  it("does not render organization controls until operator identity resolves", () => {
    mocks.organizations.isOperator = null;
    render(<OrganizationsPage />);
    expect(screen.queryByTestId("organization-row")).toBeNull();
  });
});
