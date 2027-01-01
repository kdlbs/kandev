"use client";

import { useRef, useState } from "react";
import { IconDots } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuShortcut,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import {
  closeUnansweredClarification,
  hideInboxItem,
  restoreInboxItem,
} from "@/lib/api/domains/inbox-api";
import type { InboxDisplayItem } from "./inbox-row-types";
import { InboxOpenTaskLink } from "./inbox-open-task-link";

const SNOOZE_DURATIONS = ["1h", "4h", "24h"] as const;
type SnoozeDuration = (typeof SNOOZE_DURATIONS)[number];
type ItemActionHandlers = ReturnType<typeof useItemActionHandlers>;

/** Visual hint for a row key; the key itself is handled by the list. */
function RowKeyHint({ keyName }: { keyName: string }) {
  return (
    <DropdownMenuShortcut aria-hidden="true" className="pl-4 max-md:hidden">
      {keyName}
    </DropdownMenuShortcut>
  );
}

function PullRequestMenuLinks({ item }: { item: InboxDisplayItem }) {
  const { t } = useTranslation();
  if (item.kind !== "pull_request") return null;
  return item.prs
    .filter((pr) => pr.url)
    .map((pr) => (
      <DropdownMenuItem key={pr.association_id} asChild className="cursor-pointer">
        <a href={pr.url} target="_blank" rel="noopener noreferrer">
          {t("needsYouInbox:pr.openPullRequest", { number: pr.number })}
        </a>
      </DropdownMenuItem>
    ));
}

function SnoozeMenu({ onSnooze }: { onSnooze: (duration: SnoozeDuration) => void }) {
  const { t } = useTranslation();
  return (
    <DropdownMenuSub>
      <DropdownMenuSubTrigger className="cursor-pointer" data-inbox-snooze-durations="">
        {t("needsYouInbox:snooze")}
        <RowKeyHint keyName="s" />
      </DropdownMenuSubTrigger>
      <DropdownMenuSubContent>
        {SNOOZE_DURATIONS.map((duration) => (
          <DropdownMenuItem
            key={duration}
            className="cursor-pointer"
            onSelect={() => onSnooze(duration)}
          >
            {t(`needsYouInbox:snoozeDuration${duration}`)}
          </DropdownMenuItem>
        ))}
      </DropdownMenuSubContent>
    </DropdownMenuSub>
  );
}

// A pull request task without a revision is only partly enumerated, so the
// server has nothing stable to hide.
function canSnooze(item: InboxDisplayItem): boolean {
  return item.kind !== "pull_request" || item.revision !== "";
}

export function RowActionsMenu({
  item,
  title,
  handlers,
}: {
  item: InboxDisplayItem;
  title: string;
  handlers: ItemActionHandlers;
}) {
  const { t } = useTranslation();
  const triggerRef = useRef<HTMLButtonElement>(null);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          ref={triggerRef}
          type="button"
          variant="ghost"
          size="icon"
          className="cursor-pointer text-muted-foreground"
          disabled={handlers.busy}
          aria-label={t("needsYouInbox:rowActions")}
          data-testid="inbox-row-actions"
          data-inbox-snooze-trigger=""
        >
          <IconDots className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-44">
        <DropdownMenuLabel className="truncate sm:hidden">{title}</DropdownMenuLabel>
        <DropdownMenuItem asChild className="cursor-pointer">
          <InboxOpenTaskLink
            taskId={item.task_id}
            sessionId={item.session_id}
            returnFocusRef={triggerRef}
            data-testid="needs-you-inbox-open-task-menu-item"
          >
            {t("needsYouInbox:openTask")}
            <RowKeyHint keyName="o" />
          </InboxOpenTaskLink>
        </DropdownMenuItem>
        <PullRequestMenuLinks item={item} />
        {item.kind === "unanswered" && (
          <DropdownMenuItem className="cursor-pointer md:hidden" onSelect={handlers.close}>
            {t("needsYouInbox:closeQuestion")}
          </DropdownMenuItem>
        )}
        {canSnooze(item) && <SnoozeMenu onSnooze={handlers.snooze} />}
        {(item.kind === "question" || item.kind === "failed") && (
          <DropdownMenuItem className="cursor-pointer" onSelect={handlers.dismiss}>
            {t("needsYouInbox:dismiss")}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function useItemActionHandlers(item: InboxDisplayItem, onChanged: () => void) {
  const [error, setError] = useState(false);
  const [busy, setBusy] = useState(false);
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const run = async (action: () => Promise<unknown>) => {
    if (busy) return;
    setBusy(true);
    setError(false);
    try {
      await action();
      onChanged();
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  };
  const snooze = (duration: SnoozeDuration) => {
    if (!workspaceId) return;
    void run(() =>
      hideInboxItem({
        workspace_id: workspaceId,
        kind: item.kind,
        key: item.key,
        revision: item.revision,
        state: "snoozed",
        duration,
      }),
    );
  };
  const dismiss = () => {
    if (!workspaceId) return;
    void run(() =>
      hideInboxItem({
        workspace_id: workspaceId,
        kind: item.kind,
        key: item.key,
        revision: item.revision,
        state: "dismissed",
        duration: "1h",
      }),
    );
  };
  const restore = () => {
    if (!workspaceId) return;
    void run(() => restoreInboxItem(workspaceId, item.kind, item.key));
  };
  const close = () => {
    if (item.kind !== "unanswered") return;
    void run(() => closeUnansweredClarification(item.key));
  };
  return { error, busy, snooze, dismiss, restore, close };
}

function openTaskTestId(kind: InboxDisplayItem["kind"]): string | undefined {
  if (kind === "failed") return "failed-inbox-open-task";
  if (kind === "question") return "needs-you-inbox-open-task";
  return undefined;
}

export function OpenTaskButton({ item, isMain }: { item: InboxDisplayItem; isMain: boolean }) {
  const { t } = useTranslation();
  return (
    <Button
      asChild
      variant="outline"
      className={isMain ? "cursor-pointer" : "cursor-pointer max-md:hidden"}
    >
      <InboxOpenTaskLink
        taskId={item.task_id}
        sessionId={item.session_id}
        data-testid={openTaskTestId(item.kind)}
        data-inbox-open-task=""
        {...(isMain ? { "data-inbox-main-action": "" } : {})}
      >
        {t("needsYouInbox:openTask")}
      </InboxOpenTaskLink>
    </Button>
  );
}

export function CloseQuestionButton({ handlers }: { handlers: ItemActionHandlers }) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="outline"
      className="cursor-pointer max-md:hidden"
      disabled={handlers.busy}
      onClick={handlers.close}
      data-testid="inbox-unanswered-close"
    >
      {t("needsYouInbox:closeQuestion")}
    </Button>
  );
}

export function RestoreButton({ handlers }: { handlers: ItemActionHandlers }) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="outline"
      className="cursor-pointer"
      disabled={handlers.busy}
      onClick={handlers.restore}
      data-testid="inbox-restore"
    >
      {t("needsYouInbox:restore")}
    </Button>
  );
}
