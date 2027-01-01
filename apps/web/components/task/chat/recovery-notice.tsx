"use client";

import { Fragment, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconDots } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { cn } from "@kandev/ui/lib/utils";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import Link from "@/components/routing/app-link";
import { GridSpinner } from "@/components/grid-spinner";
import { sanitizeSessionErrorDetails } from "@/lib/session-error-details";
import type { NoticeAction, NoticePlacement } from "./recovery-notice-actions";

/** A placed recovery action. Route, storage and recovery choices share this shape. */
export type NoticeChoice = NoticeAction & {
  onClick?: () => void;
  testId?: string;
  /** Renders as a link, such as the storage settings page. */
  href?: string;
};

export const NOTICE_MENU_ITEM_CLASS =
  "cursor-pointer whitespace-normal wrap-anywhere max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

/**
 * A visible notice action keeps the surrounding desktop density (28px) and
 * grows when its label wraps. On touch surfaces it keeps the 44px target and
 * the shared 32px painted face, and still grows for wrapped labels.
 */
export const NOTICE_ACTION_CLASS =
  "cursor-pointer whitespace-normal h-auto min-h-7 max-md:h-auto max-md:flex-1 [@media(pointer:coarse)]:h-auto";

/** The shared action button. The visible face is 32px and the phone target is 44px. */
export function NoticeChoiceButton({
  choice,
  primary,
  recommended = false,
  disabled,
}: {
  choice: NoticeChoice;
  primary: boolean;
  recommended?: boolean;
  disabled: boolean;
}) {
  const blocked = disabled || Boolean(choice.disabled);
  const className = controlSizingClassName("standard", NOTICE_ACTION_CLASS);
  if (choice.href) {
    return (
      <Button asChild variant={primary ? "default" : "outline"} className={className}>
        <Link
          href={choice.href}
          data-testid={choice.testId}
          title={choice.tooltip}
          aria-disabled={blocked || undefined}
          tabIndex={blocked ? -1 : undefined}
          className={cn(blocked && "pointer-events-none opacity-45")}
          onClick={(event) => {
            if (blocked) event.preventDefault();
          }}
        >
          {choice.label}
        </Link>
      </Button>
    );
  }
  return (
    <Button
      type="button"
      variant={primary ? "default" : "outline"}
      className={className}
      disabled={blocked}
      title={choice.tooltip}
      onClick={choice.onClick}
      data-testid={choice.testId}
      data-recommended={recommended || undefined}
    >
      {choice.label}
    </Button>
  );
}

/** The consequence of an action, which stays readable without hover. */
export function noticeChoiceConsequence(choice: NoticeChoice | null) {
  if (choice?.disclosure) return choice.disclosure;
  return choice?.tooltip ? sanitizeSessionErrorDetails(choice.tooltip, 240) : undefined;
}

/** A menu entry for an action the notice moved out of the visible row. */
export function NoticeMenuItem({ choice, disabled }: { choice: NoticeChoice; disabled: boolean }) {
  const descriptionText = noticeChoiceConsequence(choice);
  const description = descriptionText ? (
    <span className="block whitespace-normal text-xs text-muted-foreground">{descriptionText}</span>
  ) : null;
  if (choice.href) {
    return (
      <DropdownMenuItem asChild className={NOTICE_MENU_ITEM_CLASS}>
        <Link href={choice.href} data-testid={choice.testId}>
          {choice.label}
          {description}
        </Link>
      </DropdownMenuItem>
    );
  }
  return (
    <DropdownMenuItem
      className={NOTICE_MENU_ITEM_CLASS}
      disabled={disabled || choice.disabled}
      title={choice.tooltip}
      onSelect={choice.onClick}
      data-testid={choice.testId}
    >
      {choice.label}
      {description}
    </DropdownMenuItem>
  );
}

export type RecoveryNoticeProps = {
  testId?: string;
  /** Marks the action row busy while an operation runs. */
  busy?: boolean;
  /** The title is the live announcement when the reason is hidden. */
  titleLive?: boolean;
  /** The reason is a status message, such as a failed attempt. */
  reasonAnnounced?: boolean;
  /** The state icon. Only the icon carries the warning colour. */
  icon: ReactNode;
  title: string;
  reason?: ReactNode;
  reasonTestId?: string;
  /** Text shown while an operation runs; actions stay in place but disabled. */
  busyLabel?: string | null;
  /** Status lines under the reason, before the action row. */
  meta?: ReactNode;
  /** Content below the header row, such as login methods or workspace progress. */
  body?: ReactNode;
  main?: ReactNode;
  second?: ReactNode;
  /** Menu entries. The menu is absent when there are none and no details. */
  menu?: ReactNode;
  menuTestId?: string;
  details?: ReactNode;
  detailsTestId?: string;
};

