"use client";

import { useTranslation } from "react-i18next";
import { IconBuilding, IconGitBranch, IconKey, IconWorld } from "@tabler/icons-react";
import {
  EnvironmentGroup,
  EnvironmentGroupNote,
  EnvironmentRetryAction,
  ReadOnlyHint,
} from "./environment-group";
import { EnvironmentHint } from "./environment-hint";
import { AddRowButton, EditRowButton } from "./environment-row-actions";
import {
  ConflictHint,
  EnvironmentRow,
  MissingReference,
  ReferenceUnavailable,
  SecretReference,
  SourceDisposition,
} from "./environment-row";
import { filterGroupRows } from "./environment-filter";
import type { BindingRow, RepositoryBindingGroup } from "./environment-sources-model";
import { useEnvironmentView } from "./environment-view-context";

export function useBindingImpactText(
  repositoryName: string,
  activeSessions: number | undefined,
): string {
  const { t } = useTranslation();
  if (activeSessions === undefined) {
    return t("task:envPanelImpactBindingNoCount", { repository: repositoryName });
  }
  return t("task:envPanelImpactBinding", { repository: repositoryName, count: activeSessions });
}

export function BindingImpact({
  repositoryName,
  activeSessions,
  testId,
}: {
  repositoryName: string;
  activeSessions: number | undefined;
  testId?: string;
}) {
  return <span data-testid={testId}>{useBindingImpactText(repositoryName, activeSessions)}</span>;
}

function scopeOf(row: BindingRow): { label: string; Icon: typeof IconKey } {
  if (row.ownerKind === "org") return { label: "task:envPanelBoundOrg", Icon: IconBuilding };
  if (row.scope === "workspace") return { label: "task:envPanelBoundWorkspace", Icon: IconKey };
  return { label: "task:envPanelBoundGlobal", Icon: IconWorld };
}

function BindingTarget({ row }: { row: BindingRow }) {
  const { t } = useTranslation();
  if (row.referenceStatus === "missing") return <MissingReference />;
  if (row.referenceStatus === "loading" || row.referenceStatus === "not_visible") {
    return <ReferenceUnavailable loading={row.referenceStatus === "loading"} />;
  }
  const { label, Icon } = scopeOf(row);
  const name = row.secretName ?? "";
  return (
    <SecretReference
      name={name}
      icon={
        <EnvironmentHint
          label={t(label, { name })}
          className="-mx-0.5 text-muted-foreground pointer-coarse:-mx-3.5"
        >
          <Icon aria-hidden />
        </EnvironmentHint>
      }
    />
  );
}

export type BindingEditActions = {
  canEdit: boolean;
  onAdd: (group: RepositoryBindingGroup, trigger: HTMLElement) => void;
  onEdit: (group: RepositoryBindingGroup, row: BindingRow, trigger: HTMLElement) => void;
};

function RepositoryBindingActions({
  group,
  canShowName,
  editable,
  actions,
  retryRepositories,
  retrySecretMetadata,
}: {
  group: RepositoryBindingGroup;
  canShowName: boolean;
  editable: boolean;
  actions: BindingEditActions;
  retryRepositories: () => void;
  retrySecretMetadata: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      {editable && (
        <AddRowButton
          label={t("task:envPanelAddBindingTo", { repository: group.repositoryName })}
          onClick={(event) => actions.onAdd(group, event.currentTarget)}
          testId={`env-binding-add-${group.repositoryId}`}
        />
      )}
      {group.status === "unavailable" && (
        <EnvironmentRetryAction
          onRetry={retryRepositories}
          testId={`env-retry-repository-${group.repositoryId}`}
        />
      )}
      {canShowName && group.rows.some((row) => row.referenceStatus === "not_visible") && (
        <EnvironmentRetryAction
          onRetry={retrySecretMetadata}
          testId={`env-retry-secret-metadata-${group.repositoryId}`}
        />
      )}
    </>
  );
}

function RepositoryBindingNotes({
  group,
  canShowName,
}: {
  group: RepositoryBindingGroup;
  canShowName: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      {group.status === "loading" && (
        <EnvironmentGroupNote>{t("task:envPanelLoading")}</EnvironmentGroupNote>
      )}
      {group.status === "unavailable" && (
        <EnvironmentGroupNote>{t("task:envPanelRepositoryUnavailable")}</EnvironmentGroupNote>
      )}
      {canShowName && group.rows.length === 0 && (
        <EnvironmentGroupNote>{t("task:envPanelNoBindings")}</EnvironmentGroupNote>
      )}
    </>
  );
}

