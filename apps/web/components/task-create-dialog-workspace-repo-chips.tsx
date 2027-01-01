"use client";

import { useEffect, useMemo } from "react";
import { IconX } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import type { Branch, LocalRepository, Repository, RepositoryBranchPolicy } from "@/lib/types/http";
import type { TaskRepoRow } from "@/components/task-create-dialog-types";
import { type PillOption } from "@/components/task-create-dialog-pill";
import { branchToOption, sortBranches } from "@/components/branch-picker-options";
import {
  baseBranchOptionMatches,
  buildRepoBaseBranchData,
} from "@/components/task-create-dialog-repo-base-branch";
import {
  buildRepoOptions,
  computeRepoChipDisplay,
  normalizeRepoPath,
} from "@/components/task-create-dialog-repo-chip-utils";
import {
  computeBranchIntent,
  type BranchIntent,
} from "@/components/task-create-dialog-branch-utils";
import { useRepositoryBranchData } from "@/components/task-create-dialog-repository-branch-data";
import { useRepositoryBranchPolicies } from "@/hooks/domains/workspace/use-repository-branch-policies";
import {
  RepoChipBaseBranchPill,
  RepoChipBranchPill,
  RepoChipRepositoryPill,
  useRepoChipBranchPicker,
} from "@/components/task-create-dialog-repo-chip-parts";
import { AddRepositoryButton } from "@/components/task-create-dialog-add-repository-button";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";

type WorkspaceRepoChipsProps = {
  rows: TaskRepoRow[];
  repositories: Repository[];
  discoveredRepositories?: LocalRepository[];
  workspaceId: string | null;
  repositoryLocked?: boolean;
  branchLocked?: boolean;
  isLocalExecutor?: boolean;
  currentLocalBranch?: string;
  currentLocalBranchLoading?: boolean;
  freshBranchEnabled?: boolean;
  branchPolicyDisabledReason?: string;
  showBranchPolicies?: boolean;
  showDiscoveryControls?: boolean;
  onOpenDiscoverySettings?: () => void;
  onAddHomeAndOpenDiscovery?: () => void;
  ariaDescribedBy?: string;
  canAddMore: boolean;
  showAddButton?: boolean;
  addHint?: string;
  addLabel?: string;
  allowDuplicateRepositories?: boolean;
  freshBranchToggle?: React.ReactNode;
  onAdd: () => void;
  onRemove: (key: string) => void;
  onRowRepositoryChange: (key: string, value: string) => void;
  onRowBranchChange: (key: string, value: string) => void;
  onRowBaseBranchChange?: (key: string, value: string) => void;
  onRowPolicyChange?: (key: string, policyId: string, baseBranch: string) => void;
  onPolicySelected?: () => void;
  onCreateRepository?: (key: string) => void;
  onRefreshRepositories?: () => void;
  repositoriesRefreshing?: boolean;
  lastUsedBranch?: string | null;
  userSettingsLoaded?: boolean;
  remoteOriginMode?: boolean;
  remoteOriginInspectionLoading?: boolean;
  onSelectionValidationChange?: (key: string, state: "checking" | "valid" | "invalid") => void;
};

/**
 * Renders the list of repo chips plus the trailing "+ add repository"
 * button. Extracted from RepoChipsRow so the parent stays under the
 * function-length cap; logic is unchanged.
 */
export function WorkspaceRepoChips(props: WorkspaceRepoChipsProps) {
  const { rows } = props;
  return (
    <>
      {rows.map((row) => (
        <WorkspaceRepoChip key={row.key} row={row} props={props} />
      ))}
      {props.branchLocked ? null : props.freshBranchToggle}
      {props.showAddButton !== false && !props.repositoryLocked && (
        <AddRepositoryButton
          canAddMore={props.canAddMore}
          addHint={props.addHint}
          addLabel={props.addLabel}
          ariaDescribedBy={props.ariaDescribedBy}
          onAdd={props.onAdd}
        />
      )}
    </>
  );
}