/** Compact composer-position notice: one state, one short reason, at most two actions. */
export function RecoveryNotice({
  testId,
  busy = false,
  titleLive = false,
  reasonAnnounced = false,
  icon,
  title,
  reason,
  reasonTestId,
  busyLabel,
  meta,
  body,
  main,
  second,
  menu,
  menuTestId = "recovery-notice-more-actions",
  details,
  detailsTestId = "recovery-technical-details",
}: RecoveryNoticeProps) {
  const [detailsOpen, setDetailsOpen] = useState(false);
  return (
    <div className="p-3" data-testid={testId}>
      <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2">
        {icon}
        <div className="min-w-0 flex-1 basis-48">
          <NoticeTitleBlock
            title={title}
            titleLive={titleLive}
            reason={reason}
            reasonTestId={reasonTestId}
            reasonAnnounced={reasonAnnounced}
            meta={meta}
          />
          <NoticeStatus label={busyLabel ?? null} />
        </div>
        <NoticeActions
          busy={busy}
          main={main}
          second={second}
          menu={menu}
          menuTestId={menuTestId}
          details={details}
          detailsTestId={detailsTestId}
          detailsOpen={detailsOpen}
          onToggleDetails={() => setDetailsOpen((open) => !open)}
        />
      </div>
      {body && <div className="mt-2 min-w-0 empty:hidden">{body}</div>}
      {detailsOpen && details && (
        <div className="mt-2 min-w-0 border-t border-border pt-2 text-xs text-muted-foreground">
          {details}
        </div>
      )}
    </div>
  );
}

function NoticeTitleBlock({
  title,
  titleLive,
  reason,
  reasonTestId,
  reasonAnnounced,
  meta,
}: Pick<
  RecoveryNoticeProps,
  "title" | "titleLive" | "reason" | "reasonTestId" | "reasonAnnounced" | "meta"
>) {
  return (
    <div>
      <h3
        className="wrap-anywhere text-sm font-medium"
        aria-live={titleLive ? "polite" : undefined}
        aria-atomic={titleLive ? "true" : undefined}
      >
        {title}
      </h3>
      {reason && (
        <p
          className="wrap-anywhere text-xs text-muted-foreground"
          data-testid={reasonTestId}
          role={reasonAnnounced ? "status" : undefined}
        >
          {reason}
        </p>
      )}
      {meta}
    </div>
  );
}

type NoticeActionsProps = Pick<
  RecoveryNoticeProps,
  "busy" | "main" | "second" | "menu" | "menuTestId" | "details" | "detailsTestId"
> & {
  detailsOpen: boolean;
  onToggleDetails: () => void;
};

function NoticeActions({
  busy = false,
  main,
  second,
  menu,
  menuTestId = "recovery-notice-more-actions",
  details,
  detailsTestId = "recovery-technical-details",
  detailsOpen,
  onToggleDetails,
}: NoticeActionsProps) {
  const hasMenu = Boolean(menu) || Boolean(details);
  if (!main && !second && !hasMenu) return null;
  return (
    <div className="flex min-w-0 items-center gap-2 max-md:w-full" aria-busy={busy || undefined}>
      {main}
      {second}
      {hasMenu && (
        <NoticeMenu
          testId={menuTestId}
          detailsTestId={detailsTestId}
          detailsOpen={detailsOpen}
          onToggleDetails={onToggleDetails}
          hasDetails={Boolean(details)}
        >
          {menu}
        </NoticeMenu>
      )}
    </div>
  );
}

/**
 * Maps a placement to the notice slots. The handoff is rendered by the caller
 * in the mode that the placement chose: a button beside the main action, or a
 * submenu inside the menu.
 */
export function noticeSlots(
  placement: NoticePlacement<NoticeChoice>,
  busy: boolean,
  renderHandoff?: (mode: "button" | "menu") => ReactNode,
) {
  const handoffMode = placement.handoff === "none" ? null : placement.handoff;
  const handoff =
    handoffMode && renderHandoff
      ? renderHandoff(handoffMode === "second" ? "button" : "menu")
      : null;
  const items: ReactNode[] = placement.menu.map((choice) => (
    <NoticeMenuItem key={choice.kind} choice={choice} disabled={busy} />
  ));
  if (handoffMode === "menu") items.push(<Fragment key="handoff">{handoff}</Fragment>);
  return {
    main: placement.main ? (
      <NoticeChoiceButton choice={placement.main} primary recommended disabled={busy} />
    ) : null,
    second: noticeSecondSlot(placement, busy, handoffMode === "second" ? handoff : null),
    menu: items.length > 0 ? items : null,
  };
}

/** The second slot is the placed choice, or the handoff button when the placement puts it there. */
function noticeSecondSlot(
  placement: NoticePlacement<NoticeChoice>,
  busy: boolean,
  handoffButton: ReactNode,
): ReactNode {
  if (placement.second) {
    return <NoticeChoiceButton choice={placement.second} primary={false} disabled={busy} />;
  }
  return handoffButton;
}

function NoticeStatus({ label }: { label: string | null }) {
  if (!label) return null;
  return (
    <div
      role="status"
      data-testid="recovery-progress-status"
      aria-live="polite"
      className="mt-2 flex min-h-5 items-center gap-2 text-sm font-medium text-foreground"
    >
      <span className="flex shrink-0" aria-hidden="true">
        <GridSpinner className="text-primary" />
      </span>
      <span>{label}</span>
    </div>
  );
}

function NoticeMenu({
  testId,
  detailsTestId,
  detailsOpen,
  onToggleDetails,
  hasDetails,
  children,
}: {
  testId: string;
  detailsTestId: string;
  detailsOpen: boolean;
  onToggleDetails: () => void;
  hasDetails: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          className={controlSizingClassName("icon", "shrink-0 cursor-pointer p-0")}
          aria-label={t("task:moreActions")}
          data-testid={testId}
        >
          <IconDots className="size-4" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto max-w-[calc(100vw-2rem)]">
        {children}
        {hasDetails && (
          <DropdownMenuItem
            className={NOTICE_MENU_ITEM_CLASS}
            onSelect={onToggleDetails}
            data-testid={detailsTestId}
          >
            {detailsOpen ? t("task:hideDetails") : t("chat:technicalDetails")}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
