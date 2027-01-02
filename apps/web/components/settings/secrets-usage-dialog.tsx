"use client";

import type { RefObject } from "react";
import { useTranslation } from "react-i18next";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import TaskLink from "@/components/routing/task-link";
import { useSecretUsage } from "@/hooks/domains/settings/use-secret-usage";
import type { SecretListItem, SecretUsage } from "@/lib/types/http-secrets";
import { formatRelativeTime } from "@/lib/utils";

type SecretsUsageDialogProps = {
  secret: SecretListItem | null;
  workspaceId?: string;
  open: boolean;
  triggerRef?: RefObject<HTMLButtonElement | null>;
  onClose: () => void;
};

function SecretUsageList({ uses, failed }: { uses: SecretUsage[] | null; failed: boolean }) {
  const { t } = useTranslation();
  return (
    <div
      className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4"
      data-testid="secret-usage-list"
    >
      {uses === null && !failed && (
        <p className="py-4 text-sm text-muted-foreground" role="status">
          {t("settings:secretUsageLoading")}
        </p>
      )}
      {failed && (
        <p className="py-4 text-sm text-muted-foreground" role="alert">
          {t("settings:secretUsageLoadFailed")}
        </p>
      )}
      {uses !== null && uses.length === 0 && (
        <p className="py-4 text-sm text-muted-foreground">{t("settings:secretUsageEmpty")}</p>
      )}
      {uses !== null && uses.length > 0 && (
        <ul className="divide-y divide-border/70">
          {uses.map((use) => (
            <li
              key={use.id}
              className="flex flex-col gap-1 py-3 md:flex-row md:items-center md:justify-between md:gap-4"
            >
              <div className="min-w-0">
                <div className="wrap-anywhere text-sm font-medium">
                  {use.actor_name || use.actor_user_id || t("settings:secretUsageUnknownAccount")}
                </div>
                <div className="wrap-anywhere text-xs">
                  {use.task_id && use.task_title ? (
                    <TaskLink className="underline underline-offset-2" taskId={use.task_id}>
                      {use.task_title}
                    </TaskLink>
                  ) : (
                    <span className="text-muted-foreground">
                      {t("settings:secretUsageDeletedTask")}
                    </span>
                  )}
                </div>
              </div>
              <time className="shrink-0 text-xs text-muted-foreground" dateTime={use.used_at}>
                {formatRelativeTime(use.used_at)}
              </time>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

/** Shows the newest uses of a Shared secret on desktop and phone. */
export function SecretsUsageDialog({
  secret,
  workspaceId,
  open,
  triggerRef,
  onClose,
}: SecretsUsageDialogProps) {
  const { t } = useTranslation();
  const { uses, failed } = useSecretUsage(secret?.id, workspaceId, open);
  const title = t("settings:secretUsageTitle", { name: secret?.name ?? "" });
  const description = t("settings:secretUsageDescription");
  const close = (next: boolean) => {
    if (!next) onClose();
  };
  return (
    <SettingsDialog
      open={open}
      onOpenChange={close}
      size="form"
      title={title}
      description={description}
      contentTestId="secret-usage-dialog"
      getReturnFocus={() => triggerRef?.current ?? null}
    >
      <SecretUsageList uses={uses} failed={failed} />
    </SettingsDialog>
  );
}
