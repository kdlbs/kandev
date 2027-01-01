"use client";

import { useRef, useState } from "react";
import { IconDotsVertical } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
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
import type { InboxDisplayItem } from "./inbox-row";
import { InboxOpenTaskLink } from "./inbox-open-task-link";

const SNOOZE_DURATIONS = ["1h", "4h", "24h"] as const;
type SnoozeDuration = (typeof SNOOZE_DURATIONS)[number];

function RowActionsMenu({
  disabled,
  taskId,
  sessionId,
  allowDismiss,
  includeOpenTask,
  includeClose,
  onDismiss,
  onClose,
  onSnooze,
}: {
  disabled: boolean;
  taskId: string;
  sessionId: string;
  allowDismiss: boolean;
  includeOpenTask: boolean;
  includeClose: boolean;
  onDismiss: () => void;
  onClose: () => void;
  onSnooze: (duration: SnoozeDuration) => void;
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
          className="h-7 w-7 shrink-0 cursor-pointer max-md:min-h-11 max-md:min-w-11 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11"
          disabled={disabled}
          aria-label={t("needsYouInbox:rowActions")}
          data-testid="inbox-row-actions"
          data-inbox-snooze-trigger=""
        >
          <IconDotsVertical className="h-4 w-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {includeOpenTask && (
          <DropdownMenuItem asChild className="cursor-pointer">
            <InboxOpenTaskLink
              taskId={taskId}
              sessionId={sessionId}
              returnFocusRef={triggerRef}
              data-testid="needs-you-inbox-open-task-menu-item"
            >
              {t("needsYouInbox:openTask")}
            </InboxOpenTaskLink>
          </DropdownMenuItem>
        )}
        {includeClose && (
          <DropdownMenuItem className="cursor-pointer sm:hidden" onSelect={onClose}>
            {t("needsYouInbox:closeQuestion")}
          </DropdownMenuItem>
        )}
        <DropdownMenuSub>
          <DropdownMenuSubTrigger className="cursor-pointer">
            {t("needsYouInbox:snooze")}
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
        {allowDismiss && (
          <DropdownMenuItem className="cursor-pointer" onSelect={onDismiss}>
            {t("needsYouInbox:dismiss")}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function useItemActionHandlers(item: InboxDisplayItem, onChanged: () => void) {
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

function QuestionOpenTask({ item }: { item: InboxDisplayItem }) {
  const { t } = useTranslation();
  return (
    <Button
      asChild
      type="button"
      variant="outline"
      className="hidden cursor-pointer sm:inline-flex"
    >
      <InboxOpenTaskLink
        taskId={item.task_id}
        sessionId={item.session_id}
        data-testid="needs-you-inbox-open-task"
        data-inbox-open-task=""
      >
        {t("needsYouInbox:openTask")}
      </InboxOpenTaskLink>
    </Button>
  );
}

function OpenTask({ item }: { item: InboxDisplayItem }) {
  const { t } = useTranslation();
  return (
    <Button
      asChild
      type="button"
      variant="outline"
      className={`cursor-pointer ${item.kind === "unanswered" ? "hidden sm:inline-flex" : ""}`}
    >
      <InboxOpenTaskLink
        taskId={item.task_id}
        sessionId={item.session_id}
        data-testid={item.kind === "failed" ? "failed-inbox-open-task" : undefined}
        data-inbox-open-task=""
      >
        {t("needsYouInbox:openTask")}
      </InboxOpenTaskLink>
    </Button>
  );
}

export function ItemActions({
  item,
  hidden,
  onChanged,
}: {
  item: InboxDisplayItem;
  hidden: boolean;
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  const { error, busy, snooze, dismiss, restore, close } = useItemActionHandlers(item, onChanged);
  return (
    <div className="flex shrink-0 items-center gap-1">
      {hidden ? (
        <Button
          type="button"
          variant="outline"
          disabled={busy}
          onClick={restore}
          data-testid="inbox-restore"
        >
          {t("needsYouInbox:restore")}
        </Button>
      ) : (
        <>
          {item.kind === "unanswered" && (
            <Button
              type="button"
              variant="outline"
              className="hidden cursor-pointer sm:inline-flex"
              disabled={busy}
              onClick={close}
              data-testid="inbox-unanswered-close"
            >
              {t("needsYouInbox:closeQuestion")}
            </Button>
          )}
          {item.kind === "question" ? <QuestionOpenTask item={item} /> : <OpenTask item={item} />}
          <RowActionsMenu
            disabled={busy}
            taskId={item.task_id}
            sessionId={item.session_id}
            allowDismiss={item.kind === "question" || item.kind === "failed"}
            includeOpenTask={item.kind === "question" || item.kind === "unanswered"}
            includeClose={item.kind === "unanswered"}
            onDismiss={dismiss}
            onClose={close}
            onSnooze={snooze}
          />
        </>
      )}
      {error && (
        <span role="alert" className="max-w-40 text-xs text-destructive">
          {t("needsYouInbox:actionFailed")}
        </span>
      )}
    </div>
  );
}
