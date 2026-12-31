"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Input } from "@kandev/ui/input";
import { Textarea } from "@kandev/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { IconPlus, IconTrash } from "@tabler/icons-react";
import { SettingsField, SettingsFieldLabel } from "@/components/settings/settings-field";
import { SetupScriptTabs } from "@/components/task/environment-setup/setup-script-tabs";
import type { Repository } from "@/lib/types/http";
import type { EnvironmentScriptTarget } from "@/lib/settings/environment-script-link";
import type { EnvironmentSetupRepository } from "@/lib/api/domains/environment-setup-api";

export type RepositoryRow = EnvironmentSetupRepository & { name?: string };
export type SecretRow = { key: string; purpose: string };
export type EditorWorkspaceOption = { id: string; name: string };

const SHARED_TAB = "shared";
const SCRIPT_CLASS = "h-[34dvh] min-h-40 resize-y font-mono text-xs field-sizing-fixed";

function RepositoryScriptPanel({
  row,
  onUpdate,
  onRemove,
}: {
  row: RepositoryRow;
  onUpdate: (patch: Partial<RepositoryRow>) => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  const name = row.name || row.repository_id;
  const fieldId = `environment-setup-${row.repository_id}`;
  return (
    <div className="space-y-3" data-testid="environment-setup-editor-repository">
      <Textarea
        value={row.script}
        onChange={(event) => onUpdate({ script: event.target.value })}
        placeholder={t("executors:environmentSetupRepositoryScriptPlaceholder")}
        aria-label={t("executors:environmentSetupRepositoryScriptFor", { name })}
        className={SCRIPT_CLASS}
      />
      <div className="grid gap-3 sm:grid-cols-[12rem_minmax(0,1fr)_auto] sm:items-end">
        <SettingsField
          label={t("executors:environmentSetupBranchPlaceholder")}
          labelProps={{ htmlFor: `${fieldId}-branch` }}
        >
          <Input
            id={`${fieldId}-branch`}
            value={row.base_branch ?? ""}
            onChange={(event) => onUpdate({ base_branch: event.target.value })}
            className="font-mono"
          />
        </SettingsField>
        <SettingsField
          label={t("executors:environmentSetupCheckCommandOptional")}
          labelProps={{ htmlFor: `${fieldId}-check` }}
        >
          <Input
            id={`${fieldId}-check`}
            value={row.check_command ?? ""}
            onChange={(event) => onUpdate({ check_command: event.target.value })}
            placeholder={t("executors:environmentSetupCheckCommandPlaceholder")}
            className="font-mono"
          />
        </SettingsField>
        <Button
          type="button"
          variant="outline"
          className={settingsActionClassName("cursor-pointer text-destructive")}
          onClick={onRemove}
          aria-label={t("executors:environmentSetupRemoveRepository", { name })}
        >
          <IconTrash className="mr-1 size-3.5" />
          {t("executors:environmentSetupRemove")}
        </Button>
      </div>
    </div>
  );
}

function RequiredSecretsEditor({
  rows,
  onChange,
}: {
  rows: SecretRow[];
  onChange: (rows: SecretRow[]) => void;
}) {
  const { t } = useTranslation();
  const update = (index: number, patch: Partial<SecretRow>) =>
    onChange(rows.map((row, rowIndex) => (rowIndex === index ? { ...row, ...patch } : row)));
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <SettingsFieldLabel>{t("executors:environmentSetupRequiredSecrets")}</SettingsFieldLabel>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className={settingsActionClassName("cursor-pointer")}
          onClick={() => onChange([...rows, { key: "", purpose: "" }])}
        >
          <IconPlus className="mr-1 size-3.5" />
          {t("executors:environmentSetupAddRequiredSecret")}
        </Button>
      </div>
      {rows.map((row, index) => (
        <div
          key={index}
          className="grid grid-cols-[minmax(0,1fr)_auto] gap-2 sm:grid-cols-[14rem_minmax(0,1fr)_auto]"
        >
          <Input
            value={row.key}
            onChange={(event) => update(index, { key: event.target.value })}
            placeholder={t("executors:environmentSetupSecretKeyPlaceholder")}
            aria-label={t("executors:environmentSetupSecretKeyLabel")}
            className="font-mono"
          />
          <Input
            value={row.purpose}
            onChange={(event) => update(index, { purpose: event.target.value })}
            placeholder={t("executors:environmentSetupSecretPurposePlaceholder")}
            aria-label={t("executors:environmentSetupSecretPurposeLabel")}
            className="max-sm:col-start-1 max-sm:row-start-2"
          />
          <Button
            type="button"
            size="icon"
            variant="ghost"
            className={controlSizingClassName("icon", "cursor-pointer text-muted-foreground")}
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

function AddRepositorySelect({
  workspaces,
  workspaceId,
  onWorkspaceChange,
  addable,
  onAdd,
}: {
  workspaces: EditorWorkspaceOption[];
  workspaceId: string;
  onWorkspaceChange: (workspaceId: string) => void;
  addable: Repository[];
  onAdd: (repositoryId: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex shrink-0 gap-2 pb-1.5 max-sm:w-full">
      {workspaces.length > 1 && (
        <Select value={workspaceId} onValueChange={onWorkspaceChange}>
          <SelectTrigger
            className="max-w-40 max-sm:flex-1"
            aria-label={t("executors:environmentSetupWorkspace")}
          >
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
      <Select value="" onValueChange={onAdd} disabled={addable.length === 0}>
        <SelectTrigger
          className="max-sm:flex-1"
          aria-label={t("executors:environmentSetupAddRepository")}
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
    </div>
  );
}

function useScriptEditorTab(
  initialTarget: EnvironmentScriptTarget | undefined,
  repositories: RepositoryRow[],
  addable: Repository[],
  onAddRepository: (repository: Repository) => void,
  t: (key: string) => string,
) {
  const [tab, setTab] = useState(SHARED_TAB);
  useEffect(() => {
    if (initialTarget?.kind === "repository") {
      setTab(
        repositories.some((row) => row.repository_id === initialTarget.repositoryId)
          ? initialTarget.repositoryId
          : SHARED_TAB,
      );
      return;
    }
    setTab(SHARED_TAB);
  }, [initialTarget, repositories]);
  const index = repositories.findIndex((row) => row.repository_id === tab);
  const repository = repositories[index];
  const tabs = [
    { value: SHARED_TAB, label: t("executors:environmentSetupSharedScript") },
    ...repositories.map((row) => ({
      value: row.repository_id,
      label: row.name || row.repository_id,
    })),
  ];
  const add = (repositoryId: string) => {
    const added = addable.find((item) => item.id === repositoryId);
    if (!added) return;
    onAddRepository(added);
    setTab(added.id);
  };
  return { tab, setTab, index, repository, tabs, add };
}

export function ScriptEditorBody({
  workspaces,
  workspaceId,
  onWorkspaceChange,
  sharedScript,
  onSharedScriptChange,
  addable,
  onAddRepository,
  repositories,
  onUpdateRepository,
  onRemoveRepository,
  requiredSecrets,
  onSecretsChange,
  error,
  initialTarget,
  missingRepositoryScript = false,
}: {
  workspaces: EditorWorkspaceOption[];
  workspaceId: string;
  onWorkspaceChange: (workspaceId: string) => void;
  sharedScript: string;
  onSharedScriptChange: (value: string) => void;
  addable: Repository[];
  onAddRepository: (repository: Repository) => void;
  repositories: RepositoryRow[];
  onUpdateRepository: (index: number, patch: Partial<RepositoryRow>) => void;
  onRemoveRepository: (index: number) => void;
  requiredSecrets: SecretRow[];
  onSecretsChange: (rows: SecretRow[]) => void;
  error: string | null;
  initialTarget?: EnvironmentScriptTarget;
  missingRepositoryScript?: boolean;
}) {
  const { t } = useTranslation();
  const tabState = useScriptEditorTab(initialTarget, repositories, addable, onAddRepository, t);
  const { tab, setTab, index, repository, tabs, add } = tabState;
  return (
    <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-4 py-4">
      <EditorRepositoryTabs
        tabs={tabs}
        activeTab={repository ? tab : SHARED_TAB}
        onSelect={setTab}
        workspaces={workspaces}
        workspaceId={workspaceId}
        onWorkspaceChange={onWorkspaceChange}
        addable={addable}
        onAdd={add}
      />
      {missingRepositoryScript && (
        <p
          className="rounded-md border border-warning/40 bg-warning/10 p-2 text-xs"
          role="status"
          data-testid="environment-setup-removed-repository-notice"
        >
          {t("executors:environmentSetupScriptNoLongerAvailable")}
        </p>
      )}
      {repository ? (
        <RepositoryScriptPanel
          key={repository.repository_id}
          row={repository}
          onUpdate={(patch) => onUpdateRepository(index, patch)}
          onRemove={() => onRemoveRepository(index)}
        />
      ) : (
        <Textarea
          value={sharedScript}
          onChange={(event) => onSharedScriptChange(event.target.value)}
          placeholder={t("executors:environmentSetupSharedScriptPlaceholder")}
          aria-label={t("executors:environmentSetupSharedScript")}
          className={SCRIPT_CLASS}
          data-testid="environment-setup-shared-script-input"
        />
      )}
      <RequiredSecretsEditor rows={requiredSecrets} onChange={onSecretsChange} />
      {error && (
        <div role="alert" className="rounded-md bg-destructive/10 p-2 text-xs text-destructive">
          {error}
        </div>
      )}
    </div>
  );
}

function EditorRepositoryTabs({
  tabs,
  activeTab,
  onSelect,
  workspaces,
  workspaceId,
  onWorkspaceChange,
  addable,
  onAdd,
}: {
  tabs: Array<{ value: string; label: string }>;
  activeTab: string;
  onSelect: (tab: string) => void;
  workspaces: EditorWorkspaceOption[];
  workspaceId: string;
  onWorkspaceChange: (workspaceId: string) => void;
  addable: Repository[];
  onAdd: (repositoryId: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <SetupScriptTabs
      tabs={tabs}
      activeTab={activeTab}
      onSelect={onSelect}
      label={t("executors:environmentSetupScriptTitle")}
      testIdPrefix="environment-setup-editor-tab"
    >
      <AddRepositorySelect
        workspaces={workspaces}
        workspaceId={workspaceId}
        onWorkspaceChange={onWorkspaceChange}
        addable={addable}
        onAdd={onAdd}
      />
    </SetupScriptTabs>
  );
}
