"use client";

import { useTranslation } from "react-i18next";
import type { RefObject } from "react";
import type { InboxItem } from "@/lib/types/inbox";
import type { PRAttentionTask } from "@/lib/types/pr-attention";
import { InboxRow, type InboxDisplayItem, type InboxPRTask } from "./inbox-row";
import { useInboxListKeys } from "@/hooks/domains/inbox/use-inbox-list-keys";

function prTaskItem(task: PRAttentionTask): InboxPRTask {
  return {
    ...task,
    kind: "pull_request",
    key: task.task_id,
    revision: task.revision ?? "",
    group: "waiting",
    session_id: task.fix_session_id,
    since: "",
    hidden: task.hidden ?? null,
  };
}

function displayRows(items: InboxItem[], prTasks: PRAttentionTask[]): InboxDisplayItem[] {
  const rows: InboxDisplayItem[] = [...items, ...prTasks.map(prTaskItem)];
  const groupOrder = (group: InboxDisplayItem["group"]) => (group === "blocking" ? 0 : 1);
  const kindOrder = (item: InboxDisplayItem) => {
    if (item.kind === "pull_request") return 0;
    if (item.kind === "failed") return 1;
    if (item.kind === "unanswered") return 2;
    return 0;
  };
  return rows.sort((a, b) => {
    const group = groupOrder(a.group) - groupOrder(b.group);
    if (group !== 0) return group;
    if (a.group === "waiting") {
      const kind = kindOrder(a) - kindOrder(b);
      if (kind !== 0) return kind;
    }
    if (a.kind === "failed" && b.kind === "failed") return b.since.localeCompare(a.since);
    if (a.kind === "pull_request" || b.kind === "pull_request")
      return a.task_id.localeCompare(b.task_id);
    return (
      a.since.localeCompare(b.since) ||
      a.task_id.localeCompare(b.task_id) ||
      a.key.localeCompare(b.key)
    );
  });
}

function rowKey(item: InboxDisplayItem): string {
  return `${item.kind}:${item.key}`;
}

export function InboxItemRows({
  items,
  prTasks = [],
  hidden = false,
  allocationRef,
  onChanged,
}: {
  items: InboxItem[];
  prTasks?: PRAttentionTask[];
  hidden?: boolean;
  allocationRef?: RefObject<HTMLElement | null>;
  onChanged: () => void;
}) {
  const { t } = useTranslation();
  const rows = displayRows(items, prTasks);
  const rowKeys = hidden ? [] : rows.map(rowKey);
  const keyboard = useInboxListKeys(rowKeys);
  const groups = (["blocking", "waiting"] as const).map((name) => ({
    name,
    items: rows.filter((item) => item.group === name),
  }));
  return (
    <div
      ref={keyboard.listRef}
      className="space-y-4"
      tabIndex={-1}
      onFocusCapture={keyboard.onFocusCapture}
      onBlurCapture={keyboard.onBlurCapture}
      onKeyDown={keyboard.onKeyDown}
      data-testid={hidden ? "inbox-hidden-list" : "inbox-item-list"}
    >
      {groups.map(
        ({ name, items: groupItems }) =>
          groupItems.length > 0 && (
            <section key={name} aria-label={t(`needsYouInbox:group.${name}`)}>
              <h2 className="px-2.5 pb-1 text-xs font-medium text-muted-foreground">
                {t(`needsYouInbox:group.${name}`)}
              </h2>
              <div className="space-y-0.5">
                {groupItems.map((item) => {
                  const key = rowKey(item);
                  return (
                    <InboxRow
                      key={key}
                      item={item}
                      hidden={hidden}
                      allocationRef={allocationRef}
                      onChanged={onChanged}
                      navigation={
                        hidden ? undefined : { key, tabIndex: keyboard.focusedKey === key ? 0 : -1 }
                      }
                    />
                  );
                })}
              </div>
            </section>
          ),
      )}
    </div>
  );
}
