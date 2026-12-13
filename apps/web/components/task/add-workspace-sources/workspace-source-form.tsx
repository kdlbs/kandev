"use client";

import { useEffect, useState } from "react";
import { IconFolderSearch, IconX } from "@tabler/icons-react";
import { Input } from "@kandev/ui/input";
import { Button } from "@kandev/ui/button";
import { useBranchesByURL } from "@/hooks/domains/github/use-branches-by-url";
import { usePRInfoByURL } from "@/hooks/domains/github/use-pr-info-by-url";
import {
  useRemoteRepositories,
  type UseRemoteRepositoriesResult,
} from "@/hooks/domains/integrations/use-remote-repositories";
import { FolderPicker } from "@/components/folder-picker";
import {
  RepositoryDiscoveryDialog,
  useDiscoverySettingsState,
} from "@/components/repository-discovery-dialog";
import {
  RemoteRepoChip,
  selectedRemoteRepositoryIdentity,
  configuredGitLabRepositoryMetadata,
} from "@/components/task-create-dialog-remote-repo-chip";
import type { TaskRemoteRepoRow } from "@/components/task-create-dialog-types";
import type {
  LocalRepository,
  Repository,
  WorkspaceRepositoryPlacement,
  WorkspaceRepositoryPlacementPreview,
} from "@/lib/types/http";
import { type WorkspaceSourceRow } from "@/components/workspace-source-picker/workspace-source-state";
import { getWorkspaceSourceCapabilities } from "@/components/workspace-source-picker/executor-capabilities";
import { AddFolderButton } from "./add-folder-button";
import { SavedRepositorySourceRow } from "./saved-repository-source-row";
import { WorkspaceRepositoryPicker } from "./workspace-repository-picker";
import { WorkspaceSourcePlacement } from "./workspace-source-placement";
import { useTranslation } from "react-i18next";

type DiscoverySettings = ReturnType<typeof useDiscoverySettingsState>;
type SourceType = NonNullable<WorkspaceSourceRow["sourceType"]>;

/** Provider catalogs load only once the picker opens or a remote row needs them. */
function useWorkspaceRemoteRepositories(workspaceId: string | null, rows: WorkspaceSourceRow[]) {
  const [pickerOpened, setPickerOpened] = useState(false);
  const needed = pickerOpened || rows.some((row) => Boolean(row.remoteUrl));
  const accessible = useRemoteRepositories(needed ? (workspaceId ?? "") : "", {
    requireProviderReadiness: true,
  });
  const onOpenPicker = () => {
    if (pickerOpened) accessible.refresh?.();
    else setPickerOpened(true);
  };
  return { accessible, onOpenPicker };
}

