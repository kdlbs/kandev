import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@kandev/ui/accordion";
import { Badge } from "@kandev/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@kandev/ui/card";
import { Spinner } from "@kandev/ui/spinner";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { IconChartPie, IconTrash } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import {
  formatDateTime,
  formatNumber,
  formatRelative,
  formatRelativeTime,
} from "@/lib/i18n/formats";
import type {
  StorageMaintenanceSettings,
  StorageMaintenanceRun,
  StorageOverviewResponse,
  StorageSummaryPartial,
} from "@/lib/types/system";
import { StorageGoCacheResult } from "./storage-go-cache-result";
import { storageRunSummary } from "./storage-run-summary";
import { StorageActionButton } from "./storage-action-button";
import { StorageSettingHelp } from "./storage-setting-help";
import {
  storageResources,
  SYSTEM_TEMPORARY_RESOURCE_ID,
  TEMPORARY_ARTIFACTS_RESOURCE_ID,
  type StorageResource,
  type Translate,
} from "./storage-overview-resources";
import { formatGigabytes } from "./storage-units";
import { StorageTemporaryEntries } from "./storage-temporary-entries";
import { useStorageOverviewFocus } from "./use-storage-overview-focus";
import { storageAnalysisTotal } from "./storage-totals";

interface Props {
  overview: StorageOverviewResponse | null;
  settings?: StorageMaintenanceSettings;
  loading?: boolean;
  error?: string | null;
  disabledReason?: string;
  latestGoCacheRun?: StorageMaintenanceRun;
  onRunGoCache: () => void;
  onRunTemporaryArtifacts?: () => void;
  onReviewTemporaryArtifacts?: () => void;
  focusTemporaryEntries?: number;
  focusTemporaryCleanup?: number;
}

function goCacheDisabledReason(
  t: Translate,
  overview: StorageOverviewResponse,
  pendingReason?: string,
  settings?: StorageMaintenanceSettings,
) {
  if (pendingReason) return pendingReason;
  const summary = overview.summary ?? overview.analysis.partial_summary;
  const goCache = summary?.go_cache;
  if (!goCache) return t("system:storageAnalysisSourcePending");
  if (goCache.owned !== true) {
    return t("system:storageGoCacheNotOwned");
  }
  const cleanupEligibleBytes = goCache.cleanup_eligible_size_bytes;
  if (
    typeof cleanupEligibleBytes !== "number" ||
    !Number.isFinite(cleanupEligibleBytes) ||
    cleanupEligibleBytes < 0
  ) {
    return t("system:storageAnalysisSourcePending");
  }
  if (cleanupEligibleBytes <= (settings ?? overview.settings).go_cache.max_bytes) {
    return t("system:storageGoCacheBelowLimit");
  }
  return undefined;
}

function temporaryArtifactsDisabledReason(
  t: Translate,
  overview: StorageOverviewResponse,
  pendingReason?: string,
) {
  if (pendingReason) return pendingReason;
  const summary =
    overview.summary?.temporary_artifacts ?? overview.analysis.partial_summary?.temporary_artifacts;
  if (!summary) return t("system:storageAnalysisSourcePending");
  if (overview.capabilities.temporary_artifacts_available !== true || summary.available === false) {
    return t("system:storageTemporaryArtifactsUnavailable");
  }
  if ((summary.stale_count ?? 0) === 0) {
    return t("system:storageTemporaryArtifactsNoStale");
  }
  return undefined;
}

interface ResourceRowProps {
  resource: StorageResource;
  goCacheCleanupDisabledReason?: string;
  latestGoCacheRun?: StorageMaintenanceRun;
  onRunGoCache: () => void;
  temporaryArtifactsCleanupDisabledReason?: string;
  onRunTemporaryArtifacts: () => void;
  onReviewTemporaryArtifacts: () => void;
}

