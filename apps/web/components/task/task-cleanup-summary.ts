// Executor types match models.ExecutorType in apps/backend/internal/task/models/models.go.
import { t } from "@/lib/i18n";
import type { WorkspaceMode } from "@/lib/kanban/map-task";
import type { TaskDeletePreflightScope } from "@/lib/api/domains/kanban-api";

export type CleanupSummary = {
  effects: string[];
  notes: string[];
};

export type CleanupSummaryOptions = {
  sharesParentWorkspace?: boolean;
  scope?: TaskDeletePreflightScope;
  suppressFolderNote?: boolean;
};

export function cleanupSharesParentWorkspace(
  workspaceMode: WorkspaceMode | null | undefined,
): boolean | undefined {
  return workspaceMode == null ? undefined : workspaceMode === "inherit_parent";
}

// mock_remote is test-only and intentionally falls through to the generic effect.
type KnownExecutor =
  | "local"
  | "worktree"
  | "local_docker"
  | "remote_docker"
  | "sprites"
  | "ssh"
  | "k8s";

type CleanupCopy = {
  effectKey?: string;
  noteKey?: string;
};

/**
 * Catalog keys, not copy. The values resolve inside each public function so a
 * locale switch updates both the effect list and the supporting notes.
 */
const SINGLE_COPIES: Record<KnownExecutor, CleanupCopy> = {
  local: { noteKey: "task:cleanupSingleLocal" },
  worktree: {
    effectKey: "task:cleanupSingleWorktree",
    noteKey: "task:cleanupSingleWorktreeNote",
  },
  local_docker: {
    effectKey: "task:cleanupSingleLocalDocker",
    noteKey: "task:cleanupSingleLocalDockerNote",
  },
  remote_docker: { effectKey: "task:cleanupSingleRemoteDocker" },
  sprites: { effectKey: "task:cleanupSingleSprites" },
  ssh: {
    effectKey: "task:cleanupSingleSsh",
    noteKey: "task:cleanupSingleSshNote",
  },
  k8s: { effectKey: "task:cleanupSingleKubernetes" },
};

const GENERIC_EFFECT_KEY = "task:cleanupAgentSessionsStopped";
const INHERITED_PARENT_WORKSPACE_NOTE_KEY = "task:cleanupInheritedParentWorkspaceNote";
const ARCHIVE_SINGLE_WORKTREE_COPY: CleanupCopy = {
  effectKey: "task:archiveSingleWorktreeCleanup",
  noteKey: "task:archiveWorktreeBranchNote",
};

function normalize(executorType: string | null | undefined): KnownExecutor | null {
  if (!executorType) return null;
  const key = executorType.toLowerCase();
  if (Object.hasOwn(SINGLE_COPIES, key)) return key as KnownExecutor;
  return null;
}

export function hasWorktreeExecutor(executorType: string | null | undefined): boolean {
  return normalize(executorType) === "worktree";
}

function resolveCopy(copy: CleanupCopy, options?: { count: number }): CleanupSummary {
  const effects = copy.effectKey ? [t(copy.effectKey, options)] : [];
  effects.push(t(GENERIC_EFFECT_KEY));
  const notes = copy.noteKey ? [t(copy.noteKey, options)] : [];
  return { effects, notes };
}

/** Single-task variant. */
export function getCleanupSummary(
  executorType: string | null | undefined,
  options?: CleanupSummaryOptions,
): CleanupSummary {
  if (options?.sharesParentWorkspace) {
    return {
      effects: [t(GENERIC_EFFECT_KEY)],
      notes: [t(INHERITED_PARENT_WORKSPACE_NOTE_KEY)],
    };
  }
  if (options?.scope) {
    const summary = getScopedCleanupSummary(options.scope, false);
    if (!options.suppressFolderNote) appendFolderCleanupNote(summary, options.scope, false);
    appendWorktreeRemovedFoldersNote(summary, options.scope);
    return summary;
  }
  const known = normalize(executorType);
  return known
    ? resolveCopy(SINGLE_COPIES[known])
    : { effects: [t(GENERIC_EFFECT_KEY)], notes: [] };
}

/** Archive variant with local-change removal and committed-branch recovery. */
export function getArchiveCleanupSummary(executorType: string | null | undefined): CleanupSummary {
  const known = normalize(executorType);
  if (known === "worktree") return resolveCopy(ARCHIVE_SINGLE_WORKTREE_COPY);
  if (known) return resolveCopy(SINGLE_COPIES[known]);
  return { effects: [t(GENERIC_EFFECT_KEY)], notes: [] };
}

/** Catalog keys for the grouped variant. */
const BULK_COPIES: Record<KnownExecutor, CleanupCopy> = {
  local: { noteKey: "task:cleanupBulkLocal" },
  worktree: {
    effectKey: "task:cleanupBulkWorktree",
    noteKey: "task:cleanupBulkWorktreeNote",
  },
  local_docker: {
    effectKey: "task:cleanupBulkLocalDocker",
    noteKey: "task:cleanupBulkLocalDockerNote",
  },
  remote_docker: { effectKey: "task:cleanupBulkRemoteDocker" },
  sprites: { effectKey: "task:cleanupBulkSprites" },
  ssh: {
    effectKey: "task:cleanupBulkSsh",
    noteKey: "task:cleanupBulkSshNote",
  },
  k8s: { effectKey: "task:cleanupBulkKubernetes" },
};