function WorkspaceRepoChip({ row, props }: { row: TaskRepoRow; props: WorkspaceRepoChipsProps }) {
  return (
    <RepoChip
      row={row}
      workspaceId={props.workspaceId}
      repositories={props.repositories}
      discoveredRepositories={props.discoveredRepositories ?? []}
      excludedRepoIds={collectExcludedRepoIds(
        props.rows,
        row,
        props.allowDuplicateRepositories ?? true,
      )}
      selectedElsewhere={collectSelectedRepoIdentities(props.rows, row)}
      repositoryLocked={props.repositoryLocked}
      branchLocked={props.branchLocked}
      preferredDefaultBranch={props.isLocalExecutor ? props.currentLocalBranch : undefined}
      preferredDefaultBranchLoading={
        props.isLocalExecutor ? props.currentLocalBranchLoading : false
      }
      lastUsedBranch={props.lastUsedBranch}
      userSettingsLoaded={props.userSettingsLoaded}
      remoteOriginMode={props.remoteOriginMode}
      remoteOriginInspectionLoading={props.remoteOriginInspectionLoading}
      onSelectionValidationChange={
        props.onSelectionValidationChange
          ? (state) => props.onSelectionValidationChange?.(row.key, state)
          : undefined
      }
      ariaDescribedBy={props.ariaDescribedBy}
      isLocalExecutor={!!props.isLocalExecutor}
      branchValue={props.isLocalExecutor ? row.branch : row.baseBranch || row.branch}
      savedBaseBranch={row.baseBranch}
      branchIntent={computeBranchIntent({
        isLocalExecutor: !!props.isLocalExecutor,
        rowBranch: props.isLocalExecutor ? row.branch : row.baseBranch || row.branch,
        currentLocalBranch: props.currentLocalBranch ?? "",
        freshBranchEnabled: !!props.freshBranchEnabled,
      })}
      branchPolicyDisabledReason={props.branchPolicyDisabledReason}
      onRepositoryChange={(value) => props.onRowRepositoryChange(row.key, value)}
      onBranchChange={(value) => props.onRowBranchChange(row.key, value)}
      onBaseBranchChange={(value) => props.onRowBaseBranchChange?.(row.key, value)}
      onPolicyChange={
        props.onRowPolicyChange
          ? (policyId, baseBranch) => props.onRowPolicyChange?.(row.key, policyId, baseBranch)
          : undefined
      }
      onPolicySelected={props.onPolicySelected}
      showBranchPolicies={props.showBranchPolicies}
      showDiscoveryControls={props.showDiscoveryControls}
      onOpenDiscoverySettings={props.onOpenDiscoverySettings}
      onAddHomeAndOpenDiscovery={props.onAddHomeAndOpenDiscovery}
      onCreateRepository={
        props.onCreateRepository ? () => props.onCreateRepository?.(row.key) : undefined
      }
      onRefreshRepositories={props.onRefreshRepositories}
      repositoriesRefreshing={props.repositoriesRefreshing}
      onRemove={() => props.onRemove(row.key)}
    />
  );
}

/**
 * Returns the repo ids/paths that should be hidden from `currentRow` based on
 * the caller's repository-duplication mode.
 *
 * When duplicates are allowed, task creation keeps every repository available
 * so a user can intentionally pick the same repository for another branch.
 * When duplicates are disabled, quick chat excludes the entire repository
 * after another row selects it, regardless of branch.
 *
 * Same-row entries are skipped so the current row's own pick remains
 * selectable; without that, after the user pairs (repo, branch) the chip
 * would suddenly render its current repo as unavailable.
 */
export function collectExcludedRepoIds(
  rows: TaskRepoRow[],
  currentRow: TaskRepoRow,
  allowDuplicateRepositories: boolean,
): Set<string> {
  if (allowDuplicateRepositories) return new Set();

  const ids = new Set<string>();
  for (const r of rows) {
    if (r.key === currentRow.key) continue;
    if (r.repositoryId) ids.add(r.repositoryId);
    if (r.localPath) ids.add(r.localPath);
  }
  return ids;
}

export function collectSelectedRepoIdentities(
  rows: TaskRepoRow[],
  currentRow: TaskRepoRow,
): Set<string> {
  const identities = new Set<string>();
  for (const row of rows) {
    if (row.key === currentRow.key) continue;
    if (row.repositoryId) identities.add(repoIdIdentity(row.repositoryId));
    if (row.localPath) identities.add(repoPathIdentity(row.localPath));
  }
  return identities;
}

function repoIdIdentity(id: string): string {
  return `id:${id}`;
}

function repoPathIdentity(path: string): string {
  return `path:${normalizeRepoPath(path)}`;
}