function RepositoryBindingRow({
  group,
  row,
  pending,
  editable,
  actions,
}: {
  group: RepositoryBindingGroup;
  row: BindingRow;
  pending: boolean;
  editable: boolean;
  actions: BindingEditActions;
}) {
  const states = (row.conflict || row.disposition) && (
    <>
      {row.conflict && <ConflictHint origins={row.conflict} />}
      <SourceDisposition
        disposition={row.disposition}
        testId={`env-disposition-repository-${group.repositoryId}-${row.key}`}
      />
    </>
  );
  const editAction = editable && (
    <EditRowButton
      name={row.key}
      onClick={(event) => actions.onEdit(group, row, event.currentTarget)}
      testId={`env-binding-edit-${group.repositoryId}-${row.key}`}
    />
  );
  return (
    <EnvironmentRow
      name={row.key}
      testId={`env-binding-${group.repositoryId}-${row.key}`}
      pending={pending}
      value={<BindingTarget row={row} />}
      states={states}
      actions={editAction}
    />
  );
}

function RepositoryBindings({
  group,
  activeSessions,
  actions,
  retryRepositories,
  retrySecretMetadata,
}: {
  group: RepositoryBindingGroup;
  activeSessions: number | undefined;
  actions: BindingEditActions;
  retryRepositories: () => void;
  retrySecretMetadata: () => void;
}) {
  const { t } = useTranslation();
  const { filter, pendingKeys } = useEnvironmentView();
  const canShowName = group.status === "ready";
  const repositoryName = canShowName ? group.repositoryName : t("task:envPanelGroupRepository");
  const impact = useBindingImpactText(group.repositoryName, activeSessions);
  const editable = actions.canEdit && canShowName;
  const pendingFor = (row: BindingRow) => pendingKeys.has(row.key);
  const visible = filterGroupRows(
    group.rows,
    (row) => ({ pending: pendingFor(row), conflict: Boolean(row.conflict), missing: row.missing }),
    filter,
  );
  const secretMetadataUnavailable = group.rows.some((row) => row.referenceStatus === "not_visible");
  if (visible.hidden && group.status === "ready" && !secretMetadataUnavailable) return null;
  return (
    <EnvironmentGroup
      id={`repository-${group.repositoryId}`}
      title={repositoryName}
      kind={canShowName ? t("task:envPanelGroupRepository") : undefined}
      icon={<IconGitBranch aria-hidden />}
      rank={1}
      count={{ matched: visible.rows.length, total: visible.total }}
      pendingCount={group.rows.filter(pendingFor).length}
      info={canShowName ? impact : undefined}
      states={
        !editable &&
        !group.unavailable && <ReadOnlyHint description={t("task:envPanelBindingsReadOnly")} />
      }
      actions={
        <RepositoryBindingActions
          group={group}
          canShowName={canShowName}
          editable={editable}
          actions={actions}
          retryRepositories={retryRepositories}
          retrySecretMetadata={retrySecretMetadata}
        />
      }
    >
      <RepositoryBindingNotes group={group} canShowName={canShowName} />
      {visible.rows.map((row) => (
        <RepositoryBindingRow
          key={row.key}
          group={group}
          row={row}
          pending={pendingFor(row)}
          editable={editable}
          actions={actions}
        />
      ))}
    </EnvironmentGroup>
  );
}

/** One rank-1 group per attached repository. */
export function RepositoryBindingGroups({
  groups,
  activeSessionCounts,
  actions,
  retryRepositories,
  retrySecretMetadata,
}: {
  groups: RepositoryBindingGroup[];
  activeSessionCounts: Record<string, number>;
  actions: BindingEditActions;
  retryRepositories: () => void;
  retrySecretMetadata: () => void;
}) {
  const { t } = useTranslation();
  const { filter } = useEnvironmentView();
  if (groups.length === 0) {
    return filter ? null : (
      <EnvironmentGroupNote sectionItem>{t("task:envPanelNoRepositories")}</EnvironmentGroupNote>
    );
  }
  return (
    <>
      {groups.map((group) => (
        <RepositoryBindings
          key={group.repositoryId}
          group={group}
          activeSessions={activeSessionCounts[group.repositoryId]}
          actions={actions}
          retryRepositories={retryRepositories}
          retrySecretMetadata={retrySecretMetadata}
        />
      ))}
    </>
  );
}
