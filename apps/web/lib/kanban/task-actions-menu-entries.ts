import {
  buildArchiveEntry,
  buildGroupedMenuEntries,
  buildDeleteEntry,
  resolvePluginMenuContext,
  buildUnarchiveEntry,
  type KanbanCardMenuEntry,
} from "@/components/kanban-card-menu-items";
import { buildKanbanCardMenuEntries } from "@/components/kanban-card-menu-builder";
import { buildPrimaryPluginEntries } from "@/components/plugins/task-menu-actions";
import type { BuildKanbanCardMenuEntriesArgs } from "@/components/kanban-card-menu-items";

/**
 * `normal`: the subject is not archived and its board row is resolved, so
 * the full card entry set applies. `archived`: the board excludes archived
 * tasks, so this is a detail-surface-only branch the card has none to
 * inherit from. `unresolved-row`: the subject's board row cannot be found,
 * so only identifier-only entries are available.
 */
export type TaskActionsMenuTier = "normal" | "archived" | "unresolved-row";

export function buildTaskActionsMenuEntries(
  tier: TaskActionsMenuTier,
  args: BuildKanbanCardMenuEntriesArgs,
): KanbanCardMenuEntry[] {
  if (tier === "archived") return buildArchivedTaskActionsMenuEntries(args);
  if (tier === "unresolved-row") return buildUnresolvedRowTaskActionsMenuEntries(args);
  // `forceFlatEdit` is forced here, so any entries built for the card must not be reused: their
  // `Edit` entry may be the submenu this tier exists to suppress.
  return buildKanbanCardMenuEntries({ ...args, forceFlatEdit: true, pluginEntries: undefined });
}

function buildArchivedTaskActionsMenuEntries({
  disabled,
  isDeleting,
  isUnarchiving,
  onUnarchive,
  onDelete,
  pluginMenuContext,
}: BuildKanbanCardMenuEntriesArgs): KanbanCardMenuEntry[] {
  const isProcessing = Boolean(disabled || isDeleting || isUnarchiving);
  const pluginEntries = buildPrimaryPluginEntries({
    disabled: isProcessing,
    context: resolvePluginMenuContext(pluginMenuContext),
  });
  return buildGroupedMenuEntries([
    { key: "plugins", entries: pluginEntries },
    {
      key: "remove",
      entries: [
        buildUnarchiveEntry({ isUnarchiving, isProcessing, onUnarchive }),
        buildDeleteEntry({ isDeleting, isProcessing, onDelete }),
      ],
    },
  ]);
}

function buildUnresolvedRowTaskActionsMenuEntries({
  disabled,
  isDeleting,
  isArchiving,
  onArchive,
  onDelete,
  pluginMenuContext,
}: BuildKanbanCardMenuEntriesArgs): KanbanCardMenuEntry[] {
  const isProcessing = Boolean(disabled || isDeleting || isArchiving);
  return buildGroupedMenuEntries([
    {
      key: "plugins",
      entries: buildPrimaryPluginEntries({
        disabled: isProcessing,
        context: resolvePluginMenuContext(pluginMenuContext),
      }),
    },
    {
      key: "remove",
      entries: [
        buildArchiveEntry({ isArchiving, isProcessing, onArchive }),
        buildDeleteEntry({ isDeleting, isProcessing, onDelete }),
      ],
    },
  ]);
}