const ARCHIVE_BULK_COPIES: Record<KnownExecutor, CleanupCopy> = {
  ...BULK_COPIES,
  worktree: {
    effectKey: "task:archiveBulkWorktreeCleanup",
    noteKey: "task:archiveWorktreeBranchNote",
  },
};

function getBulkSummary(
  executorTypes: Array<string | null | undefined>,
  copies: Record<KnownExecutor, CleanupCopy>,
): CleanupSummary {
  const counts = new Map<KnownExecutor, number>();
  for (const executorType of executorTypes) {
    const known = normalize(executorType);
    if (!known) continue;
    counts.set(known, (counts.get(known) ?? 0) + 1);
  }

  return getBulkSummaryFromCounts(counts, copies);
}

function getBulkSummaryFromCounts(
  counts: Map<KnownExecutor, number>,
  copies: Record<KnownExecutor, CleanupCopy>,
): CleanupSummary {
  const order: KnownExecutor[] = [
    "worktree",
    "local_docker",
    "remote_docker",
    "sprites",
    "ssh",
    "k8s",
    "local",
  ];
  const effects: string[] = [];
  const notes: string[] = [];
  for (const key of order) {
    const count = counts.get(key);
    if (!count) continue;
    const copy = copies[key];
    if (copy.effectKey) effects.push(t(copy.effectKey, { count }));
    if (copy.noteKey) notes.push(t(copy.noteKey, { count }));
  }
  effects.push(t(GENERIC_EFFECT_KEY));
  return { effects, notes };
}

/** Bulk delete variant. Groups known tasks by executor type and preserves display order. */
export function getBulkCleanupSummary(
  executorTypes: Array<string | null | undefined>,
  scope?: TaskDeletePreflightScope,
  options?: { suppressFolderNote?: boolean },
): CleanupSummary {
  if (!scope) return getBulkSummary(executorTypes, BULK_COPIES);
  const summary = getScopedCleanupSummary(scope, true);
  if (!options?.suppressFolderNote) appendFolderCleanupNote(summary, scope, true);
  appendWorktreeRemovedFoldersNote(summary, scope);
  return summary;
}

function getScopedCleanupSummary(scope: TaskDeletePreflightScope, bulk: boolean): CleanupSummary {
  const entries = Object.entries(scope.cleanup_executor_counts).filter(([, count]) => count > 0);
  const total = entries.reduce((sum, [, count]) => sum + count, 0);
  if (!bulk && total === 1) {
    const known = normalize(entries[0]?.[0]);
    return known
      ? resolveCopy(SINGLE_COPIES[known])
      : { effects: [t(GENERIC_EFFECT_KEY)], notes: [] };
  }
  const counts = new Map<KnownExecutor, number>();
  for (const [executorType, count] of entries) {
    const known = normalize(executorType);
    if (known) counts.set(known, count);
  }
  return getBulkSummaryFromCounts(counts, BULK_COPIES);
}

function appendFolderCleanupNote(
  summary: CleanupSummary,
  scope: TaskDeletePreflightScope,
  bulk: boolean,
): void {
  if (scope.folders.length === 0) return;
  if (bulk || scope.folder_task_count > 1) {
    summary.notes.push(
      t(
        scope.folder_task_count === 1
          ? "task:cleanupBulkFoldersKept_one"
          : "task:cleanupBulkFoldersKept_other",
        { count: scope.folder_task_count },
      ),
    );
    return;
  }
  summary.notes.push(t("task:cleanupFoldersKept"));
}

function appendWorktreeRemovedFoldersNote(
  summary: CleanupSummary,
  scope: TaskDeletePreflightScope,
): void {
  const folders = scope.worktree_removed_folders ?? [];
  const count = scope.worktree_removed_folder_count ?? folders.length;
  if (count === 0 || folders.length === 0) return;
  if (count === 1) {
    summary.notes.push(t("task:cleanupWorktreeRemovedFolder", { path: folders[0]?.local_path }));
    return;
  }
  const paths = folders.map((folder) => folder.local_path).join(", ");
  const remaining = Math.max(0, count - folders.length);
  const more = remaining > 0 ? ` ${t("task:deleteFolderNoticeMore", { count: remaining })}` : "";
  summary.notes.push(t("task:cleanupWorktreeRemovedFolders", { paths, more }));
}

/** Bulk archive variant with managed worktree removal wording. */
export function getBulkArchiveCleanupSummary(
  executorTypes: Array<string | null | undefined>,
): CleanupSummary {
  return getBulkSummary(executorTypes, ARCHIVE_BULK_COPIES);
}
