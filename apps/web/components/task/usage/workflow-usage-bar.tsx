"use client";

import { cn } from "@/lib/utils";

/** Stripes mark waiting so that color is never the only difference. */
export const WAITING_PATTERN_CLASS =
  "bg-[repeating-linear-gradient(135deg,var(--color-primary)_0_2px,transparent_2px_5px)] opacity-60";

export function UsageShareBar({
  share,
  waitingShare = 0,
}: {
  share: number;
  waitingShare?: number;
}) {
  const percent = (value: number) => `${Math.round(value * 1000) / 10}%`;
  return (
    <span className="flex h-1.5 w-full overflow-hidden rounded-full bg-muted" aria-hidden="true">
      <span className="h-full bg-primary" style={{ width: percent(share - waitingShare) }} />
      <span
        className={cn("h-full", WAITING_PATTERN_CLASS)}
        style={{ width: percent(waitingShare) }}
      />
    </span>
  );
}
