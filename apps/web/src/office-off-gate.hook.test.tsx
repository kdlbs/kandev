import { renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

const replaceMock = vi.fn();
const state = {
  features: { workbench: false, office: true },
  workspaces: {
    activeId: "ws-on",
    items: [
      {
        id: "ws-on",
        name: "Office",
        owner_id: "owner-1",
        office_workflow_id: "wf-on",
        created_at: "2026-01-01T00:00:00Z",
        updated_at: "2026-01-01T00:00:00Z",
      },
    ],
  },
  userSettings: { workspaceId: "ws-on" },
};

vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ replace: replaceMock }),
  useSearchParams: () => new URLSearchParams(),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (s: typeof state) => unknown) => selector(state),
  useAppStoreApi: () => ({ getState: () => state }),
}));

import { useOfficeOffGate } from "./office-off-gate";

describe("useOfficeOffGate", () => {
  it("passes immediately without waiting on bootstrap when workbench is off", () => {
    const { result } = renderHook(() =>
      useOfficeOffGate({
        pathname: "/office/tasks/12345678-1234-1234-1234-123456789012",
        officeEnabled: true,
        bootstrapComplete: false,
        routeWorkspaceId: "old-id",
      }),
    );

    expect(result.current).toEqual({ status: "pass" });
  });
});
