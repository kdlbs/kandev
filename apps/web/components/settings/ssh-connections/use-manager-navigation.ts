import type { SSHRemedy } from "./diagnostic-presentation";
import { useRef } from "react";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import { sshConnectionSettingsPath } from "@/lib/settings/ssh-connection-settings-routes";
export function useManagerNavigation() {
  const router = useRouter();
  const search = useSearchParams();
  const identities = search.get("tab") === "identities";
  const selected = search.get("id");
  const path = (changes: Parameters<typeof sshConnectionSettingsPath>[1]) =>
    sshConnectionSettingsPath(search, changes);
  const list = { id: null, new: null, select_identity: null, mode: null };
  const lastSelected = useRef(selected);
  if (selected) lastSelected.current = selected;
  const creating = search.get("new") === "1";
  const returnIdentity = search.get("return_identity_connection");
  const returnFromIdentity = (identity?: string) =>
    router.push(
      path({
        ...list,
        tab: "connections",
        id: returnIdentity,
        return_identity_connection: null,
        select_identity: identity ?? null,
        mode: identity || creating ? "edit" : null,
      }),
    );
  return {
    identities,
    editing: search.get("mode") === "edit" || Boolean(search.get("select_identity")),
    focusSetupChecks: search.get("section") === "diagnostics",
    edit: () => router.push(path({ mode: "edit" })),
    cancelEdit: () =>
      router.push(path({ mode: null, select_identity: null }), {
        onNavigated: () =>
          requestAnimationFrame(() => document.getElementById("ssh-edit-resource")?.focus()),
      }),
    openRemedy: (
      remedy: SSHRemedy,
      connectionId: string,
      identityId?: string,
      returnConnection?: string,
    ) => {
      if (remedy === "trust" && connectionId === selected) {
        startTrustReview(connectionId);
        return;
      }
      const href = path(remedyQuery(selected, remedy, connectionId, identityId, returnConnection));
      if (remedy === "trust") {
        router.push(href, {
          onNavigated: () => requestAnimationFrame(() => startTrustReview(connectionId)),
        });
      } else {
        router.push(href);
      }
    },
    saved: (id: string) => router.push(path({ ...list, id })),
    selected,
    creating,
    returnConnection: search.get("return_connection"),
    select: (id: string) => router.push(path({ ...list, id })),
    back: () =>
      returnIdentity
        ? returnFromIdentity()
        : router.push(path(list), {
            onNavigated: () =>
              requestAnimationFrame(() =>
                (
                  document.getElementById(`ssh-row-${lastSelected.current}`) ??
                  document.getElementById("ssh-create-resource")
                )?.focus(),
              ),
          }),
    create: () => router.push(path({ ...list, new: "1" })),
    showConnections: () =>
      returnIdentity ? returnFromIdentity() : router.push(path({ ...list, tab: "connections" })),
    showIdentities: () => router.push(path({ ...list, tab: "identities" })),
    returnIdentity,
    identityCreated: (id: string) =>
      returnIdentity ? returnFromIdentity(id) : router.push(path({ ...list, id })),
    createIdentity: (id: string) =>
      router.replace(path({ ...list, tab: "connections", id }), {
        onNavigated: () =>
          router.push(
            path({ ...list, tab: "identities", new: "1", return_identity_connection: id }),
          ),
      }),
    createBastion: (id: string) =>
      router.push(path({ ...list, tab: "connections", new: "1", return_connection: id })),
    returnToDestination: () =>
      router.push(
        path({
          ...list,
          tab: "connections",
          id: search.get("return_connection"),
          return_connection: null,
        }),
      ),
  };
}
export type ManagerNavigation = ReturnType<typeof useManagerNavigation>;

function remedyQuery(
  sourceConnection: string | null,
  remedy: SSHRemedy,
  connectionId: string,
  identityId?: string,
  returnConnection?: string,
) {
  return {
    new: null,
    select_identity: null,
    tab: remedy === "identity" ? "identities" : "connections",
    id: remedy === "identity" ? (identityId ?? null) : connectionId,
    mode: remedy === "edit" ? "edit" : null,
    ...(remedy !== "identity" && returnConnection ? { return_connection: returnConnection } : {}),
    return_identity_connection: remedy === "identity" ? sourceConnection : null,
  };
}

function startTrustReview(connectionId: string) {
  const inspect = document.getElementById(`ssh-observe-${connectionId}`);
  const control = inspect ?? document.getElementById("ssh-edit-resource");
  control?.scrollIntoView?.({ block: "center" });
  control?.focus({ preventScroll: true });
  inspect?.click();
}
