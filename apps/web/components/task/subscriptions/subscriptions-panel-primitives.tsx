"use client";

import { IconChevronLeft } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { Button } from "@kandev/ui/button";
import type { AgentSubscription } from "@/lib/api/domains/agent-subscriptions-api";

export function SubscriptionsLoading() {
  const { t } = useTranslation();
  return (
    <div
      role="status"
      className="p-4 text-sm text-muted-foreground"
      data-testid="subscriptions-loading"
    >
      {t("task:subscriptions.loading")}
    </div>
  );
}

export function SubscriptionsError({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation();
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center gap-2 p-4 text-sm text-destructive"
      data-testid="subscriptions-error"
    >
      <span>{t("task:subscriptions.loadError")}</span>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="h-7 min-h-7 cursor-pointer [@media(max-width:47.999rem)]:h-11 [@media(max-width:47.999rem)]:min-h-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11"
        onClick={onRetry}
        data-testid="subscriptions-retry"
      >
        {t("task:subscriptions.retry")}
      </Button>
    </div>
  );
}

export function SubscriptionEmpty({ message }: { message: string }) {
  return (
    <div
      className="rounded-md border border-dashed p-4 text-sm text-muted-foreground"
      role="status"
    >
      {message}
    </div>
  );
}

export function RemoveSubscriptionDialog({
  subscription,
  onOpenChange,
  onConfirm,
}: {
  subscription: AgentSubscription | null;
  onOpenChange: (open: boolean) => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  return (
    <AlertDialog open={subscription !== null} onOpenChange={onOpenChange}>
      <AlertDialogContent data-testid="subscription-remove-dialog">
        <AlertDialogHeader>
          <AlertDialogTitle>{t("task:subscriptions.removeTitle")}</AlertDialogTitle>
          <AlertDialogDescription>
            {t("task:subscriptions.removeDescription")}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel className="cursor-pointer">{t("common:cancel")}</AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            className="cursor-pointer"
            data-testid="subscription-remove-confirm"
            onClick={onConfirm}
          >
            {t("task:subscriptions.removeAction")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

export function SubscriptionsMobileHeader({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  return (
    <header className="flex h-12 shrink-0 items-center gap-2 border-b px-2">
      <Button
        type="button"
        variant="ghost"
        className="h-11 min-h-11 min-w-11 cursor-pointer px-2"
        aria-label={t("task:subscriptions.back")}
        onClick={onClose}
        data-testid="subscriptions-mobile-back"
      >
        <IconChevronLeft aria-hidden="true" className="size-5" />
      </Button>
      <h2 className="min-w-0 truncate text-sm font-semibold">{t("task:subscriptions.title")}</h2>
    </header>
  );
}
