"use client";

import { DockviewDefaultTab, type IDockviewPanelHeaderProps } from "dockview-react";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuTrigger,
} from "@kandev/ui/context-menu";
import { useTabMaximizeOnDoubleClick } from "./use-tab-maximize";
import { useTabContextActions } from "./use-tab-context-actions";
import { useTranslation } from "react-i18next";

/** An item in the tab right-click context menu.
 *  Items are ephemeral — not serialized to the saved layout. */
export type TabContextMenuItem = {
  label: string;
  onSelect: () => void;
  disabled?: boolean;
};

/** Params shape that panels can use to inject context menu items. */
export type TabContextMenuParams = {
  contextMenuItems?: TabContextMenuItem[];
};

/** Default tab component — wraps DockviewDefaultTab with a right-click menu.
 *  Always provides "Close" and "Close Others". Panels may inject additional
 *  items via props.params.contextMenuItems. */
export function ContextMenuTab(props: IDockviewPanelHeaderProps) {
  const { t } = useTranslation();
  const { api, containerApi } = props;
  const onDoubleClick = useTabMaximizeOnDoubleClick(api);
  const { handleClose, handleCloseOthers } = useTabContextActions(api, containerApi);
  const params = props.params as { workId?: unknown } | undefined;
  const workloadId = typeof params?.workId === "string" ? params.workId : undefined;
  const isBackgroundWorkDetail = api.component === "background-work" && Boolean(workloadId);

  const extraItems: TabContextMenuItem[] =
    (props.params as TabContextMenuParams | undefined)?.contextMenuItems ?? [];

  return (
    <ContextMenu>
      <ContextMenuTrigger
        className="flex h-full min-w-0 cursor-pointer select-none items-center"
        onDoubleClick={onDoubleClick}
        data-tab-kind={isBackgroundWorkDetail ? "background-work-detail" : undefined}
        data-workload-id={isBackgroundWorkDetail ? workloadId : undefined}
        data-testid={isBackgroundWorkDetail ? "background-work-tab" : undefined}
      >
        <DockviewDefaultTab {...props} />
      </ContextMenuTrigger>
      <ContextMenuContent>
        {extraItems.map((item) => (
          <ContextMenuItem
            key={item.label}
            className="cursor-pointer"
            onSelect={item.onSelect}
            disabled={item.disabled}
          >
            {item.label}
          </ContextMenuItem>
        ))}
        <ContextMenuItem className="cursor-pointer" onSelect={handleClose}>
          {t("task:close")}
        </ContextMenuItem>
        <ContextMenuItem className="cursor-pointer" onSelect={handleCloseOthers}>
          {t("task:closeOthers")}
        </ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>
  );
}
