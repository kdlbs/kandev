"use client";

import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import TaskLink from "@/components/routing/task-link";
import { listSecretUses } from "@/lib/api/domains/secrets-api";
import type { SecretListItem, SecretUsage } from "@/lib/types/http-secrets";
import { formatRelativeTime } from "@/lib/utils";

type SecretsUsageDialogProps = {
  secret: SecretListItem | null;
  workspaceId?: string;
  open: boolean;
  onClose: () => void;
};

/** Shows the newest uses of a Shared secret on desktop and phone. */
export function SecretsUsageDialog({
  secret,
  workspaceId,
  open,
  onClose,
}: SecretsUsageDialogProps) {
  const { t } = useTranslation();
  const [uses, setUses] = useState<SecretUsage[] | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (!open || !secret || !workspaceId) return;
    const controller = new AbortController();
    setUses(null);
    setFailed(false);
    listSecretUses(secret.id, {
      workspaceId,
      cache: "no-store",
      init: { signal: controller.signal },
    })
      .then((result) => setUses(result))
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        setFailed(true);
      });
    return () => controller.abort();
  }, [open, secret, workspaceId]);

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent
        className="max-sm:inset-x-0 max-sm:bottom-0 max-sm:top-auto max-sm:h-[85dvh] max-sm:max-h-none max-sm:max-w-none max-sm:translate-x-0 max-sm:translate-y-0 max-sm:rounded-b-none max-sm:rounded-t-xl"
        data-testid="secret-usage-dialog"
      >
        <DialogHeader>
          <DialogTitle>{t("settings:secretUsageTitle", { name: secret?.name ?? "" })}</DialogTitle>
          <DialogDescription>{t("settings:secretUsageDescription")}</DialogDescription>
        </DialogHeader>
        <div className="min-h-0 flex-1 overflow-y-auto" data-testid="secret-usage-list">
          {uses === null && !failed && (
            <p className="py-6 text-sm text-muted-foreground">{t("settings:secretUsageLoading")}</p>
          )}
          {failed && (
            <p className="py-6 text-sm text-muted-foreground" role="alert">
              {t("settings:secretUsageLoadFailed")}
            </p>
          )}
          {uses !== null && uses.length === 0 && (
            <p className="py-6 text-sm text-muted-foreground">{t("settings:secretUsageEmpty")}</p>
          )}
          {uses !== null && uses.length > 0 && (
            <ul className="divide-y divide-border/70">
              {uses.map((use) => (
                <li
                  key={use.id}
                  className="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium">
                      {use.actor_name ||
                        use.actor_user_id ||
                        t("settings:secretUsageUnknownAccount")}
                    </div>
                    <div className="truncate text-xs text-muted-foreground">
                      {use.task_id && use.task_title ? (
                        <TaskLink className="hover:underline" taskId={use.task_id}>
                          {use.task_title}
                        </TaskLink>
                      ) : (
                        t("settings:secretUsageDeletedTask")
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
      </DialogContent>
    </Dialog>
  );
}
