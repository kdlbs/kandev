import { cleanup, renderHook, act } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useManagerNavigation } from "./use-manager-navigation";
const testOrigin = "http://localhost";
const router = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }));
let search = new URLSearchParams();
vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => router,
  useSearchParams: () => search,
}));
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});
// @covers AC-EXECUTORS-SSH-CONNECTIONS-004.7, 004.9, 004.11
it("clears the previous record's editing and access state when selecting another", () => {
  search = new URLSearchParams(
    "tab=connections&id=old&section=access&mode=edit&adopt_executor=executor&adopt_digest=digest",
  );
  const { result } = renderHook(useManagerNavigation);
  act(() => result.current.select("next"));
  const url = new URL(router.push.mock.calls[0][0], testOrigin);
  expect(Object.fromEntries(url.searchParams)).toEqual({
    tab: "connections",
    id: "next",
  });
});
it("returns a newly created identity as an explicit unsaved edit", () => {
  search = new URLSearchParams(
    "tab=identities&new=1&return_identity_connection=target&return_connection=outer",
  );
  const { result } = renderHook(useManagerNavigation);
  act(() => result.current.identityCreated("new-key"));
  const url = new URL(router.push.mock.calls[0][0], testOrigin);
  expect(Object.fromEntries(url.searchParams)).toEqual({
    tab: "connections",
    id: "target",
    return_connection: "outer",
    select_identity: "new-key",
    mode: "edit",
  });
});
it("leaves the contextual identity selection when cancelling its edit", () => {
  search = new URLSearchParams(
    "tab=connections&id=target&select_identity=new-key&mode=edit&return_connection=outer",
  );
  const { result } = renderHook(useManagerNavigation);
  act(() => result.current.cancelEdit());
  const url = new URL(router.push.mock.calls[0][0], testOrigin);
  expect(Object.fromEntries(url.searchParams)).toEqual({
    tab: "connections",
    id: "target",
    return_connection: "outer",
  });
});
// @covers AC-EXECUTORS-SSH-CONNECTIONS-004.22
it.each(["", "overview", "access", "diagnostics"])(
  "selects the same saved record through the %s section alias",
  (section) => {
    search = new URLSearchParams({ id: "target", section });
    const { result } = renderHook(useManagerNavigation);
    expect(result.current.selected).toBe("target");
    expect(result.current.editing).toBe(false);
    expect(result.current.focusSetupChecks).toBe(section === "diagnostics");
    expect(router.push).not.toHaveBeenCalled();
  },
);
it("opens an explicit edit and saves back to the same canonical connection", () => {
  search = new URLSearchParams("id=target&section=access");
  const { result, rerender } = renderHook(useManagerNavigation);
  act(() => result.current.edit());
  expect(router.push.mock.calls[0][0]).toBe(
    "/settings/executors/ssh-connections?id=target&mode=edit",
  );

  search = new URLSearchParams("id=target&mode=edit");
  rerender();
  expect(result.current.editing).toBe(true);
  act(() => result.current.saved("target"));
  expect(router.push.mock.calls[1][0]).toBe("/settings/executors/ssh-connections?id=target");
});
it("returns from a bastion remedy to the saved connection", () => {
  search = new URLSearchParams("id=bastion-id&section=access&return_connection=target");
  const { result } = renderHook(useManagerNavigation);
  act(() => result.current.returnToDestination());
  const url = new URL(router.push.mock.calls[0][0], testOrigin);
  expect(Object.fromEntries(url.searchParams)).toEqual({
    tab: "connections",
    id: "target",
  });
});
it("opens a bastion remedy and preserves the destination context", () => {
  search = new URLSearchParams("id=target&section=diagnostics&adopt_executor=executor");
  const { result } = renderHook(useManagerNavigation);
  act(() => result.current.openRemedy("access", "bastion-id", "key-id", "target"));
  const url = new URL(router.push.mock.calls[0][0], testOrigin);
  expect(Object.fromEntries(url.searchParams)).toEqual({
    tab: "connections",
    id: "bastion-id",
    return_connection: "target",
  });
});
it("opens an identity remedy with a route back to its connection", () => {
  search = new URLSearchParams("id=target&section=diagnostics&adopt_executor=executor");
  const { result } = renderHook(useManagerNavigation);
  act(() => result.current.openRemedy("identity", "target", "key-id"));
  const url = new URL(router.push.mock.calls[0][0], testOrigin);
  expect(Object.fromEntries(url.searchParams)).toEqual({
    tab: "identities",
    id: "key-id",
    return_identity_connection: "target",
  });
});
it("returns a bastion identity remedy to its source without creating a self-return", () => {
  search = new URLSearchParams("id=target");
  const { result } = renderHook(useManagerNavigation);
  act(() => result.current.openRemedy("identity", "bastion-id", "key-id", "target"));
  const url = new URL(router.push.mock.calls[0][0], testOrigin);
  expect(Object.fromEntries(url.searchParams)).toEqual({
    tab: "identities",
    id: "key-id",
    return_identity_connection: "target",
  });
});
it("returns from a diagnostic identity remedy to the saved connection without opening an edit", () => {
  search = new URLSearchParams(
    "tab=identities&id=key&return_identity_connection=target&return_section=diagnostics&adopt_executor=executor",
  );
  const { result } = renderHook(useManagerNavigation);
  act(() => result.current.back());
  const url = new URL(router.push.mock.calls[0][0], testOrigin);
  expect(Object.fromEntries(url.searchParams)).toEqual({
    tab: "connections",
    id: "target",
  });
});

it("opens an old adoption link and drops the obsolete action context", () => {
  search = new URLSearchParams("id=target&adopt_executor=executor&adopt_connection=target");
  const { result } = renderHook(useManagerNavigation);
  expect(result.current.selected).toBe("target");
  act(() => result.current.select("another"));
  expect(router.push.mock.calls[0][0]).toBe("/settings/executors/ssh-connections?id=another");
});

it.each(["id=key", "id=key&return_section=diagnostics", "new=1"])(
  "returns from identity setup (%s) while preserving the outer bastion context",
  (step) => {
    search = new URLSearchParams(
      `tab=identities&return_identity_connection=bastion&return_connection=target&${step}`,
    );
    const { result } = renderHook(useManagerNavigation);
    act(() => result.current.back());
    const url = new URL(router.push.mock.calls[0][0], testOrigin);
    expect(Object.fromEntries(url.searchParams)).toEqual({
      tab: "connections",
      id: "bastion",
      return_connection: "target",
      ...(step === "new=1" ? { mode: "edit" } : {}),
    });
  },
);
