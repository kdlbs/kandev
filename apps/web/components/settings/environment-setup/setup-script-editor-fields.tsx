"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Textarea } from "@kandev/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { IconPlus, IconTrash } from "@tabler/icons-react";
import type { Repository } from "@/lib/types/http";
import type {
  EnvironmentSetupRepository,
  EnvironmentSetupRequiredSecret,
} from "@/lib/api/domains/environment-setup-api";

export type RepositoryRow = EnvironmentSetupRepository & { name?: string };
export type SecretRow = { key: string; purpose: string };
export type EditorWorkspaceOption = { id: string; name: string };

export function RepositoryEditorRows({
  rows,
  onUpdate,
  onRemove,
}: {
  rows: RepositoryRow[];
  onUpdate: (index: number, patch: Partial<RepositoryRow>) => void;
  onRemove: (index: number) => void;
}) {
  const { t } = useTranslation();
  if (rows.length === 0) {
    return (
      <p className="rounded-md border border-dashed border-border p-3 text-xs text-muted-foreground">
        {t("executors:environmentSetupNoEditorRepositories")}
      </p>
    );
  }
  return (
    <div className="space-y-3">
      {rows.map((row, index) => (
        <div
          key={`${row.repository_id}-${index}`}
          className="space-y-2 rounded-md border border-border/70 p-3"
          data-testid="environment-setup-editor-repository"
        >
          <div className="flex min-w-0 flex-wrap items-center justify-between gap-2">
            <div className="min-w-0">
              <div className="truncate text-xs font-medium">{row.name || row.repository_id}</div>
              <div className="text-[11px] text-muted-foreground">
                {t("executors:environmentSetupRepositoryBranchLabel", {
                  branch: row.base_branch || "main",
                })}
              </div>
            </div>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="cursor-pointer text-destructive max-md:min-h-11"
              onClick={() => onRemove(index)}
              aria-label={t("executors:environmentSetupRemoveRepository", {
                name: row.name || row.repository_id,
              })}
            >
              <IconTrash className="size-3.5" />
            </Button>
          </div>
          <Input
            value={row.base_branch ?? ""}
            onChange={(event) => onUpdate(index, { base_branch: event.target.value })}
            placeholder={t("executors:environmentSetupBranchPlaceholder")}
            aria-label={t("executors:environmentSetupBranchFor", {
              name: row.name || row.repository_id,
            })}
            className="h-11 font-mono text-xs md:h-9"
          />
          <Textarea
            value={row.script}
            onChange={(event) => onUpdate(index, { script: event.target.value })}
            placeholder={t("executors:environmentSetupRepositoryScriptPlaceholder")}
            aria-label={t("executors:environmentSetupRepositoryScriptFor", {
              name: row.name || row.repository_id,
            })}
            rows={4}
            className="min-h-24 font-mono text-xs"
          />
          <Input
            value={row.check_command ?? ""}
            onChange={(event) => onUpdate(index, { check_command: event.target.value })}
            placeholder={t("executors:environmentSetupCheckCommandPlaceholder")}
            aria-label={t("executors:environmentSetupCheckFor", {
              name: row.name || row.repository_id,
            })}
            className="h-11 font-mono text-xs md:h-9"
          />
        </div>
      ))}
    </div>
  );
}

export function RequiredSecretsEditor({
  rows,
  onChange,
}: {
  rows: SecretRow[];
  onChange: (rows: SecretRow[]) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <div className="text-xs font-medium">{t("executors:environmentSetupRequiredSecrets")}</div>
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="cursor-pointer max-md:min-h-11"
          onClick={() => onChange([...rows, { key: "", purpose: "" }])}
        >
          <IconPlus className="mr-1 size-3.5" />
          {t("executors:environmentSetupAddRequiredSecret")}
        </Button>
      </div>
      {rows.map((row, index) => (
        <div key={index} className="flex flex-col gap-2 sm:flex-row">
          <Input
            value={row.key}
            onChange={(event) => {
              const next = [...rows];
              next[index] = { ...row, key: event.target.value };
              onChange(next);
            }}
            placeholder={t("executors:environmentSetupSecretKeyPlaceholder")}
            aria-label={t("executors:environmentSetupSecretKeyLabel")}
            className="h-11 font-mono text-xs md:h-9 sm:w-44"
          />
          <Input
            value={row.purpose}
            onChange={(event) => {
              const next = [...rows];
              next[index] = { ...row, purpose: event.target.value };
              onChange(next);
            }}
            placeholder={t("executors:environmentSetupSecretPurposePlaceholder")}
            aria-label={t("executors:environmentSetupSecretPurposeLabel")}
            className="h-11 flex-1 text-xs md:h-9"
          />
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="cursor-pointer text-destructive max-md:min-h-11"
            onClick={() => onChange(rows.filter((_, rowIndex) => rowIndex !== index))}
            aria-label={t("executors:environmentSetupRemoveRequiredSecret")}
          >
            <IconTrash className="size-3.5" />
          </Button>
        </div>
      ))}
    </div>
  );
}