function ResourceBar({ resource }: { resource: StorageResource }) {
  if (resource.sizeBytes === undefined) return null;
  return (
    <span
      className="order-3 block h-2 w-full min-w-0 basis-full overflow-hidden rounded-full bg-muted md:order-none md:col-start-2 md:w-auto md:basis-auto"
      data-testid={`storage-resource-${resource.id}-bar`}
      aria-hidden="true"
    >
      <span
        className="block h-full rounded-full bg-primary"
        data-testid={`storage-resource-${resource.id}-bar-fill`}
        style={{ width: `${resource.barPercent ?? 0}%` }}
      />
    </span>
  );
}

function GoCacheResourceActions({
  latestRun,
  disabledReason,
  onRun,
}: {
  latestRun?: StorageMaintenanceRun;
  disabledReason?: string;
  onRun: () => void;
}) {
  const { t } = useTranslation();
  const latestSummary = latestRun ? storageRunSummary(latestRun) : null;
  return (
    <>
      {latestRun && (
        <div className="mt-3 border-t pt-3">
          <StorageGoCacheResult
            result={latestRun.result}
            message={latestRun.message}
            busyPolicyEnabled={
              latestRun.settings_snapshot.go_cache?.allow_cleanup_while_busy === true
            }
            zeroComparison={latestSummary?.goCacheZeroComparison}
            testId="storage-go-cache-inline-result"
          />
        </div>
      )}
      <StorageActionButton
        variant="outline"
        className="mt-3 w-full sm:w-auto"
        disabledReason={disabledReason}
        onClick={onRun}
        data-testid="storage-go-cache-clean"
        focusId="go-cache-clean"
      >
        <IconTrash className="size-4" /> {t("system:storageCleanGoCache")}
      </StorageActionButton>
    </>
  );
}

function ResourceRow({
  resource,
  goCacheCleanupDisabledReason,
  latestGoCacheRun,
  onRunGoCache,
  temporaryArtifactsCleanupDisabledReason,
  onRunTemporaryArtifacts,
  onReviewTemporaryArtifacts,
}: ResourceRowProps) {
  const { t } = useTranslation();
  return (
    <AccordionItem
      value={resource.id}
      data-testid={`storage-resource-${resource.id}`}
      data-storage-resource-id={resource.id}
    >
      <AccordionTrigger
        className="min-h-7 cursor-pointer items-center px-3 no-underline max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        data-testid={`storage-resource-${resource.id}-trigger`}
        data-storage-focus-id="trigger"
      >
        <span className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1 md:grid md:grid-cols-[minmax(0,1fr)_minmax(8rem,16rem)_7rem] md:items-center md:gap-3">
          <span
            className="flex min-w-0 flex-1 flex-wrap items-center gap-2 break-words text-sm"
            data-testid={`storage-resource-${resource.id}-title`}
          >
            <span className="min-w-0 break-words">{resource.label}</span>
            {resource.partial && (
              <Badge
                variant="outline"
                className="text-[10px] font-normal"
                data-testid={`storage-resource-${resource.id}-partial`}
              >
                {t("system:storageSystemTemporaryPartial")}
              </Badge>
            )}
          </span>
          <ResourceBar resource={resource} />
          <span
            className="flex shrink-0 items-center gap-2 text-xs font-normal text-muted-foreground md:col-start-3 md:block md:min-w-0 md:w-full md:break-words md:text-right"
            data-testid={resource.source ? `storage-analysis-source-${resource.source}` : undefined}
          >
            {resource.value}
          </span>
        </span>
      </AccordionTrigger>
      <AccordionContent className="h-auto px-3">
        <p className="break-words text-muted-foreground">{resource.detail}</p>
        {resource.detailLines && resource.detailLines.length > 0 && (
          <div className="mt-2 space-y-1 text-xs text-muted-foreground">
            {resource.detailLines.map((line, index) => (
              <p key={`${resource.id}-detail-${index}`} className="break-words">
                {line}
              </p>
            ))}
          </div>
        )}
        {resource.warning && <p className="mt-2 break-words text-amber-600">{resource.warning}</p>}
        <ResourceTechnicalDetails
          resource={resource}
          label={t("system:storageHistoryTechnicalDetails")}
        />
        {resource.id === SYSTEM_TEMPORARY_RESOURCE_ID && resource.systemTemporary && (
          <StorageTemporaryEntries
            roots={resource.systemTemporary.roots}
            temporaryArtifacts={resource.temporaryArtifacts}
            onReviewCleanup={onReviewTemporaryArtifacts}
          />
        )}
        {resource.id === "go-cache" && (
          <GoCacheResourceActions
            latestRun={latestGoCacheRun}
            disabledReason={goCacheCleanupDisabledReason}
            onRun={onRunGoCache}
          />
        )}
        {resource.id === TEMPORARY_ARTIFACTS_RESOURCE_ID && (
          <StorageActionButton
            variant="outline"
            className="mt-3 w-full sm:w-auto"
            disabledReason={temporaryArtifactsCleanupDisabledReason}
            onClick={onRunTemporaryArtifacts}
            data-testid="storage-temporary-artifacts-clean"
            focusId="temporary-artifacts-clean"
          >
            <IconTrash className="size-4" /> {t("system:storageCleanTemporaryArtifacts")}
          </StorageActionButton>
        )}
      </AccordionContent>
    </AccordionItem>
  );
}

