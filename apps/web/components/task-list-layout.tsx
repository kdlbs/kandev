import type { ComponentProps, ReactNode } from "react";
import { IconChevronDown } from "@tabler/icons-react";
import { cn } from "@/lib/utils";

export function TaskListRows({ className, ...props }: ComponentProps<"div">) {
  return <div {...props} className={cn("min-w-0 divide-y divide-border/70", className)} />;
}

export function TaskListRow({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      {...props}
      className={cn(
        "flex min-h-10 min-w-0 items-center gap-2 px-4 py-1.5 text-sm transition-colors hover:bg-muted/40",
        "max-md:min-h-12 max-md:px-3 max-md:py-1",
        className,
      )}
    />
  );
}

export function TaskListRowTitle({ className, ...props }: ComponentProps<"span">) {
  return (
    <span
      {...props}
      className={cn(
        "line-clamp-2 min-w-0 flex-1 text-sm leading-5 font-medium [overflow-wrap:anywhere] max-md:line-clamp-1 max-md:text-[13px]",
        className,
      )}
    />
  );
}

export function TaskListChip({ className, ...props }: ComponentProps<"span">) {
  return (
    <span
      {...props}
      className={cn(
        "inline-flex max-w-full min-w-0 items-center gap-1.5 truncate rounded-full border border-border/80 bg-background/70 px-1.5 py-0.5 text-[11px] leading-4 font-medium text-foreground/80",
        className,
      )}
    />
  );
}

type TaskListGroupHeaderProps = {
  label: ReactNode;
  count: ReactNode;
  icon?: ReactNode;
  action?: ReactNode;
  touchSized: boolean;
  toggleProps: Omit<ComponentProps<"button">, "type" | "className" | "children"> & {
    "data-testid"?: string;
  };
  testId?: string;
  chevronTestId?: string;
  chevronHitAreaTestId?: string;
};

export function TaskListGroupHeader({
  label,
  count,
  icon,
  action,
  touchSized,
  toggleProps,
  testId,
  chevronTestId,
  chevronHitAreaTestId,
}: TaskListGroupHeaderProps) {
  return (
    <div
      data-testid={testId}
      className={cn(
        "flex min-h-10 min-w-0 items-center gap-2 rounded-sm bg-muted/75 px-2.5",
        touchSized && "min-h-12 px-1",
      )}
    >
      <button
        {...toggleProps}
        type="button"
        className={cn(
          "flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-left hover:text-foreground",
          touchSized ? "min-h-11" : "min-h-7",
        )}
      >
        <span
          className={cn(
            "inline-flex shrink-0 items-center justify-center",
            touchSized ? "size-11" : "size-4",
          )}
          data-testid={chevronHitAreaTestId}
        >
          <IconChevronDown
            className={cn(
              "size-4 transition-transform",
              toggleProps["aria-expanded"] === false && "-rotate-90",
            )}
            aria-hidden="true"
            data-testid={chevronTestId}
          />
        </span>
        {icon}
        <span className="min-w-0 truncate text-sm font-medium">{label}</span>
        <span className="shrink-0 rounded-full bg-background/70 px-1.5 py-0.5 text-[10px] tabular-nums text-muted-foreground">
          {count}
        </span>
      </button>
      {action}
    </div>
  );
}
