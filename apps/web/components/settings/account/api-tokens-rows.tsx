"use client";

import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { type ApiToken } from "@/lib/api/domains/auth-api";
import { formatDateTime } from "@/lib/i18n/formats";
import { settingsActionClassName } from "@/components/settings/settings-control";
import Link from "@/components/routing/app-link";

function tokenAccessLabel(token: ApiToken, t: (key: string) => string) {
  switch (token.access) {
    case "read":
      return t("account:accessRead");
    case "create":
      return t("account:accessCreate");
    case "create_and_start":
      return t("account:accessCreateAndStart");
    default:
      return "";
  }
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

export function TokenRow({ token, onRevoke }: { token: ApiToken; onRevoke: (id: string) => void }) {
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
              <span>{token.workspace_name || t("account:workspaceUnavailable")}</span>
              <span>{tokenAccessLabel(token, t)}</span>
              {token.expires_at && (
                <span>
                  {t("account:expires")} {formatDateTime(token.expires_at)}
                </span>
              )}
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
            </>
          )}
        </div>
      </div>
      <Button
        size="sm"
        variant="ghost"
        className={settingsActionClassName(
          "cursor-pointer self-start text-destructive sm:self-auto",
        )}
        onClick={() => onRevoke(token.id)}
        data-testid="api-tokens-revoke"
      >
        {t("account:revoke")}
      </Button>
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