function ResourceTechnicalDetails({
  resource,
  label,
}: {
  resource: StorageResource;
  label: string;
}) {
  if (!resource.technicalDetails?.length) return null;
  return (
    <details
      className="mt-2 text-xs"
      data-testid={`storage-resource-${resource.id}-technical-details`}
    >
      <summary
        className="min-h-11 cursor-pointer py-3 text-muted-foreground md:min-h-7 md:py-1 [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:py-3"
        data-testid={`storage-resource-${resource.id}-technical-details-trigger`}
      >
        {label}
      </summary>
      <div className="space-y-1 pb-1 text-muted-foreground">
        {resource.technicalDetails.map((line, index) => (
          <p key={`${resource.id}-technical-${index}`} className="break-all">
            {line}
          </p>
        ))}
      </div>
    </details>
  );
}

function formatScanDuration(t: Translate, milliseconds: number): string {
  const value = Math.max(0, Math.round(milliseconds));
  if (value >= 60_000) {
    return t("system:storageAnalysisDurationMinutes", { value: Math.round(value / 60_000) });
  }
  if (value >= 1_000) {
    return t("system:storageAnalysisDurationSeconds", {
      value: formatNumber(value / 1_000, {
        minimumFractionDigits: 1,
        maximumFractionDigits: 1,
      }),
    });
  }
  return t("system:storageAnalysisDurationMilliseconds", { value });
}

function AnalysisTimingDisclosure({ overview }: { overview: StorageOverviewResponse }) {
  const { t } = useTranslation();
  const { analysis } = overview;
  if (analysis.state !== "ready" || !overview.analyzed_at || analysis.duration_ms == null) {
    return null;
  }
  const nextRefresh = analysis.refresh_due_at
    ? t("system:storageAnalysisNextRefresh", {
        absolute: formatDateTime(analysis.refresh_due_at),
        relative: formatRelativeTime(analysis.refresh_due_at),
      })
    : t("system:storageAnalysisNextRefreshUnknown");
  const disclosure = [
    t("system:storageAnalysisDuration", {
      duration: formatScanDuration(t, analysis.duration_ms),
    }),
    t("system:storageAnalysisCacheLifetime", {
      duration: formatScanDuration(t, analysis.cache_ttl_seconds * 1_000),
    }),
    nextRefresh,
    t("system:storageAnalysisTimingHelp"),
  ].join(" ");
  return (
    <TooltipProvider>
      <StorageSettingHelp
        label={t("system:storageAnalysisTimingTitle")}
        testId="storage-analysis-timing-help"
      >
        {disclosure}
      </StorageSettingHelp>
    </TooltipProvider>
  );
}