function SharedScriptField({
  value,
  onChange,
}: {
  value: string;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-2">
      <label htmlFor="environment-setup-shared-script" className="text-xs font-medium">
        {t("executors:environmentSetupSharedScript")}
      </label>
      <Textarea
        id="environment-setup-shared-script"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={t("executors:environmentSetupSharedScriptPlaceholder")}
        rows={7}
        className="min-h-32 font-mono text-xs"
        data-testid="environment-setup-shared-script-input"
      />
    </div>
  );
}

function RepositoryPicker({
  workspaces,
  workspaceId,
  onWorkspaceChange,
  repositoryToAdd,
  onRepositoryChange,
  addable,
  onAdd,
}: {
  workspaces: EditorWorkspaceOption[];
  workspaceId: string;
  onWorkspaceChange: (workspaceId: string) => void;
  repositoryToAdd: string;
  onRepositoryChange: (repositoryId: string) => void;
  addable: Repository[];
  onAdd: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-2 sm:flex-row">
      <Select value={repositoryToAdd} onValueChange={onRepositoryChange} disabled={!workspaceId}>
        <SelectTrigger
          className="w-full cursor-pointer max-md:min-h-11 sm:flex-1"
          data-testid="environment-setup-add-repository-select"
        >
          <SelectValue placeholder={t("executors:environmentSetupAddRepository")} />
        </SelectTrigger>
        <SelectContent>
          {addable.map((repository) => (
            <SelectItem key={repository.id} value={repository.id}>
              {repository.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {workspaces.length > 1 && (
        <Select value={workspaceId} onValueChange={onWorkspaceChange}>
          <SelectTrigger className="w-full cursor-pointer max-md:min-h-11 sm:w-44">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {workspaces.map((workspace) => (
              <SelectItem key={workspace.id} value={workspace.id}>
                {workspace.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
      <Button
        type="button"
        variant="outline"
        className="cursor-pointer max-md:min-h-11"
        disabled={!repositoryToAdd}
        onClick={onAdd}
        data-testid="environment-setup-add-repository-button"
      >
        <IconPlus className="mr-1 size-3.5" />
        {t("executors:environmentSetupAdd")}
      </Button>
    </div>
  );
}

export function ScriptEditorBody({
  workspaces,
  workspaceId,
  onWorkspaceChange,
  sharedScript,
  onSharedScriptChange,
  repositoryToAdd,
  onRepositoryChange,
  addable,
  onAddRepository,
  repositories,
  onUpdateRepository,
  onRemoveRepository,
  requiredSecrets,
  onSecretsChange,
  error,
}: {
  workspaces: EditorWorkspaceOption[];
  workspaceId: string;
  onWorkspaceChange: (workspaceId: string) => void;
  sharedScript: string;
  onSharedScriptChange: (value: string) => void;
  repositoryToAdd: string;
  onRepositoryChange: (repositoryId: string) => void;
  addable: Repository[];
  onAddRepository: () => void;
  repositories: RepositoryRow[];
  onUpdateRepository: (index: number, patch: Partial<RepositoryRow>) => void;
  onRemoveRepository: (index: number) => void;
  requiredSecrets: SecretRow[];
  onSecretsChange: (rows: SecretRow[]) => void;
  error: string | null;
}) {
  const { t } = useTranslation();
  return (
    <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 py-4">
      <SharedScriptField value={sharedScript} onChange={onSharedScriptChange} />
      <div className="space-y-2">
        <div className="text-xs font-medium">
          {t("executors:environmentSetupRepositoryScripts")}
        </div>
        <RepositoryPicker
          workspaces={workspaces}
          workspaceId={workspaceId}
          onWorkspaceChange={onWorkspaceChange}
          repositoryToAdd={repositoryToAdd}
          onRepositoryChange={onRepositoryChange}
          addable={addable}
          onAdd={onAddRepository}
        />
        <RepositoryEditorRows
          rows={repositories}
          onUpdate={onUpdateRepository}
          onRemove={onRemoveRepository}
        />
      </div>
      <RequiredSecretsEditor rows={requiredSecrets} onChange={onSecretsChange} />
      {error && (
        <div role="alert" className="rounded-md bg-destructive/10 p-2 text-xs text-destructive">
          {error}
        </div>
      )}
    </div>
  );
}

export type { EnvironmentSetupRequiredSecret };
