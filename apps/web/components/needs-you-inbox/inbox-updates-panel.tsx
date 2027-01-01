"use client";

import { IconDots } from "@tabler/icons-react";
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
import { InboxMessage } from "./inbox-message";
import { InboxOpenTaskLink } from "./inbox-open-task-link";
import { InboxRowDetails, InboxRowLayout } from "./inbox-row-layout";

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
    <InboxRowLayout
      kind="update"
      data-testid="inbox-update-row"
      data-task-id={item.task_id}
      title={item.task_title}
      details={
        <InboxRowDetails
          parts={[
            item.agent_name
              ? t("needsYouInbox:updatesAgentFinished", { agent: item.agent_name })
              : t("needsYouInbox:updatesFinished"),
            formatRelativeTime(item.since),
          ]}
        />
      }
      actions={
        <Button asChild variant="outline" className="cursor-pointer">
          <InboxOpenTaskLink
            taskId={item.task_id}
            sessionId={item.session_id}
            data-testid="inbox-update-open"
          >
            {t("needsYouInbox:openTask")}
          </InboxOpenTaskLink>
        </Button>
      }
      menu={
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="cursor-pointer text-muted-foreground"
              aria-label={t("needsYouInbox:rowActions")}
              disabled={disabled}
              data-testid="inbox-update-actions"
            >
              <IconDots className="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-auto min-w-32">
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
      }
    />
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
      <div className="flex flex-wrap items-center gap-2 px-2.5">
        <p className="text-sm text-destructive" role="alert" data-testid="inbox-updates-error">
          {t("needsYouInbox:updatesLoadFailed")}
        </p>
        <Button type="button" variant="outline" className="cursor-pointer" onClick={onRetry}>
          {t("needsYouInbox:updatesRetry")}
        </Button>
      </div>
    );
  }
  if (status === "idle" || status === "loading") {
    return (
      <p className="px-2.5 text-sm text-muted-foreground" role="status" aria-live="polite">
        {t("common:loading")}
      </p>
    );
  }
  if (items.length === 0) {
    return (
      <InboxMessage testId="inbox-updates-empty">{t("needsYouInbox:updatesEmpty")}</InboxMessage>
    );
  }
  return (
    <div className="space-y-3">
      {actionError && (
        <p
          className="px-2.5 text-sm text-destructive"
          role="alert"
          data-testid="inbox-updates-action-error"
        >
          {t("needsYouInbox:updatesReadFailed")}
        </p>
      )}
      <div className="space-y-0.5">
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