export type RepoChipProps = {
  row: TaskRepoRow;
  /** Required for path-based branch loading on discovered rows. */
  workspaceId: string | null;
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  /** Repo IDs/paths to filter out of the dropdown (already in use elsewhere). */
  excludedRepoIds: Set<string>;
  /** Repository identities selected in another row, rendered as a marker. */
  selectedElsewhere: Set<string>;
  repositoryLocked?: boolean;
  /**
   * Lock the branch pill regardless of branch availability. Used for the
   * local executor where the user's actual checkout dictates the branch
   * (and changing it would mutate their working tree). Fresh-branch mode
   * unlocks it because we're explicitly creating a new branch from a base.
   */
  branchLocked?: boolean;
  /**
   * When set, seed row.branch with this value (for an empty row). Used by
   * the local-executor flow to surface the workspace's current ref — either
   * a branch name like "main" or, on detached HEAD, the short commit SHA
   * returned by the backend. The chip displays it verbatim ("current: main"
   * or "current: 4fbc5d7"); on submit the backend's skip-when-equal check
   * matches the same SHA so it's a no-op.
   *
   * When unset, the chip falls back to the existing last-used / preferred-
   * default autoselect (main / master / develop, etc.).
   */
  preferredDefaultBranch?: string;
  lastUsedBranch?: string | null;
  userSettingsLoaded?: boolean;
  isLocalExecutor?: boolean;
  branchValue?: string;
  savedBaseBranch?: string;
  remoteBranches?: import("@/lib/types/http").Branch[];
  /** In clone mode, only the current origin inspection may supply branches. */
  remoteOriginMode?: boolean;
  remoteOriginInspectionLoading?: boolean;
  /**
   * True while preferredDefaultBranch is being resolved. Renders a
   * "Loading branch…" placeholder so the chip doesn't briefly show an empty
   * state in the window between dialog open and local-status resolving.
   */
  preferredDefaultBranchLoading?: boolean;
  /**
   * Muted text shown before the branch value to qualify intent:
   *   - "current: "        — local exec, picked branch == workspace current
   *   - "will switch to: " — local exec, picked branch != workspace current
   *   - "from: "           — worktree / non-local exec (picked branch is the base)
   * Empty when there's no branch value yet (chip shows the "branch"
   * placeholder unprefixed).
   */
  branchIntent?: BranchIntent;
  onRepositoryChange: (value: string) => void;
  onBranchChange: (value: string) => void;
  onBaseBranchChange?: (value: string) => void;
  onPolicyChange?: (policyId: string, baseBranch: string) => void;
  onPolicySelected?: () => void;
  branchPolicyDisabledReason?: string;
  showBranchPolicies?: boolean;
  showDiscoveryControls?: boolean;
  onOpenDiscoverySettings?: () => void;
  onAddHomeAndOpenDiscovery?: () => void;
  ariaDescribedBy?: string;
  onRemove: () => void;
  onCreateRepository?: () => void;
  onRefreshRepositories?: () => void;
  repositoriesRefreshing?: boolean;
  onSelectionValidationChange?: (state: "checking" | "valid" | "invalid") => void;
};

function useRepoChipData({
  row,
  workspaceId,
  repositories,
  discoveredRepositories,
  excludedRepoIds,
  selectedElsewhere,
  onBranchChange,
  preferredDefaultBranch,
  preferredDefaultBranchLoading,
  lastUsedBranch,
  userSettingsLoaded,
  branchValue,
  savedBaseBranch,
  remoteBranches,
  remoteOriginMode,
  remoteOriginInspectionLoading,
  isLocalExecutor,
}: Pick<
  RepoChipProps,
  | "row"
  | "workspaceId"
  | "repositories"
  | "discoveredRepositories"
  | "excludedRepoIds"
  | "selectedElsewhere"
  | "onBranchChange"
  | "preferredDefaultBranch"
  | "preferredDefaultBranchLoading"
  | "lastUsedBranch"
  | "userSettingsLoaded"
  | "branchValue"
  | "savedBaseBranch"
  | "remoteBranches"
  | "remoteOriginMode"
  | "remoteOriginInspectionLoading"
  | "isLocalExecutor"
>) {
  const filteredRepos = useMemo(
    () => repositories.filter((r) => !excludedRepoIds.has(r.id) || r.id === row.repositoryId),
    [repositories, excludedRepoIds, row.repositoryId],
  );
  const filteredDiscovered = useMemo(() => {
    const workspaceRepoPaths = new Set(
      filteredRepos
        .map((r) => r.local_path)
        .filter(Boolean)
        .map((path: string) => normalizeRepoPath(path)),
    );
    return discoveredRepositories.filter(
      (r) =>
        !workspaceRepoPaths.has(normalizeRepoPath(r.path)) &&
        (!excludedRepoIds.has(r.path) || r.path === row.localPath),
    );
  }, [filteredRepos, discoveredRepositories, excludedRepoIds, row.localPath]);
  const { branches, branchesLoading, branchesLoaded, refreshBranches } = useRepositoryBranchData({
    row,
    workspaceId,
    onBranchChange,
    branchValue,
    preferredDefaultBranch,
    preferredDefaultBranchLoading,
    lastUsedBranch,
    userSettingsLoaded,
    remoteBranches,
    remoteOriginMode,
    remoteOriginInspectionLoading,
    isLocalExecutor,
  });

  const repoOptions: PillOption[] = useMemo(
    () => buildRepoOptions(filteredRepos, filteredDiscovered, selectedElsewhere),
    [filteredRepos, filteredDiscovered, selectedElsewhere],
  );
  const { branchOptions, baseBranchOptions, defaultBranch } = useRepoBranchOptions({
    branches,
    branchesLoaded,
    savedBaseBranch,
    remoteOriginMode,
    row,
    repositories,
    discoveredRepositories,
    isLocalExecutor,
  });
  return {
    repoOptions,
    branchOptions,
    baseBranchOptions,
    defaultBranch,
    branches,
    branchesLoading,
    branchesLoaded,
    refreshBranches,
  };
}

