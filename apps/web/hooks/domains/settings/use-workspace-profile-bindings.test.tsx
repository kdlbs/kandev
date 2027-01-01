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
  api.list
    .mockResolvedValueOnce({ slots: [slot] })
    .mockResolvedValue({ slots: [{ ...slot, revision: 2, secret_id: "b" }] });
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
  await act(async () => {
    await expect(view.result.current.save()).rejects.toBeInstanceOf(ApiError);
  });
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
  api.list.mockRejectedValueOnce(new ApiError("denied", 403, {}));
  await act(async () => view.result.current.reload());
  expect(view.result.current.error).toBe("denied");
});

it("clears cached management data when the binding endpoint hides a lost workspace", async () => {
  api.list.mockResolvedValueOnce({ slots: [slot] });
  api.secrets.mockResolvedValue([]);
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  act(() => view.result.current.setChoice("slot", "b"));

  api.list.mockRejectedValueOnce(new ApiError("not found", 404, {}));
  await act(async () => view.result.current.reload());

  expect(view.result.current.error).toBe("denied");
  expect(view.result.current.choices).toEqual({});
  expect(view.result.current.secrets).toEqual([]);
  expect(view.result.current.slots[0]).toMatchObject({ can_manage: false, secret_id: undefined });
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

it("forgets reverted edits when reloading a conflict", async () => {
  api.list.mockResolvedValueOnce({ slots: [slot] });
  api.secrets.mockResolvedValue([]);
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  act(() => {
    view.result.current.setChoice("slot", "b");
    view.result.current.setChoice("slot", "a");
  });
  api.list.mockResolvedValueOnce({ slots: [{ ...slot, revision: 2, secret_id: "external" }] });
  await act(async () => view.result.current.reload());
  expect(view.result.current.selectedSecret(view.result.current.slots[0])).toBe("external");
  expect(view.result.current.choices).toEqual({});
});
it("merges changed acknowledgements and succeeds when the subsequent refresh fails", async () => {
  const second = { ...slot, slot_id: "second", key: "SECOND" };
  api.list
    .mockResolvedValueOnce({ slots: [slot, second] })
    .mockRejectedValueOnce(new Error("refresh"));
  api.secrets.mockResolvedValue([]);
  api.patch.mockResolvedValue({ slots: [{ ...slot, revision: 2, secret_id: "b" }] });
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  act(() => view.result.current.setChoice("slot", "b"));
  await act(async () => view.result.current.save());
  expect(view.result.current.slots).toEqual([{ ...slot, revision: 2, secret_id: "b" }, second]);
  expect(view.result.current.dirty).toBe(false);
  expect(api.list).toHaveBeenCalledTimes(2);
  expect(view.result.current.error).toBe("refresh");
});
it("allows removal after transient catalog failure", async () => {
  api.list.mockResolvedValue({ slots: [slot] });
  api.secrets.mockRejectedValue(new ApiError("catalog failed", 500, {}));
  api.patch.mockResolvedValue({ slots: [] });
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  act(() => view.result.current.setChoice("slot", "b"));
  await act(async () => view.result.current.save());
  expect(api.patch).not.toHaveBeenCalled();
  act(() => view.result.current.setChoice("slot", ""));
  await act(async () => view.result.current.save());
  expect(api.patch).toHaveBeenCalledTimes(1);
});
it("clears manager metadata on save denial and loads read-only state", async () => {
  api.list
    .mockResolvedValueOnce({ slots: [slot] })
    .mockResolvedValueOnce({ slots: [{ ...slot, can_manage: false, secret_id: undefined }] });
  api.secrets.mockResolvedValue([]);
  api.patch.mockRejectedValue(new ApiError("denied", 403, {}));
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  act(() => view.result.current.setChoice("slot", "b"));
  await act(async () => {
    try {
      await view.result.current.save();
    } catch {
      /* Expected rejection. */
    }
  });
  expect(view.result.current.secrets).toEqual([]);
  expect(view.result.current.choices).toEqual({});
  expect(view.result.current.slots[0]).toMatchObject({ can_manage: false, secret_id: undefined });
});
it("blocks oversized batches and identifies an authorized conflicting input", async () => {
  api.patch.mockResolvedValue({ slots: [] });
  api.list.mockResolvedValue({
    slots: Array.from({ length: 201 }, (_, index) => ({ ...slot, slot_id: `slot-${index}` })),
  });
  api.secrets.mockResolvedValue([]);
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  act(() => {
    for (let index = 0; index < 201; index++) view.result.current.setChoice(`slot-${index}`, "b");
  });
  await act(async () => {
    try {
      await view.result.current.save();
    } catch {
      /* Expected rejection. */
    }
  });
  expect(api.patch).not.toHaveBeenCalled();
  expect(view.result.current.error).toBe("limit");
  act(() => view.result.current.setChoice("slot-200", "a"));
  api.patch.mockRejectedValue(new ApiError("conflict", 409, { slot_id: "slot-3" }));
  await act(async () => {
    try {
      await view.result.current.save();
    } catch {
      /* Expected rejection. */
    }
  });
  expect(view.result.current.errorSlotId).toBe("slot-3");
  expect(api.patch.mock.calls[0][1]).toHaveLength(200);
});

it("retains explicit removal for unavailable slots whose credential ID is redacted", async () => {
  api.list.mockResolvedValue({ slots: [{ ...slot, secret_id: undefined, state: "unavailable" }] });
  api.secrets.mockResolvedValue([]);
  api.patch.mockResolvedValue({ slots: [] });
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  act(() => view.result.current.setChoice("slot", ""));
  expect(view.result.current.dirty).toBe(true);
  await act(async () => view.result.current.save());
  expect(api.patch).toHaveBeenCalledWith("ws", [
    expect.objectContaining({ slot_id: "slot", secret_id: "", expected_revision: 1 }),
  ]);
});

it("preserves edits made during a save while acknowledging only its submitted choices", async () => {
  api.list
    .mockResolvedValueOnce({ slots: [slot] })
    .mockResolvedValue({ slots: [{ ...slot, revision: 2, secret_id: "b" }] });
  api.secrets.mockResolvedValue([]);
  let acknowledge!: (response: unknown) => void;
  api.patch.mockReturnValue(
    new Promise((resolve) => {
      acknowledge = resolve;
    }),
  );
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  act(() => view.result.current.setChoice("slot", "b"));
  let save!: Promise<void>;
  act(() => {
    save = view.result.current.save();
  });
  act(() => view.result.current.setChoice("slot", "later"));
  await act(async () => {
    acknowledge({ slots: [{ ...slot, revision: 2, secret_id: "b" }] });
    await save;
  });
  expect(view.result.current.selectedSecret(view.result.current.slots[0])).toBe("later");
  expect(view.result.current.slots[0].revision).toBe(2);
  expect(view.result.current.dirty).toBe(true);
});

it("keeps removal save ownership when a stale Reload callback runs during the write", async () => {
  const acknowledged = { ...slot, secret_id: undefined, state: "unbound" as const, revision: 2 };
  api.list.mockResolvedValueOnce({ slots: [slot] }).mockResolvedValue({ slots: [acknowledged] });
  api.secrets.mockRejectedValueOnce(new ApiError("catalog failed", 500, {})).mockResolvedValue([]);
  let acknowledge!: (response: unknown) => void;
  api.patch.mockReturnValue(
    new Promise((resolve) => {
      acknowledge = resolve;
    }),
  );
  const view = renderHook(() => useWorkspaceProfileBindings("ws"));
  await act(async () => {});
  act(() => view.result.current.setChoice("slot", ""));
  const reloadBeforeSave = view.result.current.reload;
  let save!: Promise<void>;
  act(() => {
    save = view.result.current.save();
  });
  expect(view.result.current.saving).toBe(true);
  try {
    await act(async () => reloadBeforeSave());
    expect(api.list).toHaveBeenCalledTimes(1);
  } finally {
    await act(async () => {
      acknowledge({ slots: [acknowledged] });
      await save;
    });
  }
  expect(view.result.current.slots).toEqual([acknowledged]);
  expect(view.result.current.saving).toBe(false);
  expect(view.result.current.dirty).toBe(false);
  expect(api.list).toHaveBeenCalledTimes(2);
});

it("loads a new workspace identity while the previous workspace write is pending", async () => {
  api.list.mockResolvedValueOnce({ slots: [slot] }).mockResolvedValue({ slots: [] });
  api.secrets.mockResolvedValue([]);
  let acknowledge!: (response: unknown) => void;
  api.patch.mockReturnValue(
    new Promise((resolve) => {
      acknowledge = resolve;
    }),
  );
  const view = renderHook(({ id }) => useWorkspaceProfileBindings(id), {
    initialProps: { id: "ws" },
  });
  await act(async () => {});
  act(() => view.result.current.setChoice("slot", ""));
  const reloadOldIdentity = view.result.current.reload;
  let save!: Promise<void>;
  act(() => {
    save = view.result.current.save();
  });
  await act(async () => view.rerender({ id: "other" }));
  expect(api.list).toHaveBeenLastCalledWith("other", expect.any(AbortSignal));
  expect(view.result.current.slots).toEqual([]);
  expect(view.result.current.saving).toBe(false);
  await act(async () => reloadOldIdentity());
  expect(api.list).toHaveBeenCalledTimes(2);
  await act(async () => {
    acknowledge({ slots: [{ ...slot, revision: 2 }] });
    await save;
  });
  expect(view.result.current.slots).toEqual([]);
  expect(view.result.current.saving).toBe(false);
});
