"use client";

import { IconCheck } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { TabsContent } from "@kandev/ui/tabs";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import { formatRelativeTime } from "@/lib/i18n/formats";
import type { InboxUpdateItem } from "@/lib/types/inbox";
import { InboxOpenTaskLink } from "./inbox-open-task-link";

function UpdateRow({
  item,
  disabled,
  onMarkRead,
}: {
  item: InboxUpdateItem;
  disabled: boolean;
  onMarkRead: (item: InboxUpdateItem) => void;
}) {
  const { t } = useTranslation();
  return (
    <article
      className="flex min-w-0 items-center gap-3 px-3 py-2.5 sm:px-4"
      data-testid="inbox-update-row"
      data-kind="update"
      data-task-id={item.task_id}
    >
      <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-muted text-emerald-600 dark:text-emerald-400">
        <IconCheck className="h-4 w-4" aria-hidden="true" />
      </span>
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm font-medium" title={item.task_title}>
          {item.task_title}
        </p>
        <p className="text-xs text-muted-foreground">
          {t("needsYouInbox:updatesFinished", { time: formatRelativeTime(item.since) })}
        </p>
      </div>
      <div className="flex shrink-0 items-center gap-1">
        <Button
          asChild
          type="button"
          variant="outline"
          className="min-h-9 cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        >
          <InboxOpenTaskLink
            taskId={item.task_id}
            sessionId={item.session_id}
            data-testid="inbox-update-open"
          >
            {t("needsYouInbox:openTask")}
          </InboxOpenTaskLink>
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="h-8 w-8 cursor-pointer max-md:min-h-11 max-md:min-w-11 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11"
              aria-label={t("needsYouInbox:rowActions")}
              disabled={disabled}
              data-testid="inbox-update-actions"
            >
              <span aria-hidden="true">⋯</span>
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem
              className="cursor-pointer"
              disabled={disabled}
              onSelect={() => onMarkRead(item)}
              data-testid="inbox-update-mark-read"
            >
              {t("needsYouInbox:updatesMarkRead")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </article>
  );
}

type InboxUpdatesPanelProps = {
  items: InboxUpdateItem[];
  status: "idle" | "loading" | "ready" | "error";
  actionPending: boolean;
  actionError: boolean;
  onRetry: () => void;
  onMarkRead: (items: InboxUpdateItem[]) => void;
};

function InboxUpdatesPanelBody({
  items,
  status,
  actionPending,
  actionError,
  onRetry,
  onMarkRead,
}: InboxUpdatesPanelProps) {
  const { t } = useTranslation();
  if (status === "error") {
    return (
      <div className="space-y-2 py-2">
        <p className="text-sm text-destructive" role="alert" data-testid="inbox-updates-error">
          {t("needsYouInbox:updatesLoadFailed")}
        </p>
        <Button type="button" variant="outline" onClick={onRetry}>
          {t("needsYouInbox:updatesRetry")}
        </Button>
      </div>
    );
  }
  if (status === "idle" || status === "loading") {
    return (
      <p className="py-2 text-sm text-muted-foreground" role="status" aria-live="polite">
        {t("common:loading")}
      </p>
    );
  }
  if (items.length === 0) {
    return (
      <p className="py-2 text-sm text-muted-foreground" data-testid="inbox-updates-empty">
        {t("needsYouInbox:updatesEmpty")}
      </p>
    );
  }
  return (
    <div className="space-y-3">
      {actionError && (
        <p
          className="text-sm text-destructive"
          role="alert"
          data-testid="inbox-updates-action-error"
        >
          {t("needsYouInbox:updatesReadFailed")}
        </p>
      )}
      <div className="overflow-hidden rounded-lg border border-border divide-y divide-border">
        {items.map((item) => (
          <UpdateRow
            key={`${item.session_id}:${item.message_id}`}
            item={item}
            disabled={actionPending}
            onMarkRead={(update) => onMarkRead([update])}
          />
        ))}
      </div>
    </div>
  );
}

export function InboxUpdatesPanel(props: InboxUpdatesPanelProps) {
  return (
    <TabsContent value="updates" data-testid="inbox-updates-panel">
      <InboxUpdatesPanelBody {...props} />
    </TabsContent>
  );
}
