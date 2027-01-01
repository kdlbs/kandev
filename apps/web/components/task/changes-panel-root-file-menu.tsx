"use client";

import {
  createContext,
  Fragment,
  useContext,
  useEffect,
  useRef,
  useState,
  type ComponentType,
  type ReactElement,
  type ReactNode,
} from "react";
import type { TFunction } from "i18next";
import {
  IconArrowRight,
  IconCopy,
  IconDownload,
  IconFile,
  IconFold,
  IconFoldDown,
  IconTrash,
} from "@tabler/icons-react";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "@kandev/ui/context-menu";
import { cn } from "@/lib/utils";

export type RootFileMenuAction = {
  key: string;
  label: string;
  icon: ReactNode;
  onSelect: () => void;
  separatorBefore?: boolean;
  destructive?: boolean;
  /** Run once the menu has closed, so a popover it opens can keep focus. */
  afterClose?: boolean;
};

export type RootPathCopy = {
  workspacePath: string;
  copy: (path: string) => void;
};

function copyPathActions(path: string, paths: RootPathCopy, t: TFunction): RootFileMenuAction[] {
  const root = paths.workspacePath.replace(/\/+$/, "");
  const relative: RootFileMenuAction = {
    key: "copy-relative",
    label: t("task:rootCopyRelativePath"),
    icon: <IconCopy />,
    onSelect: () => paths.copy(path),
  };
  if (!root) return [relative];
  return [
    relative,
    {
      key: "copy-full",
      label: t("task:rootCopyFullPath"),
      icon: <IconCopy />,
      onSelect: () => paths.copy(`${root}/${path}`),
    },
  ];
}

export function rootFileActions(
  path: string,
  handlers: {
    paths: RootPathCopy;
    onOpen: () => void;
    onDownload: () => void;
    onMove?: () => void;
    onDelete: () => void;
  },
  t: TFunction,
): RootFileMenuAction[] {
  const actions: RootFileMenuAction[] = [
    {
      key: "open",
      label: t("task:openWorkspaceRootFile"),
      icon: <IconFile />,
      onSelect: handlers.onOpen,
    },
    ...copyPathActions(path, handlers.paths, t),
    {
      key: "download",
      label: t("task:download"),
      icon: <IconDownload />,
      onSelect: handlers.onDownload,
    },
  ];
  if (handlers.onMove) {
    actions.push({
      key: "move",
      label: t("task:moveToRepository"),
      icon: <IconArrowRight />,
      onSelect: handlers.onMove,
      separatorBefore: true,
    });
  }
  actions.push({
    key: "delete",
    label: t("task:delete"),
    icon: <IconTrash />,
    onSelect: handlers.onDelete,
    separatorBefore: true,
    destructive: true,
    afterClose: true,
  });
  return actions;
}

export function rootFolderActions(
  path: string,
  { paths, expanded, onToggle }: { paths: RootPathCopy; expanded: boolean; onToggle: () => void },
  t: TFunction,
): RootFileMenuAction[] {
  return [
    ...copyPathActions(path, paths, t),
    {
      key: "toggle",
      label: expanded ? t("task:collapse") : t("task:expand"),
      icon: expanded ? <IconFold /> : <IconFoldDown />,
      onSelect: onToggle,
      separatorBefore: true,
    },
  ];
}

export function rootGroupActions(
  {
    paths,
    onExpandAll,
    onCollapseAll,
  }: { paths: RootPathCopy; onExpandAll?: () => void; onCollapseAll?: () => void },
  t: TFunction,
): RootFileMenuAction[] {
  const actions: RootFileMenuAction[] = [];
  if (paths.workspacePath) {
    actions.push({
      key: "copy-workspace",
      label: t("task:copyWorkspacePath"),
      icon: <IconCopy />,
      onSelect: () => paths.copy(paths.workspacePath),
    });
  }
  if (onExpandAll && onCollapseAll) {
    actions.push(
      {
        key: "expand-all",
        label: t("task:turnChangesExpandAll"),
        icon: <IconFoldDown />,
        onSelect: onExpandAll,
        separatorBefore: actions.length > 0,
      },
      {
        key: "collapse-all",
        label: t("task:turnChangesCollapseAll"),
        icon: <IconFold />,
        onSelect: onCollapseAll,
      },
    );
  }
  return actions;
}

