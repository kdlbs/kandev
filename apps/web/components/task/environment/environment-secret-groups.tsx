"use client";

import { useTranslation } from "react-i18next";
import { IconEye, IconEyeOff, IconKey, IconUser, IconUsers, IconWorld } from "@tabler/icons-react";
import { useSecretReveal } from "@/components/settings/use-secret-reveal";
import type { SecretListItem } from "@/lib/types/http-secrets";
import {
  EnvironmentGroup,
  EnvironmentGroupNote,
  ReadOnlyHint,
  SettingsLink,
} from "./environment-group";
import { EnvironmentHint } from "./environment-hint";
import { EnvironmentRow, MaskedValue } from "./environment-row";
import { AddRowButton, EditRowButton, IconAction } from "./environment-row-actions";
import { filterGroupRows } from "./environment-filter";
import { useEnvironmentView } from "./environment-view-context";
import type { SecretListState } from "./use-task-environment-sources";

function OwnerHint({ secret }: { secret: SecretListItem }) {
  const { t } = useTranslation();
  if (secret.owner_kind === "org") return null;
  const shared = secret.owner_kind === "workspace";
  const Icon = shared ? IconUsers : IconUser;
  return (
    <EnvironmentHint
      label={t(shared ? "task:envPanelOwnerShared" : "task:envPanelOwnerPersonal")}
      description={t(shared ? "task:envPanelOwnerSharedInfo" : "task:envPanelOwnerPersonalInfo")}
      className="text-muted-foreground"
    >
      <Icon aria-hidden />
    </EnvironmentHint>
  );
}

export type SecretEditActions = {
  canCreate: boolean;
  canManage: (secret: SecretListItem) => boolean;
  onCreate: () => void;
  onEdit: (secret: SecretListItem) => void;
};

function SecretRow({
  secret,
  workspaceId,
  prefix,
  actions,
  pending,
}: {
  secret: SecretListItem;
  workspaceId: string | null;
  prefix: string;
  actions?: SecretEditActions;
  pending: boolean;
}) {
  const { t } = useTranslation();
  const reveal = useSecretReveal(secret.id, secret.scope === "workspace" ? workspaceId : null);
  const revealed = reveal.value !== null;
  const manageable = actions?.canManage(secret) ?? false;
  return (
    <EnvironmentRow
      name={secret.name}
      testId={`${prefix}-${secret.id}`}
      pending={pending}
      value={
        <>
          {revealed ? (
            <span className="truncate text-foreground">{reveal.value}</span>
          ) : (
            <MaskedValue />
          )}
          {reveal.failed && (
            <span role="status" className="truncate font-sans text-destructive">
              {t("task:envPanelRevealFailed")}
            </span>
          )}
        </>
      }
      states={
        <>
          <OwnerHint secret={secret} />
          {actions && !manageable && (
            <ReadOnlyHint description={t("task:envPanelSecretReadOnly")} />
          )}
        </>
      }
      actions={
        <>
          <IconAction
            label={t(revealed ? "task:envPanelHide" : "task:envPanelReveal", {
              name: secret.name,
            })}
            disabled={reveal.busy}
            onClick={() => void reveal.toggle()}
          >
            {revealed ? <IconEyeOff aria-hidden /> : <IconEye aria-hidden />}
          </IconAction>
          {actions && manageable && (
            <EditRowButton
              name={secret.name}
              onClick={() => actions.onEdit(secret)}
              testId={`${prefix}-edit-${secret.id}`}
            />
          )}
        </>
      }
    />
  );
}

function SecretStatusNote({ state }: { state: SecretListState }) {
  const { t } = useTranslation();
  if (state.status === "loading") {
    return <EnvironmentGroupNote>{t("task:envPanelLoading")}</EnvironmentGroupNote>;
  }
  if (state.status === "not_visible") {
    return <EnvironmentGroupNote>{t("task:envPanelNotVisible")}</EnvironmentGroupNote>;
  }
  return <EnvironmentGroupNote>{t("task:envPanelNoSecrets")}</EnvironmentGroupNote>;
}

function useVisibleSecrets(state: SecretListState) {
  const { filter, pendingSecretIds } = useEnvironmentView();
  const pending = (secret: SecretListItem) => pendingSecretIds.has(secret.id);
  const visible = filterGroupRows(state.items, (secret) => ({ pending: pending(secret) }), filter);
  return { visible, pending, pendingCount: state.items.filter(pending).length };
}

function SecretRows({
  rows,
  state,
  workspaceId,
  prefix,
  actions,
  pending,
}: {
  rows: SecretListItem[];
  state: SecretListState;
  workspaceId: string | null;
  prefix: string;
  actions?: SecretEditActions;
  pending: (secret: SecretListItem) => boolean;
}) {
  if (rows.length === 0) return <SecretStatusNote state={state} />;
  return (
    <>
      {rows.map((secret) => (
        <SecretRow
          key={secret.id}
          secret={secret}
          workspaceId={workspaceId}
          prefix={prefix}
          actions={actions}
          pending={pending(secret)}
        />
      ))}
    </>
  );
}

export function WorkspaceSecretsGroup({
  state,
  workspaceId,
  actions,
}: {
  state: SecretListState;
  workspaceId: string | null;
  actions: SecretEditActions;
}) {
  const { t } = useTranslation();
  const { visible, pending, pendingCount } = useVisibleSecrets(state);
  if (visible.hidden) return null;
  const title = t("task:envPanelGroupWorkspaceSecrets");
  return (
    <EnvironmentGroup
      id="workspace-secrets"
      title={title}
      icon={<IconKey aria-hidden />}
      count={{ matched: visible.rows.length, total: visible.total }}
      pendingCount={pendingCount}
      info={t("task:envPanelImpactWorkspaceSecret")}
      actions={
        <>
          {actions.canCreate && state.status === "ready" && (
            <AddRowButton
              label={t("settings:addSecret")}
              onClick={actions.onCreate}
              testId="env-workspace-secret-add"
            />
          )}
          {workspaceId && (
            <SettingsLink href={`/settings/workspace/${workspaceId}/secrets`} name={title} />
          )}
        </>
      }
    >
      <SecretRows
        rows={visible.rows}
        state={state}
        workspaceId={workspaceId}
        prefix="env-workspace-secret"
        actions={actions}
        pending={pending}
      />
    </EnvironmentGroup>
  );
}

export function GlobalSecretsGroup({ state }: { state: SecretListState }) {
  const { t } = useTranslation();
  const { visible, pending, pendingCount } = useVisibleSecrets(state);
  if (visible.hidden) return null;
  const title = t("task:envPanelGroupGlobalSecrets");
  return (
    <EnvironmentGroup
      id="global-secrets"
      title={title}
      icon={<IconWorld aria-hidden />}
      count={{ matched: visible.rows.length, total: visible.total }}
      pendingCount={pendingCount}
      info={t("task:envPanelImpactGlobalSecret")}
      states={<ReadOnlyHint description={t("task:envPanelGlobalReadOnly")} />}
      actions={<SettingsLink href="/settings/secrets" name={title} />}
      defaultOpen={false}
    >
      <SecretRows
        rows={visible.rows}
        state={state}
        workspaceId={null}
        prefix="env-global-secret"
        pending={pending}
      />
    </EnvironmentGroup>
  );
}
