"use client";

import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import Link from "@/components/routing/app-link";

type EnvironmentGroupProps = {
  id: string;
  title: string;
  scope: string;
  readOnly?: boolean;
  settingsHref?: string;
  impact?: ReactNode;
  defaultOpen?: boolean;
  children: ReactNode;
};

/** One source group: heading, text scope label, impact statement, and rows. */
export function EnvironmentGroup({
  id,
  title,
  scope,
  readOnly,
  settingsHref,
  impact,
  defaultOpen = true,
  children,
}: EnvironmentGroupProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(defaultOpen);
  const Chevron = open ? IconChevronDown : IconChevronRight;
  return (
    <Collapsible open={open} onOpenChange={setOpen} asChild>
      <section className="border-b border-border/70 py-2" data-testid={`env-group-${id}`}>
        <div className="flex flex-wrap items-center gap-2 px-3">
          <CollapsibleTrigger
            className="flex min-w-0 cursor-pointer items-center gap-1 text-xs font-semibold uppercase tracking-wide text-muted-foreground pointer-coarse:min-h-11"
            aria-label={t("task:envPanelToggleGroup", { group: title })}
          >
            <Chevron className="size-3.5 shrink-0" aria-hidden />
            <span className="truncate">{title}</span>
          </CollapsibleTrigger>
          <Badge variant="outline">{scope}</Badge>
          {readOnly && <Badge variant="secondary">{t("task:envPanelReadOnly")}</Badge>}
          {settingsHref && (
            <Link
              href={settingsHref}
              className="ml-auto text-xs text-primary underline-offset-4 hover:underline pointer-coarse:min-h-11 pointer-coarse:content-center"
            >
              {t("task:envPanelEditInSettings")}
            </Link>
          )}
        </div>
        <CollapsibleContent className="space-y-2 px-3 pt-2">
          {impact && <div className="text-xs text-muted-foreground">{impact}</div>}
          {children}
        </CollapsibleContent>
      </section>
    </Collapsible>
  );
}

/** Muted single-line state inside a group: empty, loading, not visible. */
export function EnvironmentGroupNote({
  children,
  testId,
}: {
  children: ReactNode;
  testId?: string;
}) {
  return (
    <p className="text-xs text-muted-foreground" data-testid={testId}>
      {children}
    </p>
  );
}