type MenuItemProps = {
  children: ReactNode;
  className?: string;
  variant?: "default" | "destructive";
  onSelect?: () => void;
};

/** Defers `afterClose` actions to the menu's close-autofocus step. */
export function useRootMenuSelection() {
  const pending = useRef<(() => void) | null>(null);
  return {
    select: (action: RootFileMenuAction) => {
      if (action.afterClose) pending.current = action.onSelect;
      else action.onSelect();
    },
    onCloseAutoFocus: (event: Event) => {
      const run = pending.current;
      if (!run) return;
      pending.current = null;
      event.preventDefault();
      run();
    },
  };
}

/**
 * Renders the same actions in a context menu or a dropdown menu. Menus mount their
 * content on open, so `getActions` keeps large listings from building every row's list.
 */
export function RootMenuActionItems({
  getActions,
  Item,
  Separator,
  touchMode,
  onSelect,
}: {
  getActions: () => RootFileMenuAction[];
  Item: ComponentType<MenuItemProps>;
  Separator: ComponentType;
  touchMode: boolean;
  onSelect: (action: RootFileMenuAction) => void;
}) {
  return getActions().map((action) => (
    <Fragment key={action.key}>
      {action.separatorBefore && <Separator />}
      <Item
        className={cn("cursor-pointer", touchMode && "min-h-11")}
        variant={action.destructive ? "destructive" : "default"}
        onSelect={() => onSelect(action)}
      >
        {action.icon}
        {action.label}
      </Item>
    </Fragment>
  ));
}

type RootMenuTarget = { getActions: () => RootFileMenuAction[]; element: HTMLElement };

const RootMenuTargetContext = createContext<(target: RootMenuTarget | null) => void>(() => {});

/** Row props that make the shared context menu show this row's actions. */
export function useRootMenuTarget(getActions: () => RootFileMenuAction[]) {
  const setTarget = useContext(RootMenuTargetContext);
  const claim = (event: { currentTarget: HTMLElement }) =>
    setTarget({ getActions, element: event.currentTarget });
  return { onContextMenu: claim, onPointerDown: claim };
}

/**
 * One context menu for the whole group. A menu per row is too slow to mount for a full
 * listing. Rows claim the menu as the event bubbles; elsewhere it shows the group's actions.
 */
export function RootFilesContextMenu({
  groupActions,
  touchMode,
  children,
}: {
  groupActions: RootFileMenuAction[];
  touchMode: boolean;
  children: ReactElement;
}) {
  const [open, setOpen] = useState(false);
  const [target, setTarget] = useState<RootMenuTarget | null>(null);
  const selection = useRootMenuSelection();
  const element = target?.element;
  useEffect(() => {
    if (!open || !element) return;
    element.dataset.state = "open";
    return () => {
      delete element.dataset.state;
    };
  }, [element, open]);
  const resetTarget = () => setTarget(null);

  return (
    <RootMenuTargetContext.Provider value={setTarget}>
      <ContextMenu onOpenChange={setOpen}>
        <ContextMenuTrigger
          asChild
          onContextMenuCapture={resetTarget}
          onPointerDownCapture={resetTarget}
        >
          {children}
        </ContextMenuTrigger>
        {(target || groupActions.length > 0) && (
          <ContextMenuContent
            // Without an exit animation the menu unmounts at once, so it cannot swallow the next
            // right-click or reopen with the previous row's content.
            className="w-56 max-w-[calc(100vw-1rem)] data-closed:animate-none!"
            data-testid="workspace-root-files-context-menu"
            onCloseAutoFocus={selection.onCloseAutoFocus}
          >
            <RootMenuActionItems
              getActions={target?.getActions ?? (() => groupActions)}
              Item={ContextMenuItem}
              Separator={ContextMenuSeparator}
              touchMode={touchMode}
              onSelect={selection.select}
            />
          </ContextMenuContent>
        )}
      </ContextMenu>
    </RootMenuTargetContext.Provider>
  );
}