export function SourceForm({
  rows,
  repositories,
  discoveredRepositories,
  workspaceId,
  repositoriesRefreshing,
  onRefreshRepositories,
  errors,
  capabilities,
  onAdd,
  onRemove,
  onUpdate,
  repositoryPlacement,
  onRepositoryPlacementChange,
  placementPreview,
  placementPreviewError,
  placementPreviewLoading,
  isMobile,
}: {
  rows: WorkspaceSourceRow[];
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  workspaceId: string | null;
  repositoriesRefreshing: boolean;
  onRefreshRepositories: () => void;
  errors: Record<string, string>;
  capabilities: ReturnType<typeof getWorkspaceSourceCapabilities>;
  onAdd: (kind: SourceType, patch?: Partial<WorkspaceSourceRow>) => void;
  onRemove: (key: string) => void;
  onUpdate: (key: string, patch: Partial<WorkspaceSourceRow>) => void;
  repositoryPlacement?: WorkspaceRepositoryPlacement | null;
  onRepositoryPlacementChange: (placement: WorkspaceRepositoryPlacement) => void;
  placementPreview?: WorkspaceRepositoryPlacementPreview | null;
  placementPreviewError?: string | null;
  placementPreviewLoading?: boolean;
  isMobile: boolean;
}) {
  const { accessible, onOpenPicker } = useWorkspaceRemoteRepositories(workspaceId, rows);
  const discovery = useDiscoverySettingsState(workspaceId);
  const refreshRepositories = () => {
    accessible.refresh?.();
    onRefreshRepositories();
  };
  const repositoryRows = rows.filter((row) => row.kind === "repository");
  return (
    <div className="space-y-4 py-1" data-testid="add-workspace-sources-form">
      <SourceToolbar
        rows={repositoryRows}
        repositories={repositories}
        discoveredRepositories={discoveredRepositories}
        workspaceId={workspaceId}
        repositoriesRefreshing={repositoriesRefreshing}
        capabilities={capabilities}
        accessible={accessible}
        discovery={discovery}
        onOpenPicker={onOpenPicker}
        onRefreshRepositories={refreshRepositories}
        onAdd={onAdd}
        isMobile={isMobile}
      />
      <SourceNotices capabilities={capabilities} hasFolder={rows.some(isFolderRow)} />
      {rows.map((row) => (
        <SourceRow
          key={row.key}
          row={row}
          repositoryRows={repositoryRows}
          repositories={repositories}
          discoveredRepositories={discoveredRepositories}
          workspaceId={workspaceId}
          repositoriesRefreshing={repositoriesRefreshing}
          onRefreshRepositories={onRefreshRepositories}
          capabilities={capabilities}
          accessible={accessible}
          discovery={discovery}
          error={errors[row.key]}
          onRemove={onRemove}
          onUpdate={onUpdate}
        />
      ))}
      {repositoryPlacement !== undefined && (
        <WorkspaceSourcePlacement
          hasRepositories={repositoryRows.length > 0}
          placement={repositoryPlacement}
          onPlacementChange={onRepositoryPlacementChange}
          preview={placementPreview}
          previewLoading={placementPreviewLoading}
        />
      )}
      {placementPreviewError && (
        <p role="alert" className="text-sm text-destructive">
          {placementPreviewError}
        </p>
      )}
    </div>
  );
}

function isFolderRow(row: WorkspaceSourceRow) {
  return row.kind === "folder";
}

function SourceNotices({
  capabilities,
  hasFolder,
}: {
  capabilities: ReturnType<typeof getWorkspaceSourceCapabilities>;
  hasFolder: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      {capabilities.requiresCloneableLocalRepository && (
        <p className="text-sm text-muted-foreground">
          {t("task:savedAndLocalGitRepositoriesMust")}
        </p>
      )}
      {hasFolder && (
        <p className="text-sm text-muted-foreground">{t("task:workspaceFolderLiveLinkNotice")}</p>
      )}
    </>
  );
}

function DiscoveryButton({ discovery }: { discovery: DiscoverySettings }) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="outline"
      className="cursor-pointer"
      data-testid="workspace-source-discovery-settings"
      onClick={() => discovery.setDiscoverySettingsOpen(true)}
    >
      <IconFolderSearch className="h-4 w-4" />
      {t("workspaces:chooseFoldersToDiscoverRepositories")}
    </Button>
  );
}

