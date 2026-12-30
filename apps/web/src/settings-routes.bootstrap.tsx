import { useEffect, useRef, useState, type ReactNode } from "react";
import { useAppStoreApi } from "@/components/state-provider";
import { loadSettingsInitialState } from "./settings-routes.initial-state";
import {
  SettingsWorkspaceCatalogue,
  type SettingsWorkspaceCatalogueStatus,
} from "@/components/settings/settings-workspace-catalogue";

export function SettingsRouteBootstrap({
  pathname,
  children,
}: {
  pathname: string;
  children?: ReactNode;
}) {
  const store = useAppStoreApi();
  const bootstrappedRef = useRef(false);
  const [status, setStatus] = useState<SettingsWorkspaceCatalogueStatus>("loading");
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (bootstrappedRef.current) return;
    bootstrappedRef.current = true;
    let cancelled = false;

    async function bootstrap() {
      let initialState;
      let workspaceItems;
      do {
        workspaceItems = store.getState().workspaces.items;
        initialState = await loadSettingsInitialState(
          () => store.getState().agentProfiles.version,
          () => store.getState().workspaces.activeId,
        );
        // A workspace mutation supersedes the in-flight list snapshot.
      } while (!cancelled && workspaceItems !== store.getState().workspaces.items);
      if (cancelled || Object.keys(initialState).length === 0) return;
      const desiredWorkspaceId = initialState.workspaces?.activeId ?? null;
      const workspaceBeforeHydration = store.getState().workspaces.activeId;
      // Routing the actual switch through `setActiveWorkspace` (rather than
      // letting `hydrate` overwrite `activeId` directly) keeps
      // `activeIdRevision` accurate for consumers that key staleness off it,
      // such as the Failed-inbox cache.
      store.getState().hydrate(
        initialState.workspaces
          ? {
              ...initialState,
              workspaces: { ...initialState.workspaces, activeId: workspaceBeforeHydration },
            }
          : initialState,
      );
      if (initialState.workspaces && desiredWorkspaceId !== workspaceBeforeHydration) {
        store.getState().setActiveWorkspace(desiredWorkspaceId);
      }
      setStatus(initialState.workspaces ? "ready" : "error");
    }

    void bootstrap();
    return () => {
      cancelled = true;
      bootstrappedRef.current = false;
    };
  }, [attempt, pathname, store]);

  return (
    <SettingsWorkspaceCatalogue.Provider
      value={{
        status,
        retry() {
          setStatus("loading");
          setAttempt((previous) => previous + 1);
        },
      }}
    >
      {children}
    </SettingsWorkspaceCatalogue.Provider>
  );
}
