import { useLayoutEffect } from "react";
import { act, renderHook } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { useConnectionDraft } from "./use-ssh-connection-draft";
import type { SSHManager } from "./use-ssh-connections";
import type { SSHRoute } from "@/lib/types/http-ssh-connections";

const returnedIdentity = "returned-key";

const route: SSHRoute = {
  stamp: "saved",
  destination: {
    id: "target",
    name: "Target",
    host: "host.invalid",
    port: 22,
    user: "user",
    identity_id: "",
    fingerprint: "",
    public_key: "",
    version: 1,
    revision: 1,
  },
};
it("does not overwrite a returned identity with a pending clean-draft synchronization", () => {
  const { result } = renderHook(() => {
    const draft = useConnectionDraft(route, {} as SSHManager);
    useLayoutEffect(() => {
      draft.update("identity_id", returnedIdentity);
    }, []);
    return draft;
  });
  expect(result.current.form.identity_id).toBe(returnedIdentity);
  expect(result.current.dirty).toBe(true);
});

it("refreshes an untouched draft from a newer saved connection", () => {
  const { result, rerender } = renderHook(
    (currentRoute) => useConnectionDraft(currentRoute, {} as SSHManager),
    { initialProps: route },
  );
  const refreshed = {
    ...route,
    destination: { ...route.destination, name: "Renamed", version: 2 },
  };
  rerender(refreshed);
  expect(result.current.form).toEqual(refreshed.destination);
  expect(result.current.dirty).toBe(false);
});

it("preserves local edits and the expected version when the saved route changes", async () => {
  const saveConnection = vi.fn().mockResolvedValue(route);
  const { result, rerender } = renderHook(
    (currentRoute) => useConnectionDraft(currentRoute, { saveConnection } as unknown as SSHManager),
    { initialProps: route },
  );
  act(() => result.current.update("identity_id", returnedIdentity));
  rerender({ ...route, destination: { ...route.destination, name: "Renamed", version: 2 } });
  expect(result.current.form.identity_id).toBe(returnedIdentity);
  await act(async () => {
    await result.current.saveDraft();
  });
  expect(saveConnection).toHaveBeenCalledWith(
    expect.objectContaining({
      expected_version: 1,
      connection: expect.objectContaining({ identity_id: returnedIdentity }),
    }),
  );
});
