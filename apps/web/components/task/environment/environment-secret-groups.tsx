"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconEye, IconEyeOff } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { revealSecret } from "@/lib/api/domains/secrets-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { EnvironmentGroup, EnvironmentGroupNote } from "./environment-group";
import { EnvironmentRow, MaskedValue } from "./environment-row";
import { AddRowButton, EditRowButton } from "./environment-row-actions";
import type { SecretListState } from "./use-task-environment-sources";

type RevealState = { value: string | null; failed: boolean; busy: boolean };

function useSecretReveal(secret: SecretListItem, workspaceId: string | null) {
  const [state, setState] = useState<RevealState>({ value: null, failed: false, busy: false });
  const toggle = async () => {
    if (state.value !== null) {
      setState({ value: null, failed: false, busy: false });
      return;
    }
    setState((current) => ({ ...current, busy: true }));
    try {
      const response = await revealSecret(secret.id, {
        cache: "no-store",
        ...(secret.scope === "workspace" && workspaceId ? { workspaceId } : {}),
      });
      setState({ value: response.value, failed: false, busy: false });
    } catch {
      setState({ value: null, failed: true, busy: false });
    }
  };
  return { ...state, toggle };
}

export function SecretValue({
  secret,
  workspaceId,
}: {
  secret: SecretListItem;
  workspaceId: string | null;
}) {
  const { t } = useTranslation();
  const reveal = useSecretReveal(secret, workspaceId);
  const revealed = reveal.value !== null;
  const Icon = revealed ? IconEyeOff : IconEye;
  return (
    <>
      {revealed ? (
        <code className="max-w-48 truncate font-mono text-xs">{reveal.value}</code>
      ) : (
        <MaskedValue />
      )}
      {reveal.failed && (
        <span role="status" className="text-xs text-destructive">
          {t("task:envPanelRevealFailed")}
        </span>
      )}
      <Button
        type="button"
        variant="ghost"
        size="icon"
        disabled={reveal.busy}
        onClick={() => void reveal.toggle()}
        aria-label={t(revealed ? "task:envPanelHide" : "task:envPanelReveal", {
          name: secret.name,
        })}
      >
        <Icon aria-hidden />
      </Button>
    </>
  );
}

function OwnerBadge({ secret }: { secret: SecretListItem }) {
  const { t } = useTranslation();
  if (secret.owner_kind === "org") return null;
  const shared = secret.owner_kind === "workspace";
  return (
    <Badge variant="outline">
      {t(shared ? "task:envPanelOwnerShared" : "task:envPanelOwnerPersonal")}
    </Badge>
  );
}

export type SecretEditActions = {
  canCreate: boolean;
  canManage: (secret: SecretListItem) => boolean;
  onCreate: () => void;
  onEdit: (secret: SecretListItem) => void;
};

function SecretRowActions({
  secret,
  workspaceId,
  actions,
  prefix,
}: {
  secret: SecretListItem;
  workspaceId: string | null;
  actions?: SecretEditActions;
  prefix: string;
}) {
  return (
    <>
      <SecretValue secret={secret} workspaceId={workspaceId} />
      {actions?.canManage(secret) && (
        <EditRowButton
          name={secret.name}
          onClick={() => actions.onEdit(secret)}
          testId={`${prefix}-edit-${secret.id}`}
        />
      )}
    </>
  );
}

function SecretRows({
  state,
  workspaceId,
  prefix,
  actions,
}: {
  state: SecretListState;
  workspaceId: string | null;
  prefix: string;
  actions?: SecretEditActions;
}) {
  const { t } = useTranslation();
  if (state.status === "loading")
    return <EnvironmentGroupNote>{t("task:envPanelLoading")}</EnvironmentGroupNote>;
  if (state.status === "not_visible") {
    return <EnvironmentGroupNote>{t("task:envPanelNotVisible")}</EnvironmentGroupNote>;
  }
  if (state.items.length === 0) {
    return <EnvironmentGroupNote>{t("task:envPanelNoSecrets")}</EnvironmentGroupNote>;
  }
  return (
    <>
      {state.items.map((secret) => (
        <EnvironmentRow
          key={secret.id}
          name={secret.name}
          testId={`${prefix}-${secret.id}`}
          detail={
            actions && !actions.canManage(secret) ? t("task:envPanelSecretReadOnly") : undefined
          }
          badges={<OwnerBadge secret={secret} />}
          value={
            <SecretRowActions
              secret={secret}
              workspaceId={workspaceId}
              actions={actions}
              prefix={prefix}
            />
          }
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
  return (
    <EnvironmentGroup
      id="workspace-secrets"
      title={t("task:envPanelGroupWorkspaceSecrets")}
      scope={t("task:envPanelScopeWorkspace")}
      impact={t("task:envPanelImpactWorkspaceSecret")}
      settingsHref={workspaceId ? `/settings/workspace/${workspaceId}/secrets` : undefined}
    >
      <SecretRows
        state={state}
        workspaceId={workspaceId}
        prefix="env-workspace-secret"
        actions={actions}
      />
      {actions.canCreate && state.status === "ready" && (
        <AddRowButton
          label={t("settings:addSecret")}
          onClick={actions.onCreate}
          testId="env-workspace-secret-add"
        />
      )}
    </EnvironmentGroup>
  );
}

export function GlobalSecretsGroup({ state }: { state: SecretListState }) {
  const { t } = useTranslation();
  return (
    <EnvironmentGroup
      id="global-secrets"
      title={t("task:envPanelGroupGlobalSecrets")}
      scope={t("task:envPanelScopeGlobal")}
      impact={t("task:envPanelImpactGlobalSecret")}
      readOnly
      settingsHref="/settings/secrets"
      defaultOpen={false}
    >
      <SecretRows state={state} workspaceId={null} prefix="env-global-secret" />
    </EnvironmentGroup>
  );
}
