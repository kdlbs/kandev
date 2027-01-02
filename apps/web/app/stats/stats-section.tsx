"use client";

import type { ReactNode } from "react";
import { cn } from "@kandev/ui/lib/utils";

/** A titled region. It is framed from the tablet width and flat on phones. */
export function StatsSection({
  title,
  note,
  actions,
  children,
  className,
  hideTitleOnPhone = false,
  testId,
}: {
  title?: string;
  note?: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
  hideTitleOnPhone?: boolean;
  testId?: string;
}) {
  return (
    <section
      className={cn("min-w-0 md:rounded-md md:border md:bg-card md:p-4", className)}
      data-testid={testId}
    >
      {(title || actions) && (
        <div className="mb-3 flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-1 md:min-h-7">
          {title && (
            <h2 className={cn("text-sm font-semibold", hideTitleOnPhone && "max-md:sr-only")}>
              {title}
            </h2>
          )}
          {note && <span className="text-xs text-muted-foreground">{note}</span>}
          {actions}
        </div>
      )}
      {children}
    </section>
  );
}

/** Joined choices. On touch, the button is a 44px target around the painted face. */
export function SegmentedControl<T extends string>({
  label,
  value,
  choices,
  onChange,
}: {
  label: string;
  value: T;
  choices: readonly { value: T; label: string }[];
  onChange: (value: T) => void;
}) {
  return (
    <div className="flex shrink-0" role="group" aria-label={label}>
      {choices.map((choice) => (
        <button
          key={choice.value}
          type="button"
          className="group/segment flex h-7 cursor-pointer items-center justify-center text-xs text-muted-foreground outline-none max-md:h-11 max-md:min-w-11 pointer-coarse:h-11 pointer-coarse:min-w-11"
          aria-pressed={value === choice.value}
          onClick={() => onChange(choice.value)}
        >
          <span className="flex h-7 w-full items-center justify-center border-y border-r px-2.5 transition-colors group-first/segment:rounded-l-md group-first/segment:border-l group-last/segment:rounded-r-md group-hover/segment:text-foreground group-focus-visible/segment:ring-2 group-focus-visible/segment:ring-inset group-focus-visible/segment:ring-ring group-aria-pressed/segment:bg-muted group-aria-pressed/segment:text-foreground max-md:h-8">
            {choice.label}
          </span>
        </button>
      ))}
    </div>
  );
}

export function StatsTotals({
  children,
  className,
  label,
  testId,
}: {
  children: ReactNode;
  className?: string;
  label?: string;
  testId: string;
}) {
  return (
    <section
      className={cn(
        "grid grid-cols-2 gap-x-4 gap-y-4 md:gap-px md:overflow-hidden md:rounded-md md:border md:bg-border",
        className,
      )}
      aria-label={label}
      data-testid={testId}
    >
      {children}
    </section>
  );
}

export function StatsTotal({
  label,
  children,
  detail,
  testId,
}: {
  label: string;
  children: ReactNode;
  detail?: ReactNode;
  testId?: string;
}) {
  return (
    <div className="min-w-0 md:bg-card md:px-4 md:py-3" data-testid={testId}>
      <div className="truncate text-xs text-muted-foreground">{label}</div>
      <div className="mt-0.5 min-w-0 text-lg/6 font-semibold tabular-nums">{children}</div>
      {detail && <div className="mt-0.5 text-xs text-muted-foreground">{detail}</div>}
    </div>
  );
}
