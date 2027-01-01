import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight, IconListDetails } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { buildAutomationRows } from "@/components/runs/automation-rows";
import { AUTOMATIONS_HREF } from "@/components/runs/runs-view";
import { workspaceSettingsHref } from "@/lib/settings/workspace-settings-tabs";
import type { Automation, AutomationSummary } from "@/lib/types/automation";
import { MobileAutomationRow } from "./mobile-automation-row";

type MobileAutomationsSectionProps = {
  workspaceId: string;
  onNavigate: () => void;
  automations: Automation[];
  definitionsLoading: boolean;
  definitionsError: string | null;
  summaries: AutomationSummary[];
  summariesLoading: boolean;
  summariesError: string | null;
  refresh: () => void;
  children?: ReactNode;
};

export function MobileAutomationsSection({
  workspaceId,
  onNavigate,
  children,
  automations,
  definitionsLoading,
  definitionsError,
  summaries,
  summariesLoading,
  summariesError,
  refresh,
}: MobileAutomationsSectionProps) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  return (
    <section
      className="flex flex-col gap-2 border-t border-border pt-2"
      data-testid="mobile-automations-section"
    >
      <Button
        variant="ghost"
        className="cursor-pointer h-11 w-full justify-start gap-2 px-0 text-sm font-medium hover:bg-transparent aria-expanded:bg-transparent"
        aria-expanded={expanded}
        aria-controls="mobile-automations-body"
        onClick={() => setExpanded(!expanded)}
      >
        {t("automations:automations")}
        {expanded ? (
          <IconChevronDown className="size-3.5 text-muted-foreground" />
        ) : (
          <IconChevronRight className="size-3.5 text-muted-foreground" />
        )}
      </Button>
      {expanded && (
        <div id="mobile-automations-body" className="flex flex-col gap-2">
          {children ?? (
            <MobileAutomationRows
              key={workspaceId}
              workspaceId={workspaceId}
              onNavigate={onNavigate}
              automations={automations}
              definitionsLoading={definitionsLoading}
              definitionsError={definitionsError}
              summaries={summaries}
              summariesLoading={summariesLoading}
              summariesError={summariesError}
              refresh={refresh}
            />
          )}
          <Button
            asChild
            variant="outline"
            className="cursor-pointer h-11 w-full justify-start gap-3 px-3 text-sm"
          >
            <Link href={AUTOMATIONS_HREF} onClick={onNavigate}>
              <IconListDetails className="size-4 shrink-0" aria-hidden="true" />
              <span className="min-w-0 flex-1 truncate text-left">
                {t("automations:openAutomations")}
              </span>
              <IconChevronRight
                className="size-3.5 shrink-0 text-muted-foreground"
                aria-hidden="true"
              />
            </Link>
          </Button>
        </div>
      )}
    </section>
  );
}

function MobileAutomationRows({
  workspaceId,
  onNavigate,
  automations,
  definitionsLoading,
  definitionsError,
  summaries,
  summariesLoading,
  summariesError,
  refresh,
}: {
  workspaceId: string;
  onNavigate: () => void;
  automations: Automation[];
  definitionsLoading: boolean;
  definitionsError: string | null;
  summaries: AutomationSummary[];
  summariesLoading: boolean;
  summariesError: string | null;
  refresh: () => void;
}) {
  const { t } = useTranslation();
  const rows = buildAutomationRows(automations, summaries);
  const pending = definitionsLoading || summariesLoading;
  const error = definitionsError || summariesError;
  return (
    <div className="flex flex-col gap-2">
      {pending && (
        <p role="status" className="text-sm text-muted-foreground">
          {t("common:loading")}
        </p>
      )}
      {error && (
        <div role="alert" className="space-y-2 text-sm">
          <p>
            {definitionsError
              ? t("automations:failedToLoadAutomations")
              : t("automations:failedToLoadAutomationActivity")}
          </p>
          <Button variant="outline" className="cursor-pointer h-11" onClick={refresh}>
            {t("automations:tryAgain")}
          </Button>
        </div>
      )}
      {!definitionsLoading &&
        rows.map(({ automation, state, lastRun }) => (
          <MobileAutomationRow
            key={automation.id}
            shortcut={{
              id: automation.id,
              label: automation.name,
              href: `${AUTOMATIONS_HREF}/${automation.id}`,
              available: true,
            }}
            activity={{
              state: pending || error ? "unknown" : state,
              loading: pending,
              error: Boolean(error),
              lastRun: lastRun ?? undefined,
            }}
            failureExplained
            onNavigate={onNavigate}
          />
        ))}
      <Button asChild variant="outline" className="cursor-pointer h-11 justify-start px-3">
        <Link
          href={`${workspaceSettingsHref(workspaceId, "automations")}/new`}
          onClick={onNavigate}
        >
          {t("automations:setUpAnAutomation")}
        </Link>
      </Button>
    </div>
  );
}
