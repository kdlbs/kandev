"use client";

import type { KeyboardEvent, ReactNode } from "react";
import { cn } from "@/lib/utils";
import {
  ChangeRequestContextMenu,
  type ChangeRequestLink,
  type ChangeRequestUnlinkAction,
} from "./change-request-link-menu";

export type ChangeRequestTab = {
  /** Stable identity, also used in the tab's DOM id. */
  key: string;
  label: string;
  accessibleName: string;
  title: string;
  icon: ReactNode;
  testId: string;
  link: ChangeRequestLink;
  unlink?: ChangeRequestUnlinkAction;
};

export function changeRequestTabDomId(uid: string, key: string): string {
  return `${uid}-pr-tab-${key}`;
}

/** One pill per linked change request, following the WAI-ARIA tabs pattern. */
export function ChangeRequestTabs({
  tabs,
  selectedKey,
  onSelect,
  uid,
  panelId,
  ariaLabel,
  testId,
}: {
  tabs: readonly ChangeRequestTab[];
  selectedKey: string;
  onSelect: (key: string) => void;
  uid: string;
  panelId: string;
  ariaLabel: string;
  testId: string;
}) {
  // Arrow keys move selection and focus together, wrapping at the ends.
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
    event.preventDefault();
    const index = tabs.findIndex((tab) => tab.key === selectedKey);
    const delta = event.key === "ArrowRight" ? 1 : -1;
    const next = tabs[(index + delta + tabs.length) % tabs.length];
    onSelect(next.key);
    document.getElementById(changeRequestTabDomId(uid, next.key))?.focus();
  };
  return (
    <div
      role="tablist"
      aria-label={ariaLabel}
      data-testid={testId}
      className="flex shrink-0 flex-wrap content-start gap-1 overflow-x-hidden overflow-y-auto overscroll-contain border-b border-border/50 pb-2 max-h-24 max-md:h-[min(3.5rem,20dvh)] max-md:max-h-none"
      onKeyDown={onKeyDown}
    >
      {tabs.map((tab) => {
        const active = tab.key === selectedKey;
        return (
          <ChangeRequestContextMenu key={tab.key} link={tab.link} unlink={tab.unlink}>
            <button
              type="button"
              role="tab"
              id={changeRequestTabDomId(uid, tab.key)}
              tabIndex={active ? 0 : -1}
              aria-label={tab.accessibleName}
              aria-selected={active}
              aria-controls={panelId}
              title={tab.title}
              data-testid={tab.testId}
              data-active={active ? "true" : "false"}
              onClick={() => onSelect(tab.key)}
              className={cn(
                "flex cursor-pointer items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium whitespace-nowrap tabular-nums transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset [@media(pointer:coarse)]:min-h-12 [@media(max-width:767px)]:min-h-12 max-md:flex-1 max-md:justify-center",
                active
                  ? "border-primary bg-primary/15 text-foreground"
                  : "border-border/70 text-muted-foreground hover:bg-muted",
              )}
            >
              {tab.icon}
              <span>{tab.label}</span>
            </button>
          </ChangeRequestContextMenu>
        );
      })}
    </div>
  );
}
