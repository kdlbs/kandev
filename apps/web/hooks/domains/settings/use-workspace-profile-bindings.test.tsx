import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import {
  eligibleWorkspaceProfileSecrets,
  useWorkspaceProfileBindings,
} from "./use-workspace-profile-bindings";

const api = vi.hoisted(() => ({ list: vi.fn(), patch: vi.fn(), secrets: vi.fn() }));
vi.mock("@/lib/api/domains/workspace-profile-bindings-api", () => ({
  listWorkspaceProfileBindings: api.list,
  patchWorkspaceProfileBindings: api.patch,
}));
vi.mock("@/lib/api/domains/secrets-api", () => ({ listSecrets: api.secrets }));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (state: unknown) => unknown) => select({ auth: { mode: "disabled" } }),
}));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});
const slot: import("@/lib/api/domains/workspace-profile-bindings-api").WorkspaceProfileSlot = {
  slot_id: "slot",
  profile_kind: "agent",
  profile_id: "profile",
  profile_name: "Agent",
  key: "TOKEN",
  revision: 1,
  secret_id: "a",
  state: "bound",
  can_manage: true,
};

it("keeps edited and saved choices when a delayed catalog arrives", async () => {
  let catalog!: (items: unknown[]) => void;
  api.list.mockResolvedValue({ slots: [slot] });
  api.secrets.mockReturnValue(
    new Promise((resolve) => {
      catalog = resolve;
    }),
  );
  api.patch.mockResolvedValue({ slots: [{ ...slot, revision: 2, secret_id: "b" }] });
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  act(() => view.result.current.setChoice("slot", "b"));
  await act(async () => catalog([]));
  expect(view.result.current.selectedSecret(slot)).toBe("b");
  await act(async () => view.result.current.save());
  expect(api.patch).toHaveBeenCalledWith("ws", [
    {
      slot_id: "slot",
      profile_kind: "agent",
      profile_id: "profile",
      secret_id: "b",
      expected_revision: 1,
    },
  ]);
  expect(view.result.current.selectedSecret(view.result.current.slots[0])).toBe("b");
  expect(view.result.current.dirty).toBe(false);
});

it("preserves conflict drafts, refreshes revisions, and ignores old workspace responses", async () => {
  api.list.mockResolvedValueOnce({ slots: [slot] });
  api.secrets.mockResolvedValue([]);
  api.patch.mockRejectedValue(new ApiError("conflict", 409, {}));
  const view = renderHook(({ id }) => useWorkspaceProfileBindings(id), {
    initialProps: { id: "ws" },
  });
  await act(async () => {});
  act(() => view.result.current.setChoice("slot", "b"));
  await act(async () => view.result.current.save());
  expect(view.result.current.error).toBe("conflict");
  expect(view.result.current.selectedSecret(slot)).toBe("b");
  api.list.mockResolvedValueOnce({ slots: [{ ...slot, revision: 3 }] });
  await act(async () => view.result.current.reload());
  expect(view.result.current.selectedSecret(slot)).toBe("b");
  let stale!: (data: unknown) => void;
  api.list.mockReturnValueOnce(
    new Promise((resolve) => {
      stale = resolve;
    }),
  );
  act(() => view.rerender({ id: "old" }));
  api.list.mockResolvedValueOnce({ slots: [] });
  await act(async () => view.rerender({ id: "new" }));
  await act(async () => stale({ slots: [slot] }));
  expect(view.result.current.slots).toEqual([]);
  expect(view.result.current.dirty).toBe(false);
});

it("does not load private catalogs for read-only slots or mistake denial for no slots", async () => {
  api.list.mockResolvedValueOnce({ slots: [{ ...slot, can_manage: false, secret_id: undefined }] });
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  expect(api.secrets).not.toHaveBeenCalled();
  api.list.mockRejectedValueOnce(new Error("denied"));
  await act(async () => view.result.current.reload());
  expect(view.result.current.error).toBeTruthy();
});

it("uses the authorized workspace catalog without requiring redacted Org allowlists", () => {
  const metadata = (
    id: string,
    owner_kind: "org" | "workspace" | "user",
    workspace_id?: string,
  ) => ({
    id,
    name: id,
    has_value: true,
    owner_kind,
    workspace_id,
    access_policy: "selected_workspaces" as const,
    created_at: "",
    updated_at: "",
  });
  const org = metadata("org", "org");
  const shared = metadata("shared", "workspace", "ws");
  expect(
    eligibleWorkspaceProfileSecrets(
      [org, shared, metadata("other", "workspace", "other"), metadata("personal", "user")],
      "ws",
    ),
  ).toEqual([org, shared]);
});

it("reports catalog permission denial separately from an empty eligible catalog", async () => {
  api.list.mockResolvedValue({ slots: [slot] });
  api.secrets.mockRejectedValue(new ApiError("denied", 403, {}));
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  expect(view.result.current.error).toBe("denied");
  expect(view.result.current.catalogFailed).toBe(true);
  expect(view.result.current.secrets).toEqual([]);
});
