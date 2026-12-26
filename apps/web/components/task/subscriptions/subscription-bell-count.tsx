"use client";

import { IconBell } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { formatNumber } from "@/lib/i18n/formats";
import { cn } from "@/lib/utils";

export function SubscriptionBellCount({
  count,
  className,
  testId,
}: {
  count: number;
  className?: string;
  testId?: string;
}) {
  const { t } = useTranslation();
  if (count < 1) return null;
  const label = t("task:subscriptions.watchCount", { count });
  return (
    <span
      role="img"
      aria-label={label}
      title={label}
      data-testid={testId}
      className={cn("inline-flex shrink-0 items-center gap-0.5 text-muted-foreground", className)}
    >
      <IconBell className="size-3" aria-hidden="true" />
      <span className="tabular-nums text-[10px] leading-none">{formatNumber(count)}</span>
    </span>
  );
}
