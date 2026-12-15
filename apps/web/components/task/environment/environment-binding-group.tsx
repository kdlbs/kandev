"use client";

import { useTranslation } from "react-i18next";
import { IconBuilding, IconGitBranch, IconKey, IconWorld } from "@tabler/icons-react";
import { EnvironmentGroup, EnvironmentGroupNote, ReadOnlyHint } from "./environment-group";
import { EnvironmentHint } from "./environment-hint";
import { AddRowButton, EditRowButton } from "./environment-row-actions";
import { ConflictHint, EnvironmentRow, MissingReference, SecretReference } from "./environment-row";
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
}: {
  repositoryName: string;
  activeSessions: number | undefined;
}) {
  return <>{useBindingImpactText(repositoryName, activeSessions)}</>;
}

function scopeOf(row: BindingRow): { label: string; Icon: typeof IconKey } {
  if (row.ownerKind === "org") return { label: "task:envPanelBoundOrg", Icon: IconBuilding };
  if (row.scope === "workspace") return { label: "task:envPanelBoundWorkspace", Icon: IconKey };
  return { label: "task:envPanelBoundGlobal", Icon: IconWorld };
}

function BindingTarget({ row }: { row: BindingRow }) {
  const { t } = useTranslation();
  if (row.missing) return <MissingReference />;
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
  onAdd: (group: RepositoryBindingGroup) => void;
  onEdit: (group: RepositoryBindingGroup, row: BindingRow) => void;
};

function RepositoryBindings({
  group,
  activeSessions,
  actions,
}: {
  group: RepositoryBindingGroup;
  activeSessions: number | undefined;
  actions: BindingEditActions;
}) {
  const { t } = useTranslation();
  const { filter, pendingKeys } = useEnvironmentView();
  const impact = useBindingImpactText(group.repositoryName, activeSessions);
  const editable = actions.canEdit && !group.unavailable;
  const pending = (row: BindingRow) => pendingKeys.has(row.key);
  const visible = filterGroupRows(
    group.rows,
    (row) => ({
      pending: pending(row),
      conflict: Boolean(row.conflict),
      missing: row.missing,
    }),
    filter,
  );
  if (visible.hidden) return null;
  return (
    <EnvironmentGroup
      id={`repository-${group.repositoryId}`}
      title={group.repositoryName}
      kind={t("task:envPanelGroupRepository")}
      icon={<IconGitBranch aria-hidden />}
      rank={1}
      count={{ matched: visible.rows.length, total: visible.total }}
      pendingCount={group.rows.filter(pending).length}
      info={impact}
      states={
        !editable &&
        !group.unavailable && <ReadOnlyHint description={t("task:envPanelBindingsReadOnly")} />
      }
      actions={
        editable && (
          <AddRowButton
            label={t("task:envPanelAddBindingTo", { repository: group.repositoryName })}
            onClick={() => actions.onAdd(group)}
            testId={`env-binding-add-${group.repositoryId}`}
          />
        )
      }
    >
      {group.unavailable && (
        <EnvironmentGroupNote>{t("task:envPanelRepositoryUnavailable")}</EnvironmentGroupNote>
      )}
      {!group.unavailable && group.rows.length === 0 && (
        <EnvironmentGroupNote>{t("task:envPanelNoBindings")}</EnvironmentGroupNote>
      )}
      {visible.rows.map((row) => (
        <EnvironmentRow
          key={row.key}
          name={row.key}
          testId={`env-binding-${group.repositoryId}-${row.key}`}
          pending={pending(row)}
          value={<BindingTarget row={row} />}
          states={row.conflict && <ConflictHint origins={row.conflict} />}
          actions={
            editable && (
              <EditRowButton
                name={row.key}
                onClick={() => actions.onEdit(group, row)}
                testId={`env-binding-edit-${group.repositoryId}-${row.key}`}
              />
            )
          }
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
}: {
  groups: RepositoryBindingGroup[];
  activeSessionCounts: Record<string, number>;
  actions: BindingEditActions;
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
        />
      ))}
    </>
  );
}