type RepoBranchOptionsArgs = {
  branches: Branch[];
  branchesLoaded: boolean;
  savedBaseBranch?: string;
  remoteOriginMode?: boolean;
  row: TaskRepoRow;
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  isLocalExecutor?: boolean;
};

function useRepoBranchOptions({
  branches,
  branchesLoaded,
  savedBaseBranch,
  remoteOriginMode,
  row,
  repositories,
  discoveredRepositories,
  isLocalExecutor,
}: RepoBranchOptionsArgs) {
  const { baseBranchOptions, defaultBranch } = useMemo(
    () =>
      buildRepoBaseBranchData({
        branches,
        branchesLoaded,
        savedBaseBranch,
        remoteOriginMode,
        row,
        repositories,
        discoveredRepositories,
      }),
    [
      branches,
      branchesLoaded,
      discoveredRepositories,
      remoteOriginMode,
      repositories,
      row,
      savedBaseBranch,
    ],
  );
  const branchOptions: PillOption[] = useMemo(() => {
    if (!isLocalExecutor && savedBaseBranch) return baseBranchOptions;
    return sortBranches(branches).map(branchToOption);
  }, [baseBranchOptions, branches, isLocalExecutor, savedBaseBranch]);
  return { branchOptions, baseBranchOptions, defaultBranch };
}

type RepoChipData = ReturnType<typeof useRepoChipData>;

export function RepoChip(props: RepoChipProps) {
  const {
    row,
    workspaceId,
    repositories,
    discoveredRepositories,
    excludedRepoIds,
    selectedElsewhere,
    onBranchChange,
    showBranchPolicies,
    preferredDefaultBranch,
    preferredDefaultBranchLoading,
    lastUsedBranch,
    userSettingsLoaded,
    isLocalExecutor,
    branchValue,
    savedBaseBranch,
    remoteBranches,
    remoteOriginMode,
    remoteOriginInspectionLoading,
  } = props;
  const data = useRepoChipData({
    row,
    workspaceId,
    repositories,
    discoveredRepositories,
    excludedRepoIds,
    selectedElsewhere,
    onBranchChange,
    isLocalExecutor,
    branchValue: branchValue ?? row.branch,
    savedBaseBranch,
    remoteBranches,
    remoteOriginMode,
    remoteOriginInspectionLoading,
    preferredDefaultBranch,
    preferredDefaultBranchLoading,
    lastUsedBranch,
    userSettingsLoaded,
  });
  useEffect(() => {
    if (!row.repositoryId && !row.localPath) return;
    const branch = isLocalExecutor ? row.branch : row.baseBranch || row.branch;
    if (!branch) {
      props.onSelectionValidationChange?.("invalid");
      return;
    }
    if (data.branchesLoading || !data.branchesLoaded) {
      props.onSelectionValidationChange?.("checking");
      return;
    }
    const valid = data.branchOptions.some(
      (option) =>
        !option.disabled && baseBranchOptionMatches(option.value, branch, remoteOriginMode),
    );
    props.onSelectionValidationChange?.(valid ? "valid" : "invalid");
  }, [
    data.branchOptions,
    data.branchesLoaded,
    data.branchesLoading,
    isLocalExecutor,
    props.onSelectionValidationChange,
    remoteOriginMode,
    row.baseBranch,
    row.branch,
    row.localPath,
    row.repositoryId,
  ]);
  if (showBranchPolicies) {
    return <RepoChipWithPolicies {...props} data={data} />;
  }
  return <RepoChipContent {...props} data={data} branchPolicies={[]} />;
}

