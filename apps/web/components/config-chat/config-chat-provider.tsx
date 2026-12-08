"use client";

import { useState, useSyncExternalStore } from "react";
import { usePathname } from "@/lib/routing/client-router";
import { ConfigChatFloatingActionsContext } from "@/components/shared/config-chat-floating-actions-host";
import { useAppStore } from "@/components/state-provider";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import { ConfigChatHeaderActionContext } from "./config-chat-header-action";
import { ConfigChatPanel } from "./config-chat-panel";

// SSR-safe client mount detection without useEffect setState
const emptySubscribe = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;

function useIsMounted() {
  return useSyncExternalStore(emptySubscribe, getClientSnapshot, getServerSnapshot);
}

/**
 * Global provider for Config Chat functionality.
 * Renders the Settings FAB and floating configuration chat.
 * Other pages use the command panel (Cmd+K -> "Configuration Chat").
 */
export function ConfigChatProvider({ children }: { children: React.ReactNode }) {
  const activeWorkspace = useAppStore((s) => s.workspaces.activeId);
  const mounted = useIsMounted();
  const pathname = usePathname();
  const isSettingsPage = pathname.startsWith("/settings");
  const [floatingActionsHost, setFloatingActionsHost] = useState<HTMLElement | null>(null);
  const [headerActionHost, setHeaderActionHost] = useState<HTMLElement | null>(null);

  // Preload agent profiles so they're available when config chat is opened
  useSettingsData(true);

  return (
    <ConfigChatHeaderActionContext.Provider value={{ headerActionHost, setHeaderActionHost }}>
      <ConfigChatFloatingActionsContext.Provider value={floatingActionsHost}>
        {children}
        {mounted && activeWorkspace && isSettingsPage && (
          <ConfigChatPanel
            workspaceId={activeWorkspace}
            setFloatingActionsHost={setFloatingActionsHost}
          />
        )}
      </ConfigChatFloatingActionsContext.Provider>
    </ConfigChatHeaderActionContext.Provider>
  );
}
