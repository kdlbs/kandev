"use client";

import { useTranslation } from "react-i18next";
import { useCallback, useEffect, useState } from "react";
import { IconBolt, IconPlayerPlay, IconPlayerStop, IconRefresh } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { PageTopbar } from "@/components/page-topbar";
import { AutomationEditor } from "@/components/automations/automation-editor";
import { SettingsSaveProvider } from "@/components/settings/settings-save-provider";
import { useAppStore } from "@/components/state-provider";
import { useForegroundRefresh } from "@/hooks/use-foreground-refresh";
import { useReconnectRefresh } from "@/hooks/use-reconnect-refresh";
import { useRouter } from "@/lib/routing/client-router";
import { cn } from "@/lib/utils";
import { stopAutomationRun, updateTrigger } from "@/lib/api/domains/automation-api";
import type { Automation, AutomationRun } from "@/lib/types/automation";
import { nextFiring } from "./automation-rows";
import { RunsDrawer } from "./runs-drawer";
import { RunsRail } from "./runs-rail";
import { RunTranscript } from "./run-transcript";
import {
  AutomationCredentialErrorMessage,
  parseAutomationCredentialRunError,
} from "@/components/automations/automation-credential-error";
import { isOpenRun } from "./run-status";
import { AUTOMATIONS_HREF, runHref, type AutomationDetailTab } from "./runs-view";
import { useAutomationActivity } from "./use-automation-activity";
import { useLiveRefresh } from "./use-live-refresh";
import { useAutomationChanged } from "./use-automation-changed";
import { useAutomationRunRecorded } from "./use-automation-run-recorded";
import { useRailWidth } from "./use-rail-width";
import { useManualTrigger } from "./use-manual-trigger";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { statusLabelKey } from "./run-status";

const MUTED_NOTE = "py-16 text-center text-sm text-muted-foreground";

/**
 * An automation belongs to one workspace. Switching workspaces with this page
 * open would otherwise leave the previous workspace's automation on screen
 * indefinitely, under a sidebar that says the user is somewhere else.
 */
function useWorkspaceGuard(automation: Automation | null, onLeave: () => void): boolean {
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const foreign = Boolean(
    automation && activeWorkspaceId && automation.workspace_id !== activeWorkspaceId,
  );
  useEffect(() => {
    if (foreign) onLeave();
  }, [foreign, onLeave]);
  return foreign;
}

function isSessionlessCredentialFailure(run: AutomationRun): boolean {
  return (
    !run.session_id &&
    !isOpenRun(run.status) &&
    parseAutomationCredentialRunError(run.error_message) !== null
  );
}

/**
 * The run the pane is showing. An explicit `?run=` wins; otherwise the newest,
 * because "what did it say last night" is the question this page exists for.
 * A requested run that is not in the window falls back rather than rendering an
 * empty pane that reads as a broken link.
 */
function selectRun(runs: AutomationRun[], requestedId: string | undefined): AutomationRun | null {
  // A workspace owner may receive stop authority while the protected session
  // identifier remains redacted. Keep that run selectable for its safe status
  // and Stop control without opening its transcript.
  const selectable = runs.filter(
    (run) =>
      Boolean(run.session_id) ||
      (run.can_stop && isOpenRun(run.status)) ||
      isSessionlessCredentialFailure(run),
  );
  if (selectable.length === 0) return null;
  const requested = requestedId ? selectable.find((run) => run.id === requestedId) : undefined;
  if (requested) return requested;
  return selectable.reduce((newest, run) =>
    Date.parse(run.created_at) > Date.parse(newest.created_at) ? run : newest,
  );
}

/**
 * The page's own topbar rather than a hand-rolled header: PageTopbar is `h-10`,
 * which is what the sidebar header is, and the two sit side by side. A bespoke
 * header drifts out of alignment the moment either one changes.
 */
