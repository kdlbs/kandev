"use client";

import { useEffect, useLayoutEffect } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useWebSocketClient } from "@/lib/ws/connection";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { startUI, stopUI, refreshUI } from "./ui-only";
import { buildHostApi } from "./host-api";
import { bootPlugins } from "./boot";
import { ChatCardBridge } from "./chat-card-bridge";
import type { ActivePlugin } from "./types";
import type { SidebarGroupingProvider } from "@kdlbs/plugin-sdk";
import { sidebarTaskPageScope } from "@/lib/sidebar/sidebar-task-page-cache";
import {
  reconcileSidebarGroupingCatalogScope,
  refreshSidebarGroupingCatalog,
} from "./sidebar-grouping-catalog";
import { pluginRegistry } from "./registry";

type PluginBootBridgeProps = {
  plugins?: ActivePlugin[];
  sidebarGroupings?: readonly SidebarGroupingProvider[];
};

/**
 * Mounted once at the app root (inside `StateProvider`, see `src/main.tsx`).
 * Triggers `bootPlugins` as soon as the store + boot payload plugins are
 * available. Renders nothing — `bootPlugins` itself guards against
 * double-loading a store that has already booted, so repeated effect runs
 * (StrictMode double-invoke, re-renders) are safe no-ops.
 */
export function PluginBootBridge({ plugins, sidebarGroupings }: PluginBootBridgeProps) {
  const store = useAppStoreApi();
  const connectionStatus = useAppStore((state) => state.connection.status);
  const scope = useAppStore(sidebarTaskPageScope);
  const admin = useIsAdmin();
  const workbenchEnabled = useFeature("workbench");
  const client = useWebSocketClient();
  const authenticated = useAppStore((s) => s.auth.mode === "disabled" || s.auth.authenticated);
  const account = useAppStore((s) => s.auth.user?.id);
  useLayoutEffect(() => {
    if (!workbenchEnabled || !authenticated || connectionStatus !== "connected") return;
    startUI((id) => buildHostApi(id, store), admin);
    const event = "plugin.ui_only_changed";
    const refresh = () => void refreshUI();
    const unsubscribe = client?.on(event, refresh);
    window.addEventListener(event, refresh);
    window.addEventListener("focus", refresh);
    return () => {
      unsubscribe?.();
      window.removeEventListener(event, refresh);
      window.removeEventListener("focus", refresh);
      stopUI();
    };
  }, [store, admin, client, authenticated, account, connectionStatus, workbenchEnabled]);

  useEffect(() => {
    bootPlugins({ plugins, sidebarGroupings }, store);
  }, [plugins, sidebarGroupings, store]);

  useEffect(() => {
    reconcileSidebarGroupingCatalogScope(store);
    if (connectionStatus !== "connected") return;
    pluginRegistry.invalidateSidebarGroupings();
    void refreshSidebarGroupingCatalog(store);
  }, [connectionStatus, scope, store]);

  return workbenchEnabled ? <ChatCardBridge /> : null;
}