function SourceToolbar({
  rows,
  repositories,
  discoveredRepositories,
  workspaceId,
  repositoriesRefreshing,
  capabilities,
  accessible,
  discovery,
  onOpenPicker,
  onRefreshRepositories,
  onAdd,
  isMobile,
}: {
  rows: WorkspaceSourceRow[];
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  workspaceId: string | null;
  repositoriesRefreshing: boolean;
  capabilities: ReturnType<typeof getWorkspaceSourceCapabilities>;
  accessible: UseRemoteRepositoriesResult;
  discovery: DiscoverySettings;
  onOpenPicker: () => void;
  onRefreshRepositories: () => void;
  onAdd: (kind: SourceType, patch?: Partial<WorkspaceSourceRow>) => void;
  isMobile: boolean;
}) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <WorkspaceRepositoryPicker
        rows={rows}
        repositories={repositories}
        discoveredRepositories={discoveredRepositories}
        accessible={accessible}
        workspaceId={workspaceId}
        remoteOriginMode={capabilities.requiresCloneableLocalRepository}
        canCreateRepository={!capabilities.requiresCloneableLocalRepository}
        repositoriesRefreshing={repositoriesRefreshing}
        onOpen={onOpenPicker}
        onRefreshRepositories={onRefreshRepositories}
        onAdd={onAdd}
      />
      <AddFolderButton isMobile={isMobile} capabilities={capabilities} onAdd={onAdd} />
      {discovery.showDiscoveryControls && <DiscoveryButton discovery={discovery} />}
      <RepositoryDiscoveryDialog
        open={discovery.discoverySettingsOpen && discovery.showDiscoveryControls}
        onOpenChange={discovery.setDiscoverySettingsOpen}
        workspaceId={workspaceId}
        isInitialLoading={discovery.addingHome}
      />
    </div>
  );
}

type SourceRowProps = {
  row: WorkspaceSourceRow;
  repositoryRows: WorkspaceSourceRow[];
  repositories: Repository[];
  discoveredRepositories: LocalRepository[];
  workspaceId: string | null;
  repositoriesRefreshing: boolean;
  onRefreshRepositories: () => void;
  capabilities: ReturnType<typeof getWorkspaceSourceCapabilities>;
  accessible: UseRemoteRepositoriesResult;
  discovery: DiscoverySettings;
  error?: string;
  onRemove: (key: string) => void;
  onUpdate: (key: string, patch: Partial<WorkspaceSourceRow>) => void;
};

