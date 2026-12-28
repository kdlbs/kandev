"use client";
import type { ComponentType, ReactNode } from "react";
import { IconChevronRight } from "@tabler/icons-react";
import Link from "@/components/routing/app-link";

/** A full-width card that links from a settings page to one of its subpages. */
export function SettingsPageEntry({
  href,
  icon: Icon,
  title,
  description,
  descriptionId,
  badge,
  testId,
}: {
  href: string;
  icon: ComponentType<{ className?: string; "aria-hidden"?: boolean }>;
  title: string;
  description: string;
  descriptionId: string;
  badge?: ReactNode;
  testId?: string;
}) {
  const badgeId = `${descriptionId}-badge`;
  return (
    <Link
      href={href}
      aria-label={title}
      aria-describedby={badge ? `${badgeId} ${descriptionId}` : descriptionId}
      data-testid={testId}
      className="group flex w-full min-w-0 items-center gap-4 rounded-lg border border-border bg-card p-4 hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring cursor-pointer transition-colors duration-150 motion-reduce:transition-none"
    >
      <span className="shrink-0 rounded-md bg-muted p-2 text-muted-foreground">
        <Icon className="size-5" aria-hidden />
      </span>
      <span className="min-w-0 flex-1">
        <span className="flex flex-wrap items-center gap-2 text-sm font-medium">
          {title}
          {badge && <span id={badgeId}>{badge}</span>}
        </span>
        <span id={descriptionId} className="mt-1 block text-sm text-muted-foreground">
          {description}
        </span>
      </span>
      <IconChevronRight className="size-4 shrink-0 text-muted-foreground" aria-hidden />
    </Link>
  );
}
