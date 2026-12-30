import { Children, type ReactNode } from "react";
import type { Icon } from "@tabler/icons-react";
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
  /** Pass each action as its own child so the phone layout can count them. */
  children?: ReactNode;
  testId: string;
};

/** One application-wide problem in one compact in-flow row. */
export function AppNoticeBar({
  tone,
  icon: NoticeIcon,
  iconClassName,
  title,
  body,
  children,
  testId,
}: AppNoticeBarProps) {
  const urgent = tone === "error" || tone === "info";
  const classes = TONE_CLASSES[tone];
  const actions = Children.toArray(children);
  return (
    <div
      role={urgent ? "alert" : "status"}
      aria-live={urgent ? "assertive" : "polite"}
      className={cn(
        "flex min-h-10 w-full min-w-0 shrink-0 flex-wrap items-center gap-x-2 gap-y-1 border-b px-3 py-1 text-sm",
        classes.bar,
      )}
      data-testid={testId}
    >
      <NoticeIcon
        className={cn("size-4 shrink-0", classes.icon, iconClassName)}
        aria-hidden="true"
      />
      <p className="min-w-0 flex-1 break-words text-foreground">
        <span className="mr-2 font-medium max-md:block">{title}</span>
        <span>{body}</span>
      </p>
      {actions.length > 0 && (
        <div
          className={cn(
            "flex min-w-0 flex-wrap items-center gap-1.5",
            actions.length > 1 && "max-md:w-full max-md:justify-end",
          )}
        >
          {actions}
        </div>
      )}
    </div>
  );
}
