"use client";

import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { EnvironmentGroup, EnvironmentGroupNote } from "./environment-group";
import { AddRowButton, EditRowButton } from "./environment-row-actions";
import { ConflictBadge, EnvironmentRow, MaskedValue } from "./environment-row";
import type { BindingRow, RepositoryBindingGroup } from "./environment-sources-model";

export function BindingImpact({
  repositoryName,
  activeSessions,
}: {
  repositoryName: string;
  activeSessions: number | undefined;
}) {
  const { t } = useTranslation();
  if (activeSessions === undefined) {
    return <>{t("task:envPanelImpactBindingNoCount", { repository: repositoryName })}</>;
  }
  return (
    <>{t("task:envPanelImpactBinding", { repository: repositoryName, count: activeSessions })}</>
  );
}

function BindingScopeBadge({ row }: { row: BindingRow }) {
  const { t } = useTranslation();
  if (row.missing) return <Badge variant="destructive">{t("task:envPanelMissingSecret")}</Badge>;
  let label = "task:envPanelScopeGlobal";
  if (row.ownerKind === "org") label = "settings:orgSecretOwner";
  else if (row.scope === "workspace") label = "task:envPanelScopeWorkspace";
  return <Badge variant="outline">{t(label)}</Badge>;
}

export type BindingEditActions = {
  canEdit: boolean;
  onAdd: (group: RepositoryBindingGroup) => void;
  onEdit: (group: RepositoryBindingGroup, row: BindingRow) => void;
};

function BindingRowView({
  row,
  repositoryId,
  onEdit,
}: {
  row: BindingRow;
  repositoryId: string;
  onEdit?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <EnvironmentRow
      name={row.key}
      testId={`env-binding-${repositoryId}-${row.key}`}
      detail={
        row.missing
          ? t("task:envPanelMissingSecretDetail")
          : t("task:envPanelBoundTo", { name: row.secretName ?? "" })
      }
      badges={
        <>
          <BindingScopeBadge row={row} />
          {row.conflict && <ConflictBadge origins={row.conflict} />}
        </>
      }
      value={row.missing ? undefined : <MaskedValue />}
      actions={
        onEdit && (
          <EditRowButton
            name={row.key}
            onClick={onEdit}
            testId={`env-binding-edit-${repositoryId}-${row.key}`}
          />
        )
      }
    />
  );
}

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
  const editable = actions.canEdit && !group.unavailable;
  return (
    <div className="space-y-1.5" data-testid={`env-binding-repository-${group.repositoryId}`}>
      <div className="text-xs font-medium">{group.repositoryName}</div>
      <p className="text-xs text-muted-foreground">
        <BindingImpact repositoryName={group.repositoryName} activeSessions={activeSessions} />
      </p>
      {group.unavailable && (
        <EnvironmentGroupNote>{t("task:envPanelRepositoryUnavailable")}</EnvironmentGroupNote>
      )}
      {!group.unavailable && group.rows.length === 0 && (
        <EnvironmentGroupNote>{t("task:envPanelNoBindings")}</EnvironmentGroupNote>
      )}
      {group.rows.map((row) => (
        <BindingRowView
          key={row.key}
          row={row}
          repositoryId={group.repositoryId}
          onEdit={editable ? () => actions.onEdit(group, row) : undefined}
        />
      ))}
      {editable ? (
        <AddRowButton
          label={t("task:envPanelAddBinding")}
          onClick={() => actions.onAdd(group)}
          testId={`env-binding-add-${group.repositoryId}`}
        />
      ) : (
        !group.unavailable && (
          <EnvironmentGroupNote>{t("task:envPanelBindingsReadOnly")}</EnvironmentGroupNote>
        )
      )}
    </div>
  );
}

export function RepositoryBindingsGroup({
  groups,
  activeSessionCounts,
  actions,
}: {
  groups: RepositoryBindingGroup[];
  activeSessionCounts: Record<string, number>;
  actions: BindingEditActions;
}) {
  const { t } = useTranslation();
  return (
    <EnvironmentGroup
      id="repository-bindings"
      title={t("task:envPanelGroupRepositoryBindings")}
      scope={t("task:envPanelScopeRepository")}
    >
      {groups.length === 0 && (
        <EnvironmentGroupNote>{t("task:envPanelNoRepositories")}</EnvironmentGroupNote>
      )}
      {groups.map((group) => (
        <RepositoryBindings
          key={group.repositoryId}
          group={group}
          activeSessions={activeSessionCounts[group.repositoryId]}
          actions={actions}
        />
      ))}
    </EnvironmentGroup>
  );
}