function EmptyStorageOverview({
  isInitialLoading,
  error,
}: {
  isInitialLoading: boolean;
  error?: string | null;
}) {
  const { t } = useTranslation();
  return (
    <Card data-testid="storage-overview-card">
      <CardContent className="flex items-center gap-2 py-8 text-sm text-muted-foreground">
        {isInitialLoading && <Spinner className="size-4" data-testid="storage-overview-spinner" />}
        <span>
          {isInitialLoading
            ? t("system:storageLoadingData")
            : t("system:storageSectionUnavailable")}
        </span>
        {error && <span className="break-words text-destructive">{error}</span>}
      </CardContent>
    </Card>
  );
}

function AnalysisStatusTime({
  overview,
  analyzedAt,
}: {
  overview: StorageOverviewResponse;
  analyzedAt: string | null;
}) {
  const { t } = useTranslation();
  if (analyzedAt && overview.analyzed_at) {
    return (
      <time
        className="text-xs text-muted-foreground"
        dateTime={overview.analyzed_at}
        title={analyzedAt}
        aria-label={t("system:storageLastAnalyzed", { time: analyzedAt })}
      >
        {t("system:storageLastAnalyzed", { time: formatRelative(overview.analyzed_at) })}
      </time>
    );
  }
  return (
    <p className="text-xs text-muted-foreground" data-testid="storage-analysis-status">
      {overview.analysis.state === "failed"
        ? t("system:storageAnalysisFailed")
        : t("system:storageAnalysisRunning")}
    </p>
  );
}

function AnalysisTotal({
  overview,
  total,
}: {
  overview: StorageOverviewResponse;
  total: ReturnType<typeof storageAnalysisTotal>;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-2 text-xs" data-testid="storage-analysis-total">
      <span className="font-medium">
        {overview.summary === null
          ? t("system:storageTotalCountedSoFar", { size: formatGigabytes(total.bytes) })
          : t("system:storageTotalCounted", { size: formatGigabytes(total.bytes) })}
      </span>
      {total.partial && (
        <Badge variant="outline" data-testid="storage-analysis-total-partial">
          {t("system:storageTotalPartial")}
        </Badge>
      )}
    </div>
  );
}

function StorageOverviewHeader({
  overview,
  displaySummary,
  loading,
  error,
  total,
}: {
  overview: StorageOverviewResponse;
  displaySummary: StorageSummaryPartial;
  loading?: boolean;
  error?: string | null;
  total: ReturnType<typeof storageAnalysisTotal>;
}) {
  const { t } = useTranslation();
  const analysisRunning = overview.analysis.state === "scanning";
  const isAnalysisFailed = overview.analysis.state === "failed";
  const isLoading = (loading ?? false) || analysisRunning;
  const analyzedAt = overview.analyzed_at ? formatDateTime(overview.analyzed_at) : null;
  const overviewError = error ?? overview.analysis.error;
  return (
    <CardHeader>
      <CardTitle className="flex items-center gap-2 text-base" data-testid="storage-analysis-title">
        <IconChartPie className="size-4" /> {t("system:storageAnalysisTitle")}
        {isLoading && <Spinner className="size-4" data-testid="storage-overview-spinner" />}
        {isAnalysisFailed && <Badge variant="outline">{t("system:storageAnalysisFailed")}</Badge>}
        {displaySummary.docker?.available === false && (
          <Badge variant="outline">{t("system:storageDockerUnavailableBadge")}</Badge>
        )}
      </CardTitle>
      <CardDescription>{t("system:storageAnalysisDescription")}</CardDescription>
      {displaySummary.docker?.available === false && (
        <p className="text-xs text-muted-foreground" data-testid="storage-docker-unavailable">
          {t("system:storageDockerUnavailable")}
        </p>
      )}
      <p className="text-xs text-muted-foreground" data-testid="storage-analysis-scope">
        {t("system:storageAnalysisScope")}
      </p>
      <p className="text-xs text-muted-foreground" data-testid="storage-analysis-bars-description">
        {t("system:storageAnalysisBarsDescription")}
      </p>
      <div className="flex flex-wrap items-center gap-1">
        <AnalysisStatusTime overview={overview} analyzedAt={analyzedAt} />
        <AnalysisTimingDisclosure overview={overview} />
      </div>
      <AnalysisTotal overview={overview} total={total} />
      {overviewError && (
        <p className="break-words text-xs text-destructive" data-testid="storage-overview-error">
          {t("system:storageSectionUnavailable")}: {overviewError}
        </p>
      )}
    </CardHeader>
  );
}

