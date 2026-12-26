/** Pure helpers for the multi-select workflow and repository filters. */

export function normalizeIds(ids: readonly string[]): string[] {
  return Array.from(new Set(ids.map((id) => id.trim()).filter(Boolean))).sort();
}

export function sameIdSet(a: readonly string[], b: readonly string[]): boolean {
  return normalizeIds(a).join("\0") === normalizeIds(b).join("\0");
}

/**
 * Selected IDs that exist in the option list. While the list is not
 * authoritative (`undefined`) every selected ID counts as given. A nonempty
 * selection that resolves to nothing acts as empty.
 */
export function resolveSelection(
  ids: readonly string[],
  optionIds: readonly string[] | undefined,
): string[] {
  if (!optionIds) return [...ids];
  const known = new Set(optionIds);
  return ids.filter((id) => known.has(id));
}

/** Selections belong to the workspace they were stored under. */
export function scopedSelection(
  ids: readonly string[],
  selectionWorkspaceId: string | null,
  activeWorkspaceId: string | null,
): string[] {
  if (selectionWorkspaceId && activeWorkspaceId && selectionWorkspaceId !== activeWorkspaceId) {
    return [];
  }
  return [...ids];
}

/**
 * The selection the app displays: a route `workflowId` naming a workspace
 * workflow (or any ID while metadata is not loaded) overrides the persisted set.
 */
export function effectiveWorkflowSelection(
  routeWorkflowId: string | null,
  persistedIds: readonly string[],
  workspaceWorkflowIds: readonly string[] | undefined,
): string[] {
  if (
    routeWorkflowId &&
    (!workspaceWorkflowIds || workspaceWorkflowIds.includes(routeWorkflowId))
  ) {
    return [routeWorkflowId];
  }
  return [...persistedIds];
}

/**
 * The selection the board renders: route override or persisted set, scoped to
 * the active workspace and resolved against that workspace's workflows.
 */
export function resolveBoardSelection(input: {
  routeWorkflowId: string | null;
  persistedIds: readonly string[];
  selectionWorkspaceId: string | null;
  activeWorkspaceId: string | null;
  /** The active workspace's workflow IDs, or undefined while that list is not authoritative. */
  workspaceWorkflowIds: readonly string[] | undefined;
}): string[] {
  const selection = effectiveWorkflowSelection(
    input.routeWorkflowId,
    scopedSelection(input.persistedIds, input.selectionWorkspaceId, input.activeWorkspaceId),
    input.workspaceWorkflowIds,
  );
  return resolveSelection(selection, input.workspaceWorkflowIds);
}

export function toggleId(ids: readonly string[], id: string): string[] {
  return ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id];
}

/**
 * Writes the reordered subset sequence into the positions the subset occupied
 * in the full order, leaving every other ID in place. IDs of the dragged
 * sequence that no longer exist are ignored.
 */
export function mergeSubsetOrder(
  fullOrder: readonly string[],
  draggedSubset: readonly string[],
): string[] {
  const present = new Set(fullOrder);
  const subset = draggedSubset.filter((id) => present.has(id));
  const subsetSet = new Set(subset);
  let next = 0;
  return fullOrder.map((id) => (subsetSet.has(id) ? subset[next++] : id));
}

/** Focused workflow derived from the resolved selection: the sole ID, else null. */
export function focusedWorkflowId(resolvedIds: readonly string[]): string | null {
  return resolvedIds.length === 1 ? resolvedIds[0] : null;
}
