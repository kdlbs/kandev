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
  const rowKeys = hidden ? [] : rows.map((item) => `${item.kind}:${item.key}`);
  const keyboard = useInboxListKeys(rowKeys);
  const blocking = rows.filter((item) => item.group === "blocking");
  const waiting = rows.filter((item) => item.group === "waiting");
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
      {blocking.length > 0 && (
        <section className="space-y-2" aria-label={t("needsYouInbox:group.blocking")}>
          <h2 className="text-sm font-medium">{t("needsYouInbox:group.blocking")}</h2>
          <div className="divide-y divide-border overflow-hidden rounded-lg border border-border">
            {blocking.map((item) => (
              <InboxRow
                key={`${item.kind}:${item.key}`}
                item={item}
                hidden={hidden}
                allocationRef={allocationRef}
                onChanged={onChanged}
                navigation={
                  hidden
                    ? undefined
                    : {
                        key: `${item.kind}:${item.key}`,
                        tabIndex: keyboard.focusedKey === `${item.kind}:${item.key}` ? 0 : -1,
                      }
                }
              />
            ))}
          </div>
        </section>
      )}
      {waiting.length > 0 && (
        <section className="space-y-2" aria-label={t("needsYouInbox:group.waiting")}>
          <h2 className="text-sm font-medium">{t("needsYouInbox:group.waiting")}</h2>
          <div className="divide-y divide-border overflow-hidden rounded-lg border border-border">
            {waiting.map((item) => (
              <InboxRow
                key={`${item.kind}:${item.key}`}
                item={item}
                hidden={hidden}
                allocationRef={allocationRef}
                onChanged={onChanged}
                navigation={
                  hidden
                    ? undefined
                    : {
                        key: `${item.kind}:${item.key}`,
                        tabIndex: keyboard.focusedKey === `${item.kind}:${item.key}` ? 0 : -1,
                      }
                }
              />
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
