"use client";

import { Fragment, type HTMLAttributes, type ReactNode, type Ref } from "react";
import {
  IconCheck,
  IconGitPullRequest,
  IconLock,
  IconMessageQuestion,
  IconPlayerPause,
  IconX,
} from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import type { InboxDisplayItem } from "./inbox-row-types";

type InboxRowIconKind = InboxDisplayItem["kind"] | "update";

const ROW_ICONS = {
  question: { Icon: IconMessageQuestion, color: "text-amber-600 dark:text-yellow-500" },
  unanswered: { Icon: IconMessageQuestion, color: "text-amber-600 dark:text-yellow-500" },
  permission: { Icon: IconLock, color: "text-blue-600 dark:text-blue-400" },
  recovery: { Icon: IconPlayerPause, color: "text-blue-600 dark:text-blue-400" },
  pull_request: { Icon: IconGitPullRequest, color: "text-purple-600 dark:text-purple-400" },
  failed: { Icon: IconX, color: "text-red-600 dark:text-red-400" },
  update: { Icon: IconCheck, color: "text-emerald-600 dark:text-emerald-400" },
} as const;

/** Joins the parts of a row's muted second line with the same separator everywhere. */
export function InboxRowDetails({ parts }: { parts: ReactNode[] }) {
  return (
    <span className="block break-words text-xs text-muted-foreground">
      {parts.map((part, index) => (
        <Fragment key={index}>
          {index > 0 && " · "}
          {part}
        </Fragment>
      ))}
    </span>
  );
}

type InboxRowToggle = { expanded: boolean; onToggle: () => void; testId: string };

function InboxRowText({
  title,
  details,
  toggle,
}: {
  title: string;
  details: ReactNode;
  toggle?: InboxRowToggle;
}) {
  const text = (
    <>
      <span className="line-clamp-3 break-words text-sm font-medium md:line-clamp-2" title={title}>
        {title}
      </span>
      {details}
    </>
  );
  if (!toggle) return <div className="space-y-0.5">{text}</div>;
  return (
    <button
      type="button"
      className="block w-full cursor-pointer space-y-0.5 rounded-sm text-left outline-none focus-visible:ring-2 focus-visible:ring-ring"
      onClick={toggle.onToggle}
      aria-expanded={toggle.expanded}
      data-testid={toggle.testId}
      data-inbox-main-action=""
    >
      {text}
    </button>
  );
}

/**
 * The one geometry for Inbox rows. On desktop, actions sit beside the text. On a
 * phone, the text keeps the full width, the menu stays at its top right, and the
 * actions move below.
 */
export function InboxRowLayout({
  kind,
  kindLabel,
  title,
  details,
  notes,
  answers,
  actions,
  hideActionsOnPhone = false,
  menu,
  toggle,
  children,
  rootRef,
  headerRef,
  className,
  ...rootProps
}: {
  kind: InboxRowIconKind;
  kindLabel?: string;
  title: string;
  details: ReactNode;
  notes?: ReactNode;
  answers?: ReactNode;
  actions?: ReactNode;
  hideActionsOnPhone?: boolean;
  menu?: ReactNode;
  toggle?: InboxRowToggle;
  rootRef?: Ref<HTMLDivElement>;
  headerRef?: Ref<HTMLDivElement>;
} & Omit<HTMLAttributes<HTMLDivElement>, "title">) {
  const { Icon, color } = ROW_ICONS[kind];
  return (
    <div
      ref={rootRef}
      role="article"
      {...rootProps}
      data-kind={kind}
      className={cn(
        "min-w-0 rounded-md px-2.5 pt-2.5 pb-1 md:pb-2.5 hover:bg-muted/40 focus-visible:bg-muted/60 focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring focus-visible:-outline-offset-2",
        className,
      )}
    >
      <div
        ref={headerRef}
        className="grid min-w-0 grid-cols-[1rem_minmax(0,1fr)_auto] gap-x-2.5 md:grid-cols-[1rem_minmax(0,1fr)_auto_auto]"
      >
        <span
          className={cn("flex h-5 items-center", color)}
          {...(kindLabel ? { role: "img", "aria-label": kindLabel } : { "aria-hidden": true })}
        >
          <Icon className="size-4" />
        </span>
        <div className="col-start-2 row-start-1 min-w-0" data-testid="inbox-row-text">
          <InboxRowText title={title} details={details} toggle={toggle} />
          {notes}
        </div>
        {answers && (
          <div className="col-span-2 col-start-2 row-start-2 mt-1 flex min-w-0 flex-wrap items-center gap-x-2 md:col-span-3 md:col-start-2 md:mt-2 md:gap-y-2">
            {answers}
          </div>
        )}
        {actions && (
          <div
            className={cn(
              "col-span-2 col-start-2 row-start-3 mt-1 min-w-0 flex-wrap items-center gap-x-2 md:col-span-1 md:col-start-3 md:row-start-1 md:mt-0 md:flex md:self-start",
              hideActionsOnPhone ? "hidden" : "flex",
            )}
            data-testid="inbox-row-main-actions"
          >
            {actions}
          </div>
        )}
        {menu && (
          <div className="col-start-3 row-start-1 -mr-2 -mt-2.5 self-start md:col-start-4 md:mr-0 md:mt-0 [@media(pointer:coarse)]:-mt-2.5">
            {menu}
          </div>
        )}
      </div>
      {children}
    </div>
  );
}
