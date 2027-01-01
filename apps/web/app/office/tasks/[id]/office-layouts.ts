import {
  CENTER_GROUP,
  RIGHT_TOP_GROUP,
  RIGHT_BOTTOM_GROUP,
  panel,
} from "@/lib/state/layout-manager/constants";
import type { LayoutState } from "@/lib/state/layout-manager/types";

export const OFFICE_MOBILE_PANELS = ["chat", "files", "changes", "terminal-default"] as const;
export type OfficeMobilePanel = (typeof OFFICE_MOBILE_PANELS)[number];

export const OFFICE_MOBILE_PANEL_LABEL_KEYS: Record<OfficeMobilePanel, string> = {
  chat: "task:chat",
  files: "task:panelFiles",
  changes: "task:panelChanges",
  "terminal-default": "task:terminal",
};

export function isOfficeMobilePanel(panelId: string): panelId is OfficeMobilePanel {
  return (OFFICE_MOBILE_PANELS as readonly string[]).includes(panelId);
}

export function officeMobileLayout(): LayoutState {
  return {
    columns: [
      {
        id: "center",
        groups: [
          {
            id: CENTER_GROUP,
            panels: OFFICE_MOBILE_PANELS.map((panelId) => panel(panelId)),
          },
        ],
      },
    ],
  };
}

export function officeLayout(): LayoutState {
  return {
    columns: [
      {
        id: "center",
        groups: [{ id: CENTER_GROUP, panels: [panel("chat")] }],
      },
      {
        id: "right",
        pinned: true,
        width: 350,
        groups: [
          { id: RIGHT_TOP_GROUP, panels: [panel("files"), panel("changes")] },
          { id: RIGHT_BOTTOM_GROUP, panels: [panel("terminal-default")] },
        ],
      },
    ],
  };
}
