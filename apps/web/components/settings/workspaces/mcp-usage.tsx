"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronRight, IconRefresh } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import Link from "@/components/routing/app-link";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { useMCPUsage } from "@/hooks/domains/workspace/use-mcp-usage";
import { mcpUsageOwnerHref } from "@/lib/mcp/management-links";
import type { MCPOwnerUsage, MCPSelectionScope } from "@/lib/types/http-mcp";

const SCOPE_KEYS = {
  profile: "settings:mcpUsageProfiles",
  repository: "settings:mcpUsageRepositories",
  task: "settings:mcpUsageTasks",
  task_session: "settings:mcpUsageSessions",
} as const;
const SCOPES: MCPSelectionScope[] = ["profile", "repository", "task", "task_session"];
const ACTION_CLASS = controlSizingClassName("standard", "cursor-pointer");

function UsageOwner({
  owner,
  workspaceId,
  stale,
}: {
  owner: MCPOwnerUsage;
  workspaceId: string;
  stale: boolean;
}) {
  const { t } = useTranslation();
  const href = stale ? null : mcpUsageOwnerHref(owner, workspaceId);
  const content = (
    <>
      <span className="min-w-0 flex-1 wrap-anywhere">
        {owner.display_name || t("settings:mcpUnnamedOwner")}
        {owner.owner_state !== "available" && (
          <span className="ml-2 text-xs text-muted-foreground">
            {t(owner.owner_state === "disabled" ? "settings:mcpDisabled" : "tasks:archived")}
          </span>
        )}
      </span>
      {href ? (
        <IconChevronRight className="size-4 shrink-0" aria-hidden />
      ) : (
        <span className="text-xs text-muted-foreground">{t("common:unavailable")}</span>
      )}
    </>
  );
  const className = controlSizingClassName(
    "standard",
    "flex h-auto w-full min-w-0 items-center gap-3 rounded-md px-3 py-2 text-sm",
  );
  return href ? (
    <Link
      href={href}
      className={`${className} cursor-pointer hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring`}
    >
      {content}
    </Link>
  ) : (
    <div className={className}>{content}</div>
  );
}

function UsageBody({
  workspaceId,
  usage,
  invalid,
}: {
  workspaceId: string;
  usage: ReturnType<typeof useMCPUsage>;
  invalid: boolean;
}) {
  const { t } = useTranslation();
  const unavailable = invalid || usage.unavailable;
  return (
    <div className="space-y-4 p-4" data-testid="mcp-usage-body">
      {unavailable ? (
        <p role="alert">{t("settings:mcpOwnerUnavailable")}</p>
      ) : (
        <>
          {usage.loading && <p role="status">{t("settings:mcpLoading")}</p>}
          {Boolean(usage.error) && (
            <p role="alert" className="text-sm text-muted-foreground">
              {t(usage.items.length ? "settings:mcpUsageStale" : "settings:mcpLoadFailed")}
            </p>
          )}
          {!usage.loading && !usage.error && !usage.hasMore && usage.items.length === 0 && (
            <p className="text-sm text-muted-foreground">{t("settings:mcpUsageEmpty")}</p>
          )}
          {SCOPES.map((scope) => {
            const owners = usage.items.filter((owner) => owner.scope === scope);
            return (
              owners.length > 0 && (
                <section key={scope} className="space-y-1">
                  <h3 className="px-3 text-xs font-medium text-muted-foreground">
                    {t(SCOPE_KEYS[scope])}
                  </h3>
                  {owners.map((owner) => (
                    <UsageOwner
                      key={`${owner.scope}:${owner.owner_id}`}
                      owner={owner}
                      workspaceId={workspaceId}
                      stale={usage.stale}
                    />
                  ))}
                </section>
              )
            );
          })}
          {Boolean(usage.pageError) && (
            <p role="alert" className="text-sm text-muted-foreground">
              {t("settings:mcpLoadFailed")}
            </p>
          )}
          {usage.hasMore && (
            <Button
              variant="outline"
              className={`${ACTION_CLASS} w-full`}
              disabled={usage.busy || usage.stale}
              onClick={() => void usage.loadMore()}
            >
              {t(usage.pageError ? "agents:retry" : "settings:mcpUsageLoadMore")}
            </Button>
          )}
          <Button
            variant="ghost"
            className={ACTION_CLASS}
            disabled={usage.busy}
            onClick={() => void usage.reload()}
          >
            <IconRefresh className="size-4" />
            {t(usage.error ? "agents:retry" : "agents:refresh")}
          </Button>
        </>
      )}
    </div>
  );
}

export function MCPUsage({
  workspaceId,
  definitionId,
  name,
  invalid = false,
  onClose,
}: {
  workspaceId: string;
  definitionId: string | null;
  name?: string;
  invalid?: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [returnTarget] = useState(() => document.activeElement);
  const restoreFocus = (event: Event) => {
    if (
      returnTarget instanceof HTMLElement &&
      returnTarget.isConnected &&
      returnTarget !== document.body
    ) {
      event.preventDefault();
      returnTarget.focus({ preventScroll: true });
    }
  };
  const usage = useMCPUsage(workspaceId, invalid ? null : definitionId);
  const title = name ? t("settings:mcpUsedInTitle", { name }) : t("settings:mcpUsedIn");
  return (
    <SettingsDialog
      open
      onOpenChange={(open) => !open && onClose()}
      size="form"
      title={title}
      description={t("settings:mcpUsageDescription")}
      contentTestId="mcp-usage"
      onCloseAutoFocus={restoreFocus}
    >
      <UsageBody workspaceId={workspaceId} usage={usage} invalid={invalid} />
    </SettingsDialog>
  );
}
