import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

const TONES = {
  success: "bg-emerald-500",
  attention: "bg-warning",
  progress: "bg-primary",
  muted: "bg-muted-foreground/50",
} as const;

export type SettingsStatusTone = keyof typeof TONES;

/** A status as a coloured dot with its text, without a badge frame. */
export function SettingsStatusDot({
  tone,
  children,
  className,
  testId,
}: {
  tone: SettingsStatusTone;
  children: ReactNode;
  className?: string;
  testId?: string;
}) {
  return (
    <span
      className={cn(
        "inline-flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground",
        className,
      )}
      data-testid={testId}
    >
      <span aria-hidden="true" className={cn("size-1.5 shrink-0 rounded-full", TONES[tone])} />
      <span className="min-w-0">{children}</span>
    </span>
  );
}
