"use client";

import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import {
  IconChevronDown,
  IconChevronRight,
  IconExternalLink,
  IconHourglass,
  IconInfoCircle,
  IconLock,
} from "@tabler/icons-react";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { cn } from "@/lib/utils";
import { EnvironmentHint } from "./environment-hint";
import { useEnvironmentView } from "./environment-view-context";

/** Marks a direct child that keeps its section visible; filtered-out groups render nothing. */
const SECTION_ITEM = { "data-env-item": "" };

/**
 * A precedence section. It hides itself when no group or note inside it
 * renders, which happens when a filter leaves it empty.
 */
export function EnvironmentSection({
  id,
  title,
  info,
  children,
}: {
  id: string;
  title: string;
  info: string;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <section className="pb-2 not-has-[[data-env-item]]:hidden" data-testid={`env-section-${id}`}>
      <h3 className="mb-1 flex min-h-8 items-center gap-1 border-y border-border/70 bg-muted/40 px-3 text-xs font-semibold text-foreground pointer-coarse:min-h-11 pointer-coarse:text-sm">
        {title}
        <EnvironmentHint
          label={t("task:envPanelAbout", { section: title })}
          description={info}
          testId={`env-section-info-${id}`}
        >
          <IconInfoCircle aria-hidden />
        </EnvironmentHint>
      </h3>
      {children}
    </section>
  );
}

/** A precedence rank badge whose hint explains how ranks resolve a key. */
function RankBadge({ rank }: { rank: 1 | 2 }) {
  const { t } = useTranslation();
  return (
    <EnvironmentHint
      label={t("task:envPanelRank", { rank })}
      description={t("task:envPanelPrecedenceInfo")}
      className="text-[10.5px] font-semibold text-muted-foreground"
      testId="env-rank"
    >
      <span className="inline-flex h-4 min-w-4 items-center justify-center rounded border border-border px-1">
        {rank}
      </span>
    </EnvironmentHint>
  );
}

/** Lock icon for a group the panel cannot edit, explaining why. */
export function ReadOnlyHint({ description }: { description: string }) {
  const { t } = useTranslation();
  return (
    <EnvironmentHint
      label={t("task:envPanelReadOnly")}
      description={description}
      className="text-muted-foreground"
    >
      <IconLock aria-hidden />
    </EnvironmentHint>
  );
}

/** Icon link to the Settings page that owns a read-only group. */
export function SettingsLink({ href, name }: { href: string; name: string }) {
  const { t } = useTranslation();
  const label = t("task:envPanelOpenSettings", { name });
  return (
    <Link
      href={href}
      aria-label={label}
      title={label}
      className="inline-flex size-6 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground pointer-coarse:size-11 [&_svg]:size-3.5"
    >
      <IconExternalLink aria-hidden />
    </Link>
  );
}

/** Count of changed launch keys defined by this source group. */
function PendingCount({ count }: { count: number }) {
  const { t } = useTranslation();
  if (count === 0) return null;
  return (
    <EnvironmentHint
      label={t("task:envPanelPendingCount", { count })}
      description={t("task:envPanelPendingInfo")}
      className="text-warning"
      testId="env-group-pending"
    >
      <IconHourglass aria-hidden />
      {count}
    </EnvironmentHint>
  );
}

export function EnvironmentRetryAction({
  onRetry,
  testId,
}: {
  onRetry: () => void;
  testId: string;
}) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      onClick={onRetry}
      className="h-7 px-2 text-xs pointer-coarse:min-h-11"
      data-testid={testId}
    >
      {t("task:retry")}
    </Button>
  );
}

type GroupCount = { matched: number; total: number };

type EnvironmentGroupProps = {
  id: string;
  title: string;
  /** Source kind shown dimmed before the title, such as "Executor profile". */
  kind?: string;
  /** Dimmed text before the title, such as a file's repository. */
  prefix?: string;
  icon: ReactNode;
  rank?: 1 | 2;
  /** Show the name in monospace, for file paths. */
  mono?: boolean;
  count?: GroupCount;
  pendingCount?: number;
  /** State icons after the count, such as read-only or Git warnings. */
  states?: ReactNode;
  /** Impact statement behind the info control. */
  info?: string;
  actions?: ReactNode;
  defaultOpen?: boolean;
  children: ReactNode;
};