function StorageOverviewResources({
  resources,
  focusTemporaryEntries,
  focusTemporaryCleanup,
  cleanupDisabledReason,
  temporaryArtifactsCleanupDisabledReason,
  latestGoCacheRun,
  onRunGoCache,
  onRunTemporaryArtifacts,
  onReviewTemporaryArtifacts,
}: {
  resources: StorageResource[];
  focusTemporaryEntries?: number;
  focusTemporaryCleanup?: number;
  cleanupDisabledReason?: string;
  temporaryArtifactsCleanupDisabledReason?: string;
  latestGoCacheRun?: StorageMaintenanceRun;
  onRunGoCache: () => void;
  onRunTemporaryArtifacts: () => void;
  onReviewTemporaryArtifacts: () => void;
}) {
  const {
    resourcesRef,
    expandedResources,
    setExpandedResources,
    rememberFocusedTarget,
    forgetFocusedTargetOutsideResources,
  } = useStorageOverviewFocus({ resources, focusTemporaryEntries, focusTemporaryCleanup });

  return (
    <CardContent
      ref={resourcesRef}
      className="min-w-0"
      onFocusCapture={rememberFocusedTarget}
      onBlurCapture={forgetFocusedTargetOutsideResources}
    >
      <Accordion
        type="multiple"
        className="min-w-0"
        value={expandedResources}
        onValueChange={setExpandedResources}
      >
        {resources.map((resource) => (
          <ResourceRow
            key={resource.id}
            resource={resource}
            goCacheCleanupDisabledReason={cleanupDisabledReason}
            latestGoCacheRun={latestGoCacheRun}
            onRunGoCache={onRunGoCache}
            temporaryArtifactsCleanupDisabledReason={temporaryArtifactsCleanupDisabledReason}
            onRunTemporaryArtifacts={onRunTemporaryArtifacts}
            onReviewTemporaryArtifacts={onReviewTemporaryArtifacts}
          />
        ))}
      </Accordion>
    </CardContent>
  );
}

export function StorageOverviewCard({
  overview,
  settings,
  loading,
  error,
  disabledReason,
  latestGoCacheRun,
  onRunGoCache,
  onRunTemporaryArtifacts = () => {},
  focusTemporaryEntries,
  focusTemporaryCleanup,
  onReviewTemporaryArtifacts = () => {},
}: Props) {
  const { t } = useTranslation();
  if (!overview) {
    return <EmptyStorageOverview isInitialLoading={loading ?? true} error={error} />;
  }
  const displaySummary: StorageSummaryPartial =
    overview.summary ?? overview.analysis.partial_summary ?? {};
  const cleanupDisabledReason = goCacheDisabledReason(t, overview, disabledReason, settings);
  const temporaryArtifactsCleanupDisabledReason = temporaryArtifactsDisabledReason(
    t,
    overview,
    disabledReason,
  );
  const total = storageAnalysisTotal(displaySummary);
  return (
    <Card className="min-w-0" data-testid="storage-overview-card">
      <StorageOverviewHeader
        overview={overview}
        displaySummary={displaySummary}
        loading={loading}
        error={error}
        total={total}
      />
      <StorageOverviewResources
        resources={storageResources(t, overview)}
        focusTemporaryEntries={focusTemporaryEntries}
        focusTemporaryCleanup={focusTemporaryCleanup}
        cleanupDisabledReason={cleanupDisabledReason}
        temporaryArtifactsCleanupDisabledReason={temporaryArtifactsCleanupDisabledReason}
        latestGoCacheRun={latestGoCacheRun}
        onRunGoCache={onRunGoCache}
        onRunTemporaryArtifacts={onRunTemporaryArtifacts}
        onReviewTemporaryArtifacts={onReviewTemporaryArtifacts}
      />
    </Card>
  );
}