function RepoChipWithPolicies({ data, ...props }: RepoChipProps & { data: RepoChipData }) {
  const { row } = props;
  const { policies: branchPolicies } = useRepositoryBranchPolicies(
    row.repositoryId ?? null,
    !!row.repositoryId,
  );
  return <RepoChipContent {...props} data={data} branchPolicies={branchPolicies} />;
}

function RepoChipContent({
  data,
  branchPolicies,
  row,
  repositories,
  discoveredRepositories,
  repositoryLocked,
  branchLocked,
  branchValue,
  isLocalExecutor,
  savedBaseBranch,
  preferredDefaultBranchLoading,
  branchIntent,
  onRepositoryChange,
  onBranchChange,
  onBaseBranchChange,
  onPolicyChange,
  onPolicySelected,
  branchPolicyDisabledReason,
  onRemove,
  onCreateRepository,
  onRefreshRepositories,
  repositoriesRefreshing,
  showDiscoveryControls,
  onOpenDiscoverySettings,
  onAddHomeAndOpenDiscovery,
  ariaDescribedBy,
}: RepoChipProps & { data: RepoChipData; branchPolicies: RepositoryBranchPolicy[] }) {
  const { repoOptions, baseBranchOptions, defaultBranch, branchesLoading, refreshBranches } = data;
  const { repoLabel, repoTooltip } = computeRepoChipDisplay(
    row,
    repositories,
    discoveredRepositories,
  );
  const branchPicker = useRepoChipBranchPicker({
    ...data,
    row,
    branchPolicies,
    branchValue: branchValue ?? row.branch,
    preferredDefaultBranchLoading,
    policyDisabledReason: branchPolicyDisabledReason,
    onBranchChange,
    onPolicyChange,
    onPolicySelected,
  });
  return (
    <span
      className="inline-flex items-center rounded-md border border-input bg-input/20 dark:bg-input/30 pr-0.5"
      data-slot="source-row"
      data-testid="repo-chip"
      data-repository-id={row.repositoryId || row.localPath || ""}
      data-repo-row-key={row.key}
    >
      <RepoChipRepositoryPill
        repoLabel={repoLabel}
        repoTooltip={repoTooltip}
        repositoryValue={row.repositoryId || row.localPath || ""}
        repoOptions={repoOptions}
        onRepositoryChange={onRepositoryChange}
        onCreateRepository={onCreateRepository}
        onOpenDiscoverySettings={showDiscoveryControls ? onOpenDiscoverySettings : undefined}
        onAddHomeAndOpenDiscovery={showDiscoveryControls ? onAddHomeAndOpenDiscovery : undefined}
        onRefreshRepositories={onRefreshRepositories}
        repositoriesRefreshing={repositoriesRefreshing}
        disabled={repositoryLocked}
        ariaDescribedBy={ariaDescribedBy}
      />
      <RepoChipBranchPill
        branchPicker={branchPicker}
        branchIntent={branchIntent}
        branchLocked={branchLocked}
        branchesLoading={branchesLoading}
        refreshBranches={refreshBranches}
        ariaDescribedBy={ariaDescribedBy}
      />
      {isLocalExecutor && savedBaseBranch && savedBaseBranch !== (branchValue ?? row.branch) ? (
        <RepoChipBaseBranchPill
          options={baseBranchOptions}
          value={savedBaseBranch}
          defaultBranch={defaultBranch}
          hasRepo={!!(row.repositoryId || row.localPath)}
          branchesLoading={branchesLoading}
          onSelect={onBaseBranchChange ?? (() => undefined)}
          refreshBranches={refreshBranches}
          branchLocked={branchLocked}
          ariaDescribedBy={ariaDescribedBy}
        />
      ) : null}
      {repositoryLocked ? null : <RepoChipRemoveButton name={repoLabel} onRemove={onRemove} />}
    </span>
  );
}

function RepoChipRemoveButton({ name, onRemove }: { name: string; onRemove: () => void }) {
  const { t } = useTranslation();
  const usesTouchDrawer = useTouchDrawer();
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          onClick={onRemove}
          aria-label={t("task:removeRepositoryNamed", { name })}
          className={cn(
            "h-6 w-6 inline-flex items-center justify-center rounded text-muted-foreground hover:text-destructive hover:bg-muted/60 cursor-pointer",
            usesTouchDrawer && "min-h-11 min-w-11",
          )}
          data-testid="remove-repo-chip"
        >
          <IconX className="h-3 w-3" />
        </button>
      </TooltipTrigger>
      <TooltipContent>{t("task:removeRepository")}</TooltipContent>
    </Tooltip>
  );
}
