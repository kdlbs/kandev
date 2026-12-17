import type { CSSProperties } from "react";
import { useTranslation } from "react-i18next";

import { MobileTaskNavigationProvider } from "@/components/navigation/mobile-task-navigation-provider";
import { AppSidebar } from "@/components/app-sidebar/app-sidebar";
import { AgentProjectDialogProvider } from "@/components/agent-projects/agent-project-dialog-provider";
import { AppStatusSurfaceProvider } from "@/components/app-status-bar/app-status-surface-provider";
import { CommandPanel } from "@/components/command-panel";
import { ConfigChatProvider } from "@/components/config-chat/config-chat-provider";
import { DiffWorkerPoolProvider } from "@/components/diff-worker-pool-provider";
import { DesktopCommandHost } from "@/components/desktop-command-host";
import { GlobalCommands } from "@/components/global-commands";
import { LogBufferBridge } from "@/components/log-buffer-bridge";
import { PluginModalHost } from "@/components/plugins/plugin-modal-host";
import { QuickChatProvider } from "@/components/quick-chat/quick-chat-provider";
import { RecentTaskSwitcher } from "@/components/task/recent-task-switcher";
import { TaskWorkspaceMoveHost } from "@/components/task/task-workspace-move-host";
import { SessionFailureToastBridge } from "@/components/session-failure-toast-bridge";
import { TaskDeletedToastBridge } from "@/components/task-deleted-toast-bridge";
import { UpdateAvailableToastBridge } from "@/components/update-available-toast-bridge";
import { SidebarViewsSyncBridge } from "@/components/sidebar-views-sync-bridge";
import { SettingsNavigationProvider } from "@/components/settings/settings-navigation-provider";
import { WorkspaceCopilotHost } from "@/app/coordinator/copilot/workspace-copilot-host";
import { CoordinatorCopilotResetBridge } from "@/components/coordinator-copilot-reset-bridge";
import { ThemeProvider } from "@/components/theme-provider";
import { ToastProvider } from "@/components/toast-provider";
import { WorkspaceScopeProvider } from "@/components/workspace-scope-provider";
import { IntegratedControlProvider } from "@/components/integrated-control/integrated-control-provider";
import { WebSocketConnector } from "@/components/ws-connector";
import { NeedsYouInboxBridge } from "@/components/needs-you-inbox/needs-you-inbox-bridge";
import { WorkspaceRunningCountsBridge } from "@/components/workspace-running-counts-bridge";
import { useWindowControlsOverlay } from "@/hooks/use-window-controls-overlay";
import { useTaskColorMigration } from "@/hooks/use-task-color-migration";
import { CommandRegistryProvider } from "@/lib/commands/command-registry";
import { I18nProvider } from "@/lib/i18n/provider";
import { Toaster as SonnerToaster } from "@kandev/ui/sonner";
import { TooltipProvider } from "@kandev/ui/tooltip";

type AppShellProps = {
  children: React.ReactNode;
};

/**
 * sonner names its toast region `Notifications alt+T` by default — copy a
 * screen-reader user hears on every screen, and the last un-migrated
 * `aria-label` the pseudo-coverage oracle reported.
 *
 * Deliberately its own component rather than a `t()` call in `AppShell`:
 * `<I18nProvider>` is mounted BY `AppShell`, so `AppShell`'s own render runs
 * outside the provider and would not re-render on a locale switch.
 */
function AppToaster() {
  const { t } = useTranslation();
  return (
    <SonnerToaster
      richColors
      position="top-right"
      containerAriaLabel={t("common:toastRegionLabel")}
    />
  );
}

export function AppShell({ children }: AppShellProps) {
  useTaskColorMigration();

  const titlebar = useWindowControlsOverlay();
  const shellStyle = {
    "--titlebar-area-x": `${titlebar.x}px`,
    "--titlebar-area-y": `${titlebar.y}px`,
    "--titlebar-area-width": `${titlebar.width}px`,
    "--titlebar-area-height": `${titlebar.height}px`,
  } as CSSProperties;

  return (
    <I18nProvider>
      <ThemeProvider>
        <DiffWorkerPoolProvider>
          <TooltipProvider>
            <ToastProvider>
              <AppToaster />
              <PluginModalHost />
              <SessionFailureToastBridge />
              <TaskDeletedToastBridge />
              <UpdateAvailableToastBridge />
              <SidebarViewsSyncBridge />
              <CoordinatorCopilotResetBridge />
              <LogBufferBridge />
              <CommandRegistryProvider>
                <DesktopCommandHost />
                <WebSocketConnector />
                <NeedsYouInboxBridge />
                <WorkspaceRunningCountsBridge />
                <GlobalCommands />
                <CommandPanel />
                <RecentTaskSwitcher />
                <TaskWorkspaceMoveHost />
                <ConfigChatProvider>
                  <QuickChatProvider>
                    {/* The one scope for the whole app: everything below follows
                        the active workspace, and Office-vs-kanban chrome comes
                        from it rather than from the URL. */}
                    <WorkspaceScopeProvider>
                      <IntegratedControlProvider>
                        <SettingsNavigationProvider>
                          <AgentProjectDialogProvider>
                            <div
                              className="flex h-dvh min-h-0 w-full overflow-hidden"
                              data-testid="app-shell"
                              data-window-controls-overlay={titlebar.visible ? "visible" : "hidden"}
                              data-macos-tauri-overlay={
                                titlebar.macTauriOverlay ? "true" : undefined
                              }
                              style={shellStyle}
                            >
                              <AppSidebar />
                              <AppStatusSurfaceProvider>
                                <MobileTaskNavigationProvider>
                                  <WorkspaceCopilotHost>
                                    <main className="flex min-h-0 min-w-0 flex-1 flex-col">
                                      {children}
                                    </main>
                                  </WorkspaceCopilotHost>
                                </MobileTaskNavigationProvider>
                              </AppStatusSurfaceProvider>
                            </div>
                          </AgentProjectDialogProvider>
                        </SettingsNavigationProvider>
                      </IntegratedControlProvider>
                    </WorkspaceScopeProvider>
                  </QuickChatProvider>
                </ConfigChatProvider>
              </CommandRegistryProvider>
            </ToastProvider>
          </TooltipProvider>
        </DiffWorkerPoolProvider>
      </ThemeProvider>
    </I18nProvider>
  );
}