function CountLabel({ count }: { count: GroupCount }) {
  const { t } = useTranslation();
  const { filter } = useEnvironmentView();
  return (
    <span className="shrink-0 text-[11.5px] text-muted-foreground tabular-nums" data-env-count="">
      {filter
        ? t("task:envPanelMatchedOf", { matched: count.matched, total: count.total })
        : count.total}
    </span>
  );
}

/** One source group: a one-line header that collapses its rows. */
export function EnvironmentGroup({
  id,
  title,
  kind,
  prefix,
  icon,
  rank,
  mono,
  count,
  pendingCount = 0,
  states,
  info,
  actions,
  defaultOpen = true,
  children,
}: EnvironmentGroupProps) {
  const { t } = useTranslation();
  const { filter } = useEnvironmentView();
  const [open, setOpen] = useState(defaultOpen);
  const expanded = open || filter !== null;
  const Chevron = expanded ? IconChevronDown : IconChevronRight;
  const name = `${prefix ?? ""}${title}`;
  const fullTitle = kind ? `${kind} ${name}` : name;
  return (
    <Collapsible open={expanded} onOpenChange={setOpen} asChild>
      <div className="pt-1 first-of-type:pt-0" data-testid={`env-group-${id}`} {...SECTION_ITEM}>
        <div className="flex h-8 items-center gap-1.5 pr-1.5 pl-2 pointer-coarse:h-11">
          <CollapsibleTrigger
            className="flex min-w-0 cursor-pointer items-center gap-1.5 text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
            aria-label={t("task:envPanelToggleGroup", { group: fullTitle })}
          >
            <Chevron className="size-3.5 shrink-0 text-muted-foreground" aria-hidden />
          </CollapsibleTrigger>
          {rank && <RankBadge rank={rank} />}
          {/* The keyboard toggle is the chevron; the name is a pointer shortcut to it. */}
          <span
            className="flex min-w-0 cursor-pointer items-center gap-1.5"
            onClick={(event) => {
              if ((event.target as HTMLElement).closest("button")) return;
              setOpen(!expanded);
            }}
          >
            <span className="shrink-0 text-muted-foreground [&_svg]:size-3.5">{icon}</span>
            <span
              className={cn(
                "min-w-0 truncate text-xs font-medium text-foreground",
                mono && "font-mono",
              )}
              title={fullTitle}
            >
              {kind && <span className="mr-1.5 font-normal text-muted-foreground">{kind}</span>}
              {prefix && <span className="text-muted-foreground">{prefix}</span>}
              {title}
            </span>
            {count && <CountLabel count={count} />}
          </span>
          <PendingCount count={pendingCount} />
          {states}
          <span className="flex-1" />
          {info && (
            <EnvironmentHint
              label={t("task:envPanelAbout", { section: fullTitle })}
              description={info}
              className="text-muted-foreground"
              testId={`env-group-info-${id}`}
            >
              <IconInfoCircle aria-hidden />
            </EnvironmentHint>
          )}
          {actions}
        </div>
        <CollapsibleContent className="pb-1">{children}</CollapsibleContent>
      </div>
    </Collapsible>
  );
}

/** Muted single-line state inside a group or section: empty, loading, not visible. */
export function EnvironmentGroupNote({
  children,
  testId,
  sectionItem,
}: {
  children: ReactNode;
  testId?: string;
  /** Keeps the enclosing section visible; only notes outside a filter set it. */
  sectionItem?: boolean;
}) {
  return (
    <p
      className="px-3 py-1 pl-10 text-xs text-muted-foreground"
      data-testid={testId}
      {...(sectionItem ? SECTION_ITEM : {})}
    >
      {children}
    </p>
  );
}
