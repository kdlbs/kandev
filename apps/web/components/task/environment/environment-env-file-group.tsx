"use client";

import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import type { EnvFile, EnvFileEntry, EnvFileKind } from "@/lib/types/task-environment";
import type { EnvFilesState } from "./environment-remote";
import { EnvironmentGroup, EnvironmentGroupNote } from "./environment-group";
import { EnvironmentRow, MaskedValue } from "./environment-row";
import { AddRowButton, EditRowButton } from "./environment-row-actions";
import { canPromoteValue, envFileImpact, type EnvFileGroup } from "./environment-sources-model";

const KIND_LABEL: Record<EnvFileKind, string> = {
  worktree: "task:envPanelFileKindWorktree",
  shared: "task:envPanelFileKindShared",
  external: "task:envPanelFileKindExternal",
};

/** The impact statements for editing a file, as one sentence run. */
export function useEnvFileImpact(file: EnvFile): string {
  const { t } = useTranslation();
  const impact = envFileImpact(file);
  const statements: string[] = [];
  if (impact.kind === "worktree") statements.push(t("task:envPanelImpactWorktreeFile"));
  if (impact.kind === "shared") {
    statements.push(t("task:envPanelImpactSharedFile", { target: file.link_target ?? file.path }));
  }
  if (impact.kind === "external") statements.push(t("task:envPanelImpactExternalFile"));
  if (impact.tracked) statements.push(t("task:envPanelImpactTrackedFile"));
  return statements.join(" ");
}

function EnvFileImpactText({ file }: { file: EnvFile }) {
  return <p className="text-xs text-muted-foreground">{useEnvFileImpact(file)}</p>;
}

export type EnvFileEditActions = {
  canEdit: boolean;
  canPromote: boolean;
  savedFileId: string | null;
  onAdd: (group: EnvFileGroup) => void;
  onEdit: (group: EnvFileGroup, entry: EnvFileEntry) => void;
  onPromote: (group: EnvFileGroup, entry: EnvFileEntry) => void;
};

function EnvFileEntryRow({
  entry,
  group,
  fileId,
  actions,
}: {
  entry: EnvFileEntry;
  group: EnvFileGroup;
  fileId: string;
  actions: EnvFileEditActions;
}) {
  const { t } = useTranslation();
  const editable = actions.canEdit && entry.editable && group.file.kind !== "external";
  const promotable =
    editable && actions.canPromote && group.repositoryId !== null && canPromoteValue(entry.value);
  const multiline = entry.reason === "multiline";
  return (
    <EnvironmentRow
      name={entry.key}
      testId={`env-file-entry-${fileId}-${entry.key}`}
      detail={multiline ? t("task:envPanelMultiline") : undefined}
      value={!multiline && entry.value === "" ? t("task:envPanelEmptyValue") : <MaskedValue />}
      actions={
        <>
          {editable && (
            <EditRowButton
              name={entry.key}
              onClick={() => actions.onEdit(group, entry)}
              testId={`env-file-edit-${fileId}-${entry.key}`}
            />
          )}
          {promotable && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => actions.onPromote(group, entry)}
              className="pointer-coarse:min-h-11"
              data-testid={`env-file-promote-${fileId}-${entry.key}`}
            >
              {t("task:envPanelPromote")}
            </Button>
          )}
        </>
      }
    />
  );
}

export function fileTestId(group: EnvFileGroup): string {
  return `${group.file.repository_name ?? ""}:${group.file.path}`;
}

function EnvFileView({ group, actions }: { group: EnvFileGroup; actions: EnvFileEditActions }) {
  const { t } = useTranslation();
  const { file } = group;
  const id = fileTestId(group);
  return (
    <div className="space-y-1.5" data-testid={`env-file-${id}`}>
      <div className="flex flex-wrap items-center gap-2">
        <code className="break-all font-mono text-xs font-medium">
          {group.repositoryName ? `${group.repositoryName}/${file.path}` : file.path}
        </code>
        <Badge variant="outline">{t(KIND_LABEL[file.kind])}</Badge>
        {file.tracked && <Badge variant="secondary">{t("task:envPanelFileTracked")}</Badge>}
      </div>
      <EnvFileImpactText file={file} />
      {file.too_large && (
        <EnvironmentGroupNote>{t("task:envPanelFileTooLarge")}</EnvironmentGroupNote>
      )}
      {file.entries.map((entry) => (
        <EnvFileEntryRow
          key={`${entry.key}:${entry.line}`}
          entry={entry}
          group={group}
          fileId={id}
          actions={actions}
        />
      ))}
      {actions.savedFileId === id && (
        <p className="text-xs text-muted-foreground" role="status">
          {t("task:envPanelEnvFileSaved")}
        </p>
      )}
      {actions.canEdit && file.kind !== "external" && !file.too_large && (
        <AddRowButton
          label={t("task:envPanelAddKey")}
          onClick={() => actions.onAdd(group)}
          testId={`env-file-add-${id}`}
        />
      )}
    </div>
  );
}

function EnvFilesBody({
  state,
  groups,
  actions,
}: {
  state: EnvFilesState;
  groups: EnvFileGroup[];
  actions: EnvFileEditActions;
}) {
  const { t } = useTranslation();
  if (state.status === "loading") {
    return <EnvironmentGroupNote>{t("task:envPanelLoading")}</EnvironmentGroupNote>;
  }
  if (state.status === "unavailable") {
    return <EnvironmentGroupNote>{t("task:envPanelEnvFilesUnavailable")}</EnvironmentGroupNote>;
  }
  return (
    <>
      {groups.length === 0 && !state.truncated && (
        <EnvironmentGroupNote>{t("task:envPanelEnvFilesEmpty")}</EnvironmentGroupNote>
      )}
      {groups.map((group) => (
        <EnvFileView key={fileTestId(group)} group={group} actions={actions} />
      ))}
      {state.truncated && (
        <EnvironmentGroupNote>{t("task:envPanelEnvFilesTruncated")}</EnvironmentGroupNote>
      )}
    </>
  );
}

export function EnvFilesGroup({
  state,
  groups,
  actions,
}: {
  state: EnvFilesState;
  groups: EnvFileGroup[];
  actions: EnvFileEditActions;
}) {
  const { t } = useTranslation();
  return (
    <EnvironmentGroup
      id="env-files"
      title={t("task:envPanelGroupEnvFiles")}
      scope={t("task:envPanelScopeFiles")}
      impact={t("task:envPanelEnvFilesNote")}
    >
      <EnvFilesBody state={state} groups={groups} actions={actions} />
    </EnvironmentGroup>
  );
}
