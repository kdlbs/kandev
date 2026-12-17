"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import { type ApiToken, type ExternalAgentManagementGrant } from "@/lib/api/domains/auth-api";
import { formatDateTime } from "@/lib/i18n/formats";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsErrorText } from "@/components/settings/settings-typography";
import Link from "@/components/routing/app-link";
import { formatTokenExpiration } from "./api-tokens-expiration";

function tokenAccessLabel(token: ApiToken, t: (key: string) => string) {
  switch (token.access) {
    case "read":
      return t("account:accessRead");
    case "create":
      return t("account:accessCreate");
    case "create_and_start":
      return t("account:accessCreateAndStart");
    case "manage":
      return t("account:accessManage");
    default:
      return "";
  }
}

const managementGrantLabelKeys: Record<ExternalAgentManagementGrant, string> = {
  tasks: "account:managementTasks",
  sessions: "account:managementSessions",
  workspaces: "account:managementWorkspaces",
  agent_profiles: "account:managementAgentProfiles",
  configure_execution: "account:managementConfigureExecution",
  delete: "account:managementPermanentDeletion",
};

function tokenWorkspaceLabel(token: ApiToken, t: (key: string) => string) {
  if (token.workspace_scope?.mode === "all_accessible") {
    return t("account:workspaceAllAccessible");
  }
  const legacyName = token.status === "workspace_unavailable" ? undefined : token.workspace_name;
  const names = token.workspace_names ?? (legacyName ? [legacyName] : []);
  return names.length > 0 ? names.join(", ") : t("account:workspaceUnavailable");
}

function tokenStatusLabel(token: ApiToken, t: (key: string) => string) {
  switch (token.status) {
    case "expired":
      return t("account:statusExpired");
    case "workspace_unavailable":
      return t("account:statusWorkspaceUnavailable");
    default:
      return "";
  }
}

function hasReadOnlyAccess(token: ApiToken) {
  return (
    token.access === "manage" &&
    token.can_manage === false &&
    token.status !== "expired" &&
    (token.workspace_names?.length ?? 0) > 0
  );
}

function RevokeTokenAction({
  id,
  onRevoke,
}: {
  id: string;
  onRevoke: (id: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [status, setStatus] = useState<"idle" | "pending" | "failed">("idle");
  const pending = status === "pending";
  const revoke = async () => {
    setStatus("pending");
    try {
      await onRevoke(id);
      setStatus("idle");
    } catch {
      setStatus("failed");
    }
  };
  return (
    <div className="flex flex-col items-start gap-1 sm:items-end">
      <Button
        size="sm"
        variant="ghost"
        className={settingsActionClassName("cursor-pointer text-destructive")}
        onClick={() => void revoke()}
        disabled={pending}
        aria-busy={pending}
        data-testid="api-tokens-revoke"
      >
        {pending && <Spinner className="size-3" aria-hidden="true" />}
        {t("account:revoke")}
      </Button>
      {status === "failed" && (
        <SettingsErrorText>{t("account:couldNotRevokeToken")}</SettingsErrorText>
      )}
    </div>
  );
}

export function TokenRow({
  token,
  onRevoke,
}: {
  token: ApiToken;
  onRevoke: (id: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  const external = token.kind === "external_agent";
  const status = external ? tokenStatusLabel(token, t) : "";
  return (
    <div
      className="flex flex-col gap-2 py-3 sm:flex-row sm:items-center sm:justify-between"
      data-testid="api-tokens-row"
    >
      <div className="min-w-0 space-y-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="truncate text-sm font-medium">{token.name}</span>
          <Badge variant="outline" data-testid="api-tokens-kind">
            {external ? t("account:externalAgent") : t("account:personalAccessToken")}
          </Badge>
          {status && (
            <Badge variant="destructive" data-testid="api-tokens-status">
              {status}
            </Badge>
          )}
        </div>
        <div className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
          {external ? (
            <>
              <span data-testid="api-tokens-workspace-scope">{tokenWorkspaceLabel(token, t)}</span>
              {typeof token.unavailable_workspace_count === "number" &&
                token.unavailable_workspace_count > 0 && (
                  <span data-testid="api-tokens-unavailable-workspaces">
                    {t("account:unavailableWorkspaceCount", {
                      count: token.unavailable_workspace_count,
                    })}
                  </span>
                )}
              <span>{tokenAccessLabel(token, t)}</span>
              {token.management_grants && token.management_grants.length > 0 && (
                <span data-testid="api-tokens-management-grants">
                  {token.management_grants
                    .map((grant) => t(managementGrantLabelKeys[grant]))
                    .join(", ")}
                </span>
              )}
              {hasReadOnlyAccess(token) && (
                <span data-testid="api-tokens-read-only-access">{t("account:readOnlyAccess")}</span>
              )}
              <span data-testid="api-tokens-row-expiration">
                {formatTokenExpiration(token.expires_at, t)}
              </span>
            </>
          ) : (
            <>
              <span>
                {t("account:created")} {formatDateTime(token.created_at)}
              </span>
              <span>
                {t("account:lastUsed")}{" "}
                {token.last_used_at ? formatDateTime(token.last_used_at) : t("account:never")}
              </span>
              <span data-testid="api-tokens-row-expiration">
                {formatTokenExpiration(token.expires_at, t)}
              </span>
            </>
          )}
        </div>
      </div>
      <RevokeTokenAction id={token.id} onRevoke={onRevoke} />
    </div>
  );
}

export function ApiTokensDisabled() {
  const { t } = useTranslation();
  return (
    <div className="space-y-3 text-sm text-muted-foreground" data-testid="api-tokens-disabled">
      <p>{t("account:enableAuthenticationForTokens")}</p>
      <Button asChild variant="outline" className="cursor-pointer">
        <Link href="/settings/system/feature-toggles">{t("account:openFeatureToggles")}</Link>
      </Button>
    </div>
  );
}
