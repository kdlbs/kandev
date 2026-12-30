import { Children, type ReactNode } from "react";
import { IconX, type Icon } from "@tabler/icons-react";
import { cn } from "@kandev/ui/lib/utils";

export type AppNoticeTone = "info" | "warning" | "error" | "neutral";

const TONE_CLASSES: Record<AppNoticeTone, { bar: string; icon: string }> = {
  info: { bar: "border-primary/30 bg-primary/10", icon: "text-primary" },
  warning: { bar: "border-warning/30 bg-warning/10", icon: "text-warning" },
  error: { bar: "border-destructive/30 bg-destructive/10", icon: "text-destructive" },
  neutral: { bar: "border-border bg-muted/50", icon: "text-muted-foreground" },
};

type AppNoticeBarProps = {
  tone: AppNoticeTone;
  icon: Icon;
  iconClassName?: string;
  title: string;
  body: ReactNode;
  /** Changing values, such as a progress bar. They sit outside the live text. */
  detail?: ReactNode;
  /** Adds a close control: last on desktop, in the title row on phone. */
  onClose?: () => void;
  closeLabel?: string;
  /** Pass each action as its own child so the phone layout can count them. */
  children?: ReactNode;
  testId: string;
};

function hasContent(node: ReactNode): boolean {
  return node !== undefined && node !== null && node !== false;
}

/** Adds the phone grid placement only when the notice stacks. */
function placed(stacked: boolean, base: string, stackedClasses: string): string {
  return cn(base, stacked && stackedClasses);
}

function actionsClassName(count: number, hasDetail: boolean, stacked: boolean): string {
  return cn(
    "flex min-w-0 flex-wrap items-center gap-1.5",
    count > 1 && "max-md:w-full max-md:justify-end",
    hasDetail && "max-md:w-full max-md:pl-6",
    stacked && "max-md:col-span-full max-md:pl-6",
  );
}

/**
 * One application-wide problem in one compact in-flow row. With a close control,
 * phone stacks the rows: icon, title and close, body, detail, then actions.
 */
export function AppNoticeBar({
  tone,
  icon: NoticeIcon,
  iconClassName,
  title,
  body,
  detail,
  onClose,
  closeLabel,
  children,
  testId,
}: AppNoticeBarProps) {
  const urgent = tone === "error" || tone === "info";
  const classes = TONE_CLASSES[tone];
  const actions = Children.toArray(children);
  const hasDetail = hasContent(detail);
  const stacked = Boolean(onClose);
  return (
    <div
      role={urgent ? "alert" : "status"}
      aria-live={urgent ? "assertive" : "polite"}
      className={cn(
        "flex min-h-10 w-full min-w-0 shrink-0 flex-wrap items-center gap-x-2 gap-y-1 border-b px-3 py-1 text-sm",
        classes.bar,
        stacked && "max-md:grid max-md:grid-cols-[auto_minmax(0,1fr)_auto]",
      )}
      data-testid={testId}
    >
      <NoticeIcon
        className={cn(
          placed(stacked, "size-4 shrink-0", "max-md:col-start-1 max-md:row-start-1"),
          classes.icon,
          iconClassName,
        )}
        aria-hidden="true"
      />
      <p className={cn("min-w-0 flex-1 break-words text-foreground", stacked && "max-md:contents")}>
        <span
          className={placed(
            stacked,
            "mr-2 font-medium max-md:block",
            "max-md:col-start-2 max-md:row-start-1",
          )}
        >
          {title}
        </span>
        <span
          className={placed(stacked, "", "max-md:col-span-2 max-md:col-start-2 max-md:row-start-2")}
        >
          {body}
        </span>
      </p>
      {hasDetail && (
        <div
          aria-hidden="true"
          className={placed(
            stacked,
            "flex min-w-0 items-center gap-2 max-md:w-full max-md:pl-6",
            "max-md:col-span-full",
          )}
        >
          {detail}
        </div>
      )}
      {actions.length > 0 && (
        <div className={actionsClassName(actions.length, hasDetail, stacked)}>{actions}</div>
      )}
      {onClose && (
        <button
          type="button"
          aria-label={closeLabel}
          onClick={onClose}
          className="inline-flex shrink-0 cursor-pointer items-center justify-center text-muted-foreground hover:text-foreground md:size-7 max-md:col-start-3 max-md:row-start-1 max-md:size-11"
        >
          <IconX className="size-4" aria-hidden="true" />
        </button>
      )}
    </div>
  );
}