function DetailHeader({
  automation,
  openRuns,
  runNow,
  triggering,
  refresh,
  loading,
  disabled,
}: {
  automation: Automation | null;
  openRuns: number;
  runNow: () => void;
  triggering: boolean;
  refresh: () => void;
  loading: boolean;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const next = automation ? nextFiring(automation, openRuns) : null;
  return (
    <PageTopbar
      title={automation?.name ?? t("automations:automation")}
      icon={<IconBolt className="h-4 w-4" />}
      backHref={AUTOMATIONS_HREF}
      backLabel={t("automations:automations")}
      leftActions={
        next ? (
          <span
            className={cn(
              // Hidden on a phone: the bar already carries a back label, the
              // automation's name and two actions, and this note has no width
              // budget left — it overran the title. The same information is a
              // tap away in the runs drawer, which states the schedule.
              "hidden truncate text-xs sm:inline",
              next.kind === "reason"
                ? "text-amber-600 dark:text-amber-500"
                : "text-muted-foreground",
            )}
            data-testid="automation-next-run"
          >
            {next.text}
          </span>
        ) : undefined
      }
      actions={
        <>
          {/* Waiting until tomorrow to find out whether a schedule works is the
              reason this sits on the reading surface and not only in settings. */}
          {automation?.can_trigger_now ? (
            <Button
              variant="outline"
              size="sm"
              className="max-md:min-h-11 [@media(any-pointer:coarse)]:min-h-11 cursor-pointer text-xs"
              onClick={runNow}
              disabled={disabled}
              data-testid="automation-run-now"
            >
              <IconPlayerPlay className="h-3.5 w-3.5" />
              {triggering ? t("automations:starting") : t("automations:runNow")}
            </Button>
          ) : null}
          <Button
            variant="ghost"
            size="icon-sm"
            className="cursor-pointer"
            onClick={refresh}
            disabled={loading}
            title={t("automations:refresh")}
            data-testid="automation-refresh"
          >
            <IconRefresh className={loading ? "h-4 w-4 animate-spin" : "h-4 w-4"} />
          </Button>
        </>
      }
    />
  );
}

function LoadError({ message, onRetry }: { message: string; onRetry: () => void }) {
  const { t } = useTranslation();
  return (
    <div
      className="flex flex-col items-center gap-3 py-16 text-center"
      data-testid="automation-error"
    >
      <p className="text-sm text-destructive">{message}</p>
      <Button variant="outline" size="sm" className="cursor-pointer" onClick={onRetry}>
        {t("automations:tryAgain")}
      </Button>
    </div>
  );
}

/** A deleted automation cannot be retried, so the only way on is back to the list. */
function AutomationMissing({ onLeave }: { onLeave: () => void }) {
  const { t } = useTranslation();
  return (
    <div
      className="flex flex-col items-center gap-3 px-4 py-16 text-center"
      role="status"
      data-testid="automation-missing"
    >
      <p className="text-sm text-muted-foreground">{t("automations:automationNoLongerExists")}</p>
      <Button
        variant="outline"
        size="sm"
        className="cursor-pointer [@media(pointer:coarse)]:min-h-11"
        onClick={onLeave}
      >
        {t("automations:openAutomations")}
      </Button>
    </div>
  );
}

/**
 * Configuration, reached from the rail's Details link rather than a tab beside
 * the transcript. A tab pair claims the two are done about equally; an
 * automation is configured once and read continuously.
 */
function ConfigureView({ automation }: { automation: Automation }) {
  return (
    <div className="min-h-0 flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-3xl px-4 py-4">
        <SettingsSaveProvider>
          <AutomationEditor workspaceId={automation.workspace_id} automationId={automation.id} />
        </SettingsSaveProvider>
      </div>
    </div>
  );
}

/**
 * The conversation, and nothing above it.
 *
 * The standing instruction used to be pinned here as a header block. It is the
 * same text on every run and it is long, so it pushed what the agent actually
 * said down the page on every visit. It now lives behind the run-detail button
 * in the rail (or the drawer, on a phone) — asked for once, rather than paid
 * for every time.
 */
function ActivityView({
  automationId,
  selected,
  hasRuns,
  loading,
  refresh,
}: {
  automationId: string;
  selected: AutomationRun | null;
  hasRuns: boolean;
  loading: boolean;
  refresh: () => void;
}) {
  const { t } = useTranslation();
  const [stopping, setStopping] = useState(false);
  const [stopError, setStopError] = useState<string | null>(null);

  useEffect(() => {
    setStopping(false);
    setStopError(null);
  }, [selected?.id]);

  const handleStop = async () => {
    if (!selected || !isOpenRun(selected.status) || stopping) return;
    setStopping(true);
    setStopError(null);
    try {
      await stopAutomationRun(automationId, selected.id);
      refresh();
    } catch (error) {
      setStopError(error instanceof Error ? error.message : t("common:requestFailed"));
    } finally {
      setStopping(false);
    }
  };

  if (!selected) {
    if (loading && !hasRuns)
      return <p className={MUTED_NOTE}>{t("automations:loadingActivity")}</p>;
    return (
      <p className={MUTED_NOTE} data-testid="automation-activity-empty">
        {hasRuns ? t("automations:noConversationForRun") : t("automations:hasNotRunYet")}
      </p>
    );
  }
  const credentialError = parseAutomationCredentialRunError(selected.error_message);
  return (
    <div className="flex min-h-0 flex-1 flex-col" data-testid="automation-activity">
      <div className="flex shrink-0 items-center justify-between gap-3 border-b border-border/60 px-4 py-2">
        <div className="min-w-0">
          <p className="truncate text-sm font-medium" data-testid="run-display-title">
            {selected.display_title || t("automations:run")}
          </p>
          <p className="truncate text-xs text-muted-foreground">
            {t(statusLabelKey(selected.status))}
          </p>
        </div>
        {isOpenRun(selected.status) && selected.can_stop && (
          <Button
            variant="destructive"
            size="sm"
            className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 shrink-0 cursor-pointer"
            onClick={() => void handleStop()}
            disabled={stopping}
            data-testid="automation-stop-run"
          >
            <IconPlayerStop className="h-3.5 w-3.5" />
            {stopping ? t("automations:stopping") : t("automations:stopCurrentRun")}
          </Button>
        )}
      </div>
      {stopError && (
        <p className="shrink-0 px-4 py-2 text-sm text-destructive" role="alert">
          {t("automations:failedToStopRun", { error: stopError })}
        </p>
      )}
      {credentialError ? (
        <div className="shrink-0 border-b border-border/60 px-4 py-3">
          <AutomationCredentialErrorMessage error={credentialError} context="run" />
        </div>
      ) : null}
      <RunConversation run={selected} />
    </div>
  );
}

function RunConversation({ run }: { run: AutomationRun }) {
  const { t } = useTranslation();
  if (run.session_id) {
    // Each firing in a shared session has its own transcript boundary.
    return (
      <RunTranscript
        key={`${run.session_id}:${run.turn_id ?? ""}:${run.id}`}
        sessionId={run.session_id}
        taskId={run.task_id || null}
        turnId={run.turn_id}
      />
    );
  }
  if (!isOpenRun(run.status)) return null;
  return (
    <p className={MUTED_NOTE} data-testid="automation-run-read-restricted">
      {t("automations:credentialRunOwnerStopInfo")}
    </p>
  );
}

/**
 * The conversation and its run switcher.
 *
 * Split out so the page component stays inside the complexity budget once the
 * responsive branch is added, and so the two compositions sit side by side
 * where a reader can compare them.
 */
function DetailBody({
  automation,
  tab,
  runs,
  selected,
  openRuns,
  loading,
  refresh,
  isMobile,
  rail,
  onSelectRun,
  onEnableSchedule,
}: {
  automation: Automation;
  tab: AutomationDetailTab;
  runs: AutomationRun[];
  selected: AutomationRun | null;
  openRuns: number;
  loading: boolean;
  refresh: () => void;
  isMobile: boolean;
  rail: ReturnType<typeof useRailWidth>;
  onSelectRun: (run: AutomationRun) => void;
  onEnableSchedule?: (triggerId: string) => Promise<void>;
}) {
  const switcher = isMobile ? (
    <RunsDrawer
      automation={automation}
      runs={runs}
      selectedRunId={selected?.id ?? null}
      onSelect={onSelectRun}
      openRuns={openRuns}
      onEnableSchedule={onEnableSchedule}
    />
  ) : (
    <RunsRail
      automation={automation}
      runs={runs}
      selectedRunId={selected?.id ?? null}
      onSelect={onSelectRun}
      openRuns={openRuns}
      onEnableSchedule={onEnableSchedule}
      width={rail.width}
      resizing={rail.resizing}
      onResizeStart={rail.onResizeStart}
    />
  );

  return (
    <div
      className={cn(
        "flex min-h-0 flex-1 overflow-hidden",
        // On a phone the switcher sits above the conversation rather than
        // beside it; a side-by-side split leaves neither usable.
        isMobile && "flex-col",
      )}
    >
      {isMobile && switcher}
      {/* min-w-0 or the transcript's wide code blocks push the rail off screen
          instead of scrolling inside their own container. */}
      <main className="flex min-h-0 min-w-0 flex-1 flex-col">
        {tab === "configure" ? (
          <ConfigureView automation={automation} />
        ) : (
          <ActivityView
            automationId={automation.id}
            selected={selected}
            hasRuns={runs.length > 0}
            loading={loading}
            refresh={refresh}
          />
        )}
      </main>
      {!isMobile && switcher}
    </div>
  );
}

function needsPolling({
  foreign,
  notFound,
  openRuns,
  hasVisibleOpenRun,
  hasPendingRetries,
  settling,
  error,
}: {
  foreign: boolean;
  notFound: boolean;
  openRuns: number;
  hasVisibleOpenRun: boolean;
  hasPendingRetries: boolean;
  settling: boolean;
  error: string | null;
}): boolean {
  if (foreign || notFound) return false;
  return openRuns > 0 || hasVisibleOpenRun || hasPendingRetries || settling || error != null;
}

export function AutomationDetailPage({
  automationId,
  tab,
  runId,
}: {
  automationId: string;
  tab: AutomationDetailTab;
  runId?: string;
}) {
  const router = useRouter();
  const {
    automation,
    runs,
    openRuns,
    hasPendingRetries,
    loading,
    error,
    notFound,
    refresh,
    refreshIfIdle,
  } = useAutomationActivity(automationId);
  const { runNow, triggering, settling } = useManualTrigger(automationId, refresh);
  const enableSchedule = useCallback(
    async (triggerId: string) => {
      const result = await updateTrigger(triggerId, { enabled: true });
      if (!result.updated) throw new Error("Schedule trigger update was not applied");
      await refresh();
    },
    [refresh],
  );
  const leaveForList = useCallback(() => router.push(AUTOMATIONS_HREF), [router]);
  const foreign = useWorkspaceGuard(automation, leaveForList);
  // `settling` as well as `openRuns`: the run row is written after the fire
  // returns, so gating only on what the page can already see leaves a window
  // where a just-fired run appears and finishes without the page ever asking
  // again — and every note derived from that snapshot, including the amber one
  // explaining why the automation will not fire next, goes stale with it.
  // A visible open row is a second live signal: the summary deliberately
  // excludes some task/session states, but the rail still truthfully says
  // Running until the run query returns a terminal status.
  const hasVisibleOpenRun = runs.some((run) => isOpenRun(run.status));
  useLiveRefresh(
    needsPolling({
      foreign,
      notFound,
      openRuns,
      hasVisibleOpenRun,
      hasPendingRetries,
      settling,
      error,
    }),
    refreshIfIdle,
  );
  // The active workspace is known before the first read settles, so a change
  // committed during that read is not missed.
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const eventWorkspaceId = foreign ? undefined : (activeWorkspaceId ?? automation?.workspace_id);
  useAutomationChanged(eventWorkspaceId, automationId, refresh);
  useAutomationRunRecorded(eventWorkspaceId, automationId, refresh);
  useForegroundRefresh(refreshIfIdle, !foreign && !notFound, automationId);
  useReconnectRefresh(refresh, !foreign && !notFound);
  const rail = useRailWidth();
  const { isMobile } = useResponsiveBreakpoint();

  const selected = selectRun(runs, runId);
  const show = !foreign && automation;

  return (
    <div className="flex h-full min-h-0 w-full flex-col bg-background">
      <DetailHeader
        automation={foreign ? null : automation}
        openRuns={openRuns}
        runNow={() => void runNow()}
        triggering={triggering}
        refresh={refresh}
        loading={loading}
        disabled={triggering || !automation || foreign}
      />
      {notFound && <AutomationMissing onLeave={leaveForList} />}
      {error && !notFound && <LoadError message={error} onRetry={refresh} />}
      {show && (
        <DetailBody
          automation={automation}
          tab={tab}
          runs={runs}
          selected={selected}
          openRuns={openRuns}
          loading={loading}
          refresh={refresh}
          isMobile={isMobile}
          rail={rail}
          onSelectRun={(run) => router.push(runHref(automationId, run.id))}
          onEnableSchedule={tab === "activity" ? enableSchedule : undefined}
        />
      )}
    </div>
  );
}
