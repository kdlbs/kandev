"use client";

import { useTranslation } from "react-i18next";
import {
  IconArrowBarUp,
  IconBrandGit,
  IconFileText,
  IconLink,
  IconLinkOff,
} from "@tabler/icons-react";
import type { EnvFile, EnvFileEntry, EnvFileKind } from "@/lib/types/task-environment";
import type { EnvFilesState } from "./environment-remote";
import { EnvironmentGroup, EnvironmentGroupNote } from "./environment-group";
import { EnvironmentHint } from "./environment-hint";
import { EnvironmentRow, MaskedValue, MultilineHint } from "./environment-row";
import { AddRowButton, EditRowButton, IconAction } from "./environment-row-actions";
import { envFileGitWarning, filterGroupRows, type EnvFileGitWarning } from "./environment-filter";
import { canPromoteValue, envFileImpact, type EnvFileGroup } from "./environment-sources-model";
import { useEnvironmentView } from "./environment-view-context";

const KIND_LABEL: Record<EnvFileKind, string> = {
  worktree: "task:envPanelFileKindWorktree",
  shared: "task:envPanelFileKindShared",
  external: "task:envPanelFileKindExternal",
};

const KIND_ICON: Record<EnvFileKind, typeof IconFileText> = {
  worktree: IconFileText,
  shared: IconLink,
  external: IconLinkOff,
};

const GIT_COPY: Record<EnvFileGitWarning, { label: string; description: string }> = {
  not_ignored: {
    label: "task:envPanelGitNotIgnored",
    description: "task:envPanelImpactNotIgnoredFile",
  },
  tracked: { label: "task:envPanelFileTracked", description: "task:envPanelImpactTrackedFile" },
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
  const git = envFileGitWarning(file);
  if (git) statements.push(t(GIT_COPY[git].description));
  return statements.join(" ");
}

function KindHint({ file }: { file: EnvFile }) {
  const { t } = useTranslation();
  const Icon = KIND_ICON[file.kind];
  return (
    <EnvironmentHint
      label={t(KIND_LABEL[file.kind])}
      description={
        file.kind === "shared"
          ? t("task:envPanelLinkedTo", { target: file.link_target ?? file.path })
          : undefined
      }
      className={file.kind === "external" ? "text-destructive" : "text-muted-foreground"}
      testId="env-file-kind"
    >
      <Icon aria-hidden />
    </EnvironmentHint>
  );
}

function GitWarningHint({ warning }: { warning: EnvFileGitWarning }) {
  const { t } = useTranslation();
  return (
    <EnvironmentHint
      label={t(GIT_COPY[warning].label)}
      description={t(GIT_COPY[warning].description)}
      className="text-warning"
      testId="env-file-git-warning"
    >
      <IconBrandGit aria-hidden />
    </EnvironmentHint>
  );
}

export type EnvFileEditActions = {
  canEdit: boolean;
  canPromote: boolean;
  savedFileId: string | null;
  onAdd: (group: EnvFileGroup) => void;
  onEdit: (group: EnvFileGroup, entry: EnvFileEntry) => void;
  onPromote: (group: EnvFileGroup, entry: EnvFileEntry) => void;
};

function EntryValue({ entry }: { entry: EnvFileEntry }) {
  const { t } = useTranslation();
  if (entry.reason === "multiline") return null;
  if (entry.value === "") return <span className="font-sans">{t("task:envPanelEmptyValue")}</span>;
  return <MaskedValue />;
}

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
  return (
    <EnvironmentRow
      name={entry.key}
      testId={`env-file-entry-${fileId}-${entry.key}`}
      value={<EntryValue entry={entry} />}
      states={entry.reason === "multiline" && <MultilineHint />}
      actions={
        editable && (
          <>
            <EditRowButton
              name={entry.key}
              onClick={() => actions.onEdit(group, entry)}
              testId={`env-file-edit-${fileId}-${entry.key}`}
            />
            {promotable && (
              <IconAction
                label={t("task:envPanelPromoteNamed", { key: entry.key })}
                onClick={() => actions.onPromote(group, entry)}
                testId={`env-file-promote-${fileId}-${entry.key}`}
              >
                <IconArrowBarUp aria-hidden />
              </IconAction>
            )}
          </>
        )
      }
    />
  );
}

export function fileTestId(group: EnvFileGroup): string {
  return `${group.file.repository_name ?? ""}:${group.file.path}`;
}

function EnvFileView({ group, actions }: { group: EnvFileGroup; actions: EnvFileEditActions }) {
  const { t } = useTranslation();
  const { filter } = useEnvironmentView();
  const { file } = group;
  const id = fileTestId(group);
  const impact = useEnvFileImpact(file);
  const git = envFileGitWarning(file);
  const visible = filterGroupRows(file.entries, () => ({}), filter, { git: git !== null });
  if (visible.hidden) return null;
  const canAdd = actions.canEdit && file.kind !== "external" && !file.too_large;
  return (
    <EnvironmentGroup
      id={`file-${id}`}
      title={file.path}
      prefix={group.repositoryName ? `${group.repositoryName}/` : undefined}
      mono
      icon={<KindHint file={file} />}
      count={{ matched: visible.rows.length, total: visible.total }}
      states={git && <GitWarningHint warning={git} />}
      info={impact}
      actions={
        canAdd && (
          <AddRowButton
            label={t("task:envPanelAddKeyTo", { file: file.path })}
            onClick={() => actions.onAdd(group)}
            testId={`env-file-add-${id}`}
          />
        )
      }
    >
      <div data-testid={`env-file-${id}`}>
        {file.too_large && (
          <EnvironmentGroupNote>{t("task:envPanelFileTooLarge")}</EnvironmentGroupNote>
        )}
        {visible.rows.map((entry) => (
          <EnvFileEntryRow
            key={`${entry.key}:${entry.line}`}
            entry={entry}
            group={group}
            fileId={id}
            actions={actions}
          />
        ))}
        {actions.savedFileId === id && (
          <p className="px-3 py-1 pl-10 text-xs text-muted-foreground" role="status">
            {t("task:envPanelEnvFileSaved")}
          </p>
        )}
      </div>
    </EnvironmentGroup>
  );
}

/** One group per env file; loading, empty, and truncation states stay as text. */
export function EnvFileGroups({
  state,
  groups,
  actions,
}: {
  state: EnvFilesState;
  groups: EnvFileGroup[];
  actions: EnvFileEditActions;
}) {
  const { t } = useTranslation();
  const { filter } = useEnvironmentView();
  const showNotes = filter === null;
  if (state.status !== "ready") {
    if (!showNotes) return null;
    const note =
      state.status === "loading" ? "task:envPanelLoading" : "task:envPanelEnvFilesUnavailable";
    return (
      <EnvironmentGroupNote sectionItem testId={`env-files-${state.status}`}>
        {t(note)}
      </EnvironmentGroupNote>
    );
  }
  return (
    <>
      {showNotes && groups.length === 0 && !state.truncated && (
        <EnvironmentGroupNote sectionItem testId="env-files-empty">
          {t("task:envPanelEnvFilesEmpty")}
        </EnvironmentGroupNote>
      )}
      {groups.map((group) => (
        <EnvFileView key={fileTestId(group)} group={group} actions={actions} />
      ))}
      {showNotes && state.truncated && (
        <EnvironmentGroupNote sectionItem>
          {t("task:envPanelEnvFilesTruncated")}
        </EnvironmentGroupNote>
      )}
    </>
  );
}
