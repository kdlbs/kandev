import type { DockviewApi } from "dockview-react";
import { CENTER_GROUP, isCenterCandidateGroupId } from "./layout-manager";

const RESTORED_SESSION_ANCHOR_IDS = ["plan"];

export function findRestoredSessionGroup(
  api: DockviewApi,
): DockviewApi["groups"][number] | undefined {
  const canonicalCenter = api.groups.find((group) => group.id === CENTER_GROUP);
  if (canonicalCenter) return canonicalCenter;

  for (const panelId of RESTORED_SESSION_ANCHOR_IDS) {
    const group = api.getPanel(panelId)?.group;
    if (group && isCenterCandidateGroupId(group.id)) return group;
  }

  return api.groups.find((group) => isCenterCandidateGroupId(group.id));
}

/** The tab slot after the last Agent tab, preferring the centre group's tabs. */
export function slotAfterSessionTabs(
  api: DockviewApi,
  excluded: DockviewApi["panels"] = [],
): { groupId: string; index: number } | null {
  const sessionTabs = api.panels.filter(
    (panel) => panel.id.startsWith("session:") && !excluded.includes(panel),
  );
  const centerGroupId = findRestoredSessionGroup(api)?.id;
  const group = (
    sessionTabs.find((panel) => panel.group.id === centerGroupId) ?? sessionTabs.at(-1)
  )?.group;
  if (!group) return null;
  const lastIndex = Math.max(...sessionTabs.map((panel) => group.panels.indexOf(panel)));
  return { groupId: group.id, index: lastIndex + 1 };
}