function SourceRow(props: SourceRowProps) {
  const { row, error, onRemove } = props;
  const body =
    row.kind === "folder" ? (
      <FolderRow row={row} onRemove={() => onRemove(row.key)} onUpdate={props.onUpdate} />
    ) : (
      <RepositoryRow {...props} />
    );
  return (
    <div className="space-y-2" data-testid="workspace-source-row">
      {body}
      {error && (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}

function RepositoryRow({
  row,
  repositoryRows,
  repositories,
  discoveredRepositories,
  workspaceId,
  repositoriesRefreshing,
  onRefreshRepositories,
  capabilities,
  accessible,
  discovery,
  onRemove,
  onUpdate,
}: SourceRowProps) {
  if (row.sourceType === "remote_repository") {
    return (
      <RemoteRepositoryRow
        row={row}
        rows={repositoryRows}
        workspaceId={workspaceId}
        accessible={accessible}
        onRemove={() => onRemove(row.key)}
        onUpdate={onUpdate}
      />
    );
  }
  return (
    <SavedRepositorySourceRow
      row={row}
      rows={repositoryRows}
      repositories={repositories}
      discoveredRepositories={discoveredRepositories}
      workspaceId={workspaceId}
      remoteOriginMode={capabilities.requiresCloneableLocalRepository}
      discovery={discovery}
      repositoriesRefreshing={repositoriesRefreshing}
      onRefreshRepositories={onRefreshRepositories}
      onUpdate={onUpdate}
      onRemove={() => onRemove(row.key)}
    />
  );
}

function FolderRow({
  row,
  onRemove,
  onUpdate,
}: {
  row: WorkspaceSourceRow;
  onRemove: () => void;
  onUpdate: (key: string, patch: Partial<WorkspaceSourceRow>) => void;
}) {
  const { t } = useTranslation();
  return (
    <fieldset className="space-y-2 rounded border p-3">
      <div className="flex items-center justify-between">
        <legend className="text-sm font-medium">{t("task:folder")}</legend>
        <Button
          variant="ghost"
          size="icon"
          type="button"
          aria-label={t("task:removeSource")}
          className="cursor-pointer text-muted-foreground"
          onClick={onRemove}
        >
          <IconX className="mx-auto h-4 w-4" />
        </Button>
      </div>
      <FolderPicker
        value={row.localPath ?? ""}
        onChange={(localPath) => onUpdate(row.key, { localPath })}
        placeholder={t("task:chooseLocalFolder")}
      />
      <Input
        aria-label={t("task:folderDisplayName")}
        placeholder={t("task:displayNameOptional")}
        value={row.displayName ?? ""}
        onChange={(event) => onUpdate(row.key, { displayName: event.target.value })}
      />
    </fieldset>
  );
}

function toRemoteRepoRow(row: WorkspaceSourceRow): TaskRemoteRepoRow {
  return {
    key: row.key,
    url: row.remoteUrl ?? "",
    branch: row.baseBranch ?? "",
    source: "paste",
    provider: row.provider,
    providerRepoId: row.providerRepoId,
    providerOwner: row.providerOwner,
    providerName: row.providerName,
  };
}

function RemoteRepositoryRow({
  row,
  rows,
  workspaceId,
  accessible,
  onRemove,
  onUpdate,
}: {
  row: WorkspaceSourceRow;
  rows: WorkspaceSourceRow[];
  workspaceId: string | null;
  accessible: UseRemoteRepositoriesResult;
  onRemove: () => void;
  onUpdate: (key: string, patch: Partial<WorkspaceSourceRow>) => void;
}) {
  const branches = useBranchesByURL(workspaceId);
  const prInfo = usePRInfoByURL(workspaceId);
  const { ensure: ensureInfo, error: inspectionError, inspection, settled } = prInfo;
  useEffect(() => {
    if (row.remoteUrl) branches.ensure(row.remoteUrl);
  }, [branches, row.remoteUrl, workspaceId]);
  useEffect(() => {
    if (row.remoteUrl) ensureInfo(row.remoteUrl);
  }, [ensureInfo, row.remoteUrl]);
  useEffect(() => {
    if (!row.remoteUrl || row.provider) return;
    if (!settled(row.remoteUrl) || inspectionError(row.remoteUrl)) return;
    const inspected = inspection?.(row.remoteUrl);
    if (inspected) {
      onUpdate(row.key, {
        provider: inspected.providerId,
        providerRepoId: inspected.repositoryId,
        providerOwner: inspected.ownerOrProject,
        providerName: inspected.repositoryName,
      });
      return;
    }
    const metadata = configuredGitLabRepositoryMetadata(row.remoteUrl, accessible.gitlabHost);
    if (!metadata) return;
    onUpdate(row.key, {
      provider: metadata.provider,
      providerOwner: metadata.providerOwner,
      providerName: metadata.providerName,
    });
  }, [
    accessible.gitlabHost,
    inspection,
    inspectionError,
    onUpdate,
    row.key,
    row.provider,
    row.remoteUrl,
    settled,
  ]);
  const remoteRow = toRemoteRepoRow(row);
  return (
    <>
      <RemoteRepoChip
        row={remoteRow}
        branches={branches.branches(remoteRow.url)}
        branchesLoading={branches.loading(remoteRow.url)}
        prInfo={prInfo.info(remoteRow.url)}
        accessibleRepos={accessible}
        selectedRepositoryIdentities={rows
          .filter((other) => other.key !== row.key)
          .map((other) =>
            selectedRemoteRepositoryIdentity({
              key: other.key,
              url: other.remoteUrl ?? "",
              branch: "",
              source: "paste",
              provider: other.provider,
              providerRepoId: other.providerRepoId,
            }),
          )
          .filter((identity): identity is string => Boolean(identity))}
        onURLChange={(remoteUrl, _, metadata) =>
          onUpdate(row.key, {
            remoteUrl,
            repositoryId: undefined,
            localPath: undefined,
            provider: metadata?.provider,
            providerRepoId: metadata?.providerRepoId,
            providerOwner: metadata?.providerOwner,
            providerName: metadata?.providerName,
            baseBranch: metadata?.defaultBranch ?? "",
          })
        }
        onBranchChange={(baseBranch) => onUpdate(row.key, { baseBranch })}
        onRemove={onRemove}
      />
    </>
  );
}
