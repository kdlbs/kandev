import {
  createContext,
  lazy,
  Suspense,
  useCallback,
  useContext,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { hasVisibleNewTask } from "@/lib/sidebar/mobile-layout";
import { createPortal } from "react-dom";
import { Drawer } from "@kandev/ui/drawer";
import {
  TaskArchivedProvider,
  useArchivedTaskState,
} from "@/components/task/task-archived-context";
import {
  PortForwardingVisibilityContextProvider,
  type PortForwardingVisibility,
} from "@/components/task/port-forwarding-visibility-provider";
import { useAppStore } from "@/components/state-provider";
import type { TaskSheetSelectionController } from "@/components/task/mobile/session-task-switcher-sheet-selection";

const TaskSidebar = lazy(() =>
  import("@/components/task/mobile/session-task-switcher-sheet").then((m) => ({
    default: m.SessionTaskSwitcherSheet,
  })),
);

type Outlet = {
  element: HTMLDivElement;
  close: () => void;
  navigate: (taskId: string, sessionId?: string) => void;
  selection?: TaskSheetSelectionController | null;
  archivedState?: ReturnType<typeof useArchivedTaskState>;
  portForwarding?: PortForwardingVisibility;
  listContext?: boolean;
};
const Context = createContext<(outlet: Outlet | null) => void>(() => {});
export const useMobileTaskNavigationOutlet = () => useContext(Context);

/** Task action dialogs outlive the menu portal and responsive page headers. */
export function MobileTaskNavigationProvider({ children }: { children: ReactNode }) {
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const showInlineNewTask = useAppStore((state) => {
    const id = state.workspaces.activeId;
    return !hasVisibleNewTask(id ? state.userSettings.sidebarLayoutsByWorkspace?.[id] : undefined);
  });
  const workflowId = useAppStore((s) => s.workflows.activeId);
  const [outlet, setOutlet] = useState<Outlet | null>(null);
  const configuration = useRef<Outlet | null>(null);
  const [requested, setRequested] = useState(false);
  const register = useCallback((next: Outlet | null) => {
    setOutlet(next);
    if (next) {
      configuration.current = next;
      setRequested(true);
    }
  }, []);
  return (
    <Context.Provider value={register}>
      {children}
      {requested && workspaceId && (
        <Suspense fallback={null}>
          <TaskArchivedProvider
            value={configuration.current?.archivedState ?? { isArchived: false }}
          >
            <PortForwardingVisibilityContextProvider
              value={configuration.current?.portForwarding ?? null}
            >
              <TaskSidebar
                key={workspaceId}
                workspaceId={workspaceId}
                workflowId={workflowId}
                open={!!outlet}
                onOpenChange={(open) => {
                  if (!open) configuration.current?.close();
                }}
                navigate={configuration.current?.navigate}
                selection={configuration.current?.selection ?? undefined}
                presentation="drawer"
                showInlineNewTask={showInlineNewTask}
                showViewManagementActions={!configuration.current?.listContext}
                initiallyExpanded={!configuration.current?.listContext}
                renderInline={(body) =>
                  outlet
                    ? createPortal(
                        <Drawer open modal={false}>
                          {body}
                        </Drawer>,
                        outlet.element,
                      )
                    : null
                }
              />
            </PortForwardingVisibilityContextProvider>
          </TaskArchivedProvider>
        </Suspense>
      )}
    </Context.Provider>
  );
}
