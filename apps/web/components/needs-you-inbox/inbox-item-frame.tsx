"use client";

import type { ReactNode, RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { formatRelativeTime } from "@/lib/i18n/formats";
import {
  CloseQuestionButton,
  OpenTaskButton,
  RestoreButton,
  RowActionsMenu,
  useItemActionHandlers,
} from "./inbox-row-actions";
import { InboxRowDetails, InboxRowLayout } from "./inbox-row-layout";
import type { InboxDisplayItem, InboxRowNavigation } from "./inbox-row-types";

function navigationAttributes(navigation?: InboxRowNavigation) {
  return navigation
    ? {
        "data-inbox-row": "",
        "data-inbox-row-key": navigation.key,
        tabIndex: navigation.tabIndex,
      }
    : {};
}

function rowTestId(kind: InboxDisplayItem["kind"], hidden: boolean): string {
  if (kind === "pull_request") return "pr-attention-row";
  if (kind === "failed") return "failed-inbox-row";
  if (kind === "question" && !hidden) return "needs-you-inbox-row";
  return "inbox-item-row";
}

/** A muted second line that ends with the age of the item when it has one. */
export function ItemDetails({ parts, since }: { parts: ReactNode[]; since: string }) {
  const age = since ? (
    <span key="age" className="whitespace-nowrap" data-testid="inbox-row-age">
      {formatRelativeTime(since)}
    </span>
  ) : null;
  return <InboxRowDetails parts={age ? [...parts, age] : parts} />;
}

/** Opens or closes the answer panel of a row that is answered in place. */
export function DisclosureAction({
  label,
  expanded,
  onToggle,
  testId,
}: {
  label: string;
  expanded: boolean;
  onToggle: () => void;
  testId?: string;
}) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="outline"
      className="cursor-pointer"
      aria-expanded={expanded}
      onClick={onToggle}
      data-testid={testId}
      data-inbox-main-action=""
    >
      {expanded ? t("needsYouInbox:hideAnswer") : label}
    </Button>
  );
}

function HiddenStateNote({ item }: { item: InboxDisplayItem }) {
  const { t } = useTranslation();
  if (!item.hidden) return null;
  const { state, snooze_until: until } = item.hidden;
  if (state === "snoozed" && !until) return null;
  return (
    <p className="mt-0.5 text-xs text-muted-foreground">
      {state === "snoozed" && until
        ? t("needsYouInbox:snoozedUntil", { time: formatRelativeTime(until) })
        : t("needsYouInbox:dismissed")}
    </p>
  );
}

export type InboxItemRowProps<T extends InboxDisplayItem = InboxDisplayItem> = {
  item: T;
  hidden?: boolean;
  onChanged: () => void;
  navigation?: InboxRowNavigation;
};

/** Adds the actions every item type shares to the common row layout. */
export function InboxItemFrame({
  item,
  hidden = false,
  onChanged,
  navigation,
  title,
  details,
  mainAction,
  status,
  error,
  answers,
  toggle,
  rootRef,
  headerRef,
  children,
}: InboxItemRowProps & {
  title: string;
  details: ReactNode;
  mainAction?: ReactNode;
  status?: ReactNode;
  error?: ReactNode;
  answers?: ReactNode;
  toggle?: { expanded: boolean; onToggle: () => void };
  rootRef?: RefObject<HTMLDivElement | null>;
  headerRef?: RefObject<HTMLDivElement | null>;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const handlers = useItemActionHandlers(item, onChanged);
  const openIsMain = hidden || (!mainAction && !answers);
  return (
    <InboxRowLayout
      {...navigationAttributes(navigation)}
      rootRef={rootRef}
      headerRef={headerRef}
      data-testid={rowTestId(item.kind, hidden)}
      data-pending-id={item.kind === "pull_request" ? undefined : item.key}
      kind={item.kind}
      kindLabel={t(`needsYouInbox:kind.${item.kind}`)}
      title={title}
      details={details}
      toggle={toggle ? { ...toggle, testId: "needs-you-inbox-row-toggle" } : undefined}
      notes={
        <>
          {hidden && <HiddenStateNote item={item} />}
          {error}
          {handlers.error && (
            <p role="alert" className="mt-0.5 text-xs text-destructive">
              {t("needsYouInbox:actionFailed")}
            </p>
          )}
        </>
      }
      answers={answers}
      hideActionsOnPhone={!openIsMain && !mainAction && !status}
      actions={
        <>
          {status}
          {hidden && <RestoreButton handlers={handlers} />}
          {mainAction}
          {item.kind === "unanswered" && !hidden && <CloseQuestionButton handlers={handlers} />}
          <OpenTaskButton item={item} isMain={openIsMain} />
        </>
      }
      menu={hidden ? undefined : <RowActionsMenu item={item} title={title} handlers={handlers} />}
    >
      {children}
    </InboxRowLayout>
  );
}
