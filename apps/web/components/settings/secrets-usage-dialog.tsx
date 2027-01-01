"use client";

import type { RefObject } from "react";
import { useTranslation } from "react-i18next";
import { IconArrowLeft } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import TaskLink from "@/components/routing/task-link";
import { useSecretUsage } from "@/hooks/domains/settings/use-secret-usage";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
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
  const { isMobile } = useResponsiveBreakpoint();
  const { uses, failed } = useSecretUsage(secret?.id, workspaceId, open);
  const title = t("settings:secretUsageTitle", { name: secret?.name ?? "" });
  const description = t("settings:secretUsageDescription");
  const close = (next: boolean) => {
    if (!next) onClose();
  };
  const restoreFocus = (event: Event) => {
    const trigger = triggerRef?.current;
    if (trigger?.isConnected) {
      event.preventDefault();
      trigger.focus({ preventScroll: true });
    }
  };
  const list = <SecretUsageList uses={uses} failed={failed} />;

  if (isMobile) {
    return (
      <Drawer open={open} onOpenChange={close} autoFocus>
        <DrawerContent
          className="h-dvh overflow-hidden data-[vaul-drawer-direction=bottom]:mt-0 data-[vaul-drawer-direction=bottom]:max-h-dvh pt-[max(0.5rem,env(safe-area-inset-top))] pb-[max(0.5rem,env(safe-area-inset-bottom))]"
          data-testid="secret-usage-dialog"
          onCloseAutoFocus={restoreFocus}
        >
          <DrawerHeader className="flex-row items-center gap-2 border-b border-border/70 px-4 py-2 text-left">
            <DrawerClose asChild>
              <Button variant="ghost" size="icon" aria-label={t("common:back")}>
                <IconArrowLeft />
              </Button>
            </DrawerClose>
            <DrawerTitle>{title}</DrawerTitle>
            <DrawerDescription className="sr-only">{description}</DrawerDescription>
          </DrawerHeader>
          {list}
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent
        className="flex max-h-[85dvh] flex-col gap-0 overflow-hidden p-0"
        data-testid="secret-usage-dialog"
        onCloseAutoFocus={restoreFocus}
      >
        <DialogHeader className="shrink-0 border-b border-border/70 p-4 pr-12">
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription className="sr-only">{description}</DialogDescription>
        </DialogHeader>
        {list}
      </DialogContent>
    </Dialog>
  );
}
