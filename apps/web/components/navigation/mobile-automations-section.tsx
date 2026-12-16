import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight, IconListDetails } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { useWorkspaceAutomations } from "@/components/runs/use-workspace-automations";
import { useAutomationSummaries } from "@/components/runs/use-automation-summaries";
import { useLiveRefresh } from "@/components/runs/use-live-refresh";
import { useAutomationRunRecorded } from "@/components/runs/use-automation-run-recorded";
import { buildAutomationRows } from "@/components/runs/automation-rows";
import { AUTOMATIONS_HREF } from "@/components/runs/runs-view";
import { workspaceSettingsHref } from "@/lib/settings/workspace-settings-tabs";
import { MobileAutomationRow } from "./mobile-automation-row";

export function MobileAutomationsSection({
  workspaceId,
  onNavigate,
  children,
}: {
  workspaceId: string;
  onNavigate: () => void;
  children?: ReactNode;
}) {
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
}: {
  workspaceId: string;
  onNavigate: () => void;
}) {
  const { t } = useTranslation();
  const list = useWorkspaceAutomations(workspaceId);
  const activity = useAutomationSummaries(workspaceId);
  useLiveRefresh(true, activity.refresh);
  useAutomationRunRecorded(workspaceId, undefined, activity.refresh);
  const rows = buildAutomationRows(list.automations, activity.summaries);
  const pending = list.loading || activity.loading;
  const error = list.error || activity.error;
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
            {list.error
              ? t("automations:failedToLoadAutomations")
              : t("automations:failedToLoadAutomationActivity")}
          </p>
          <Button
            variant="outline"
            className="cursor-pointer h-11"
            onClick={() => {
              list.refresh();
              activity.refresh();
            }}
          >
            {t("automations:tryAgain")}
          </Button>
        </div>
      )}
      {!list.loading &&
        !list.error &&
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
