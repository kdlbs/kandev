import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { useWorkspaceSecretEditor } from "./use-workspace-secret-editor";

const mocks = vi.hoisted(() => ({ createSecret: vi.fn() }));

vi.mock("@/lib/api/domains/secrets-api", () => ({ createSecret: mocks.createSecret }));

const created = {
  id: "secret-created",
  name: "npm-token",
  has_value: true,
  scope: "workspace",
  owner_kind: "user",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
} as SecretListItem;

describe("useWorkspaceSecretEditor", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("returns the created secret metadata and clears the plaintext value", async () => {
    const onSaved = vi.fn();
    mocks.createSecret.mockResolvedValue(created);
    const { result } = renderHook(() =>
      useWorkspaceSecretEditor({
        workspaceId: "workspace-1",
        defaultOwnerKind: "user",
        onSaved,
      }),
    );
    act(() => {
      result.current.setName("npm-token");
      result.current.setValue("synthetic-secret-value");
    });

    await act(async () => result.current.save());

    expect(mocks.createSecret).toHaveBeenCalledWith(
      expect.objectContaining({
        name: "npm-token",
        value: "synthetic-secret-value",
        scope: "workspace",
        workspace_id: "workspace-1",
      }),
      { cache: "no-store" },
    );
    expect(onSaved).toHaveBeenCalledWith(created);
    expect(result.current.value).toBe("");
  });

  it("blocks another create after an uncertain response and clears the plaintext", async () => {
    mocks.createSecret.mockRejectedValue(new Error("connection lost"));
    const { result } = renderHook(() =>
      useWorkspaceSecretEditor({
        workspaceId: "workspace-1",
        defaultOwnerKind: "user",
        onSaved: vi.fn(),
      }),
    );
    act(() => {
      result.current.setName("npm-token");
      result.current.setValue("synthetic-secret-value");
    });

    await act(async () => result.current.save());
    await waitFor(() => expect(result.current.creationUncertain).toBe(true));
    await act(async () => result.current.save());

    expect(mocks.createSecret).toHaveBeenCalledTimes(1);
    expect(result.current.canSave).toBe(false);
    expect(result.current.value).toBe("");
  });
});
