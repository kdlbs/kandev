"use client";

import { Button } from "@kandev/ui/button";
import { Card, CardContent } from "@kandev/ui/card";
import Link from "@/components/routing/app-link";
import { useTranslation } from "react-i18next";
import type { TokenUsageResponse } from "@/lib/types/http";
import { StatsSection, StatsTotals } from "./stats-section";

const PULSE = "animate-pulse rounded bg-muted";

export function TokenUsageLoading() {
  return (
    <div className="space-y-4" data-testid="token-usage-loading" aria-busy="true">
      <StatsTotals className="md:grid-cols-4" testId="token-usage-totals-loading">
        {["one", "two", "three", "four"].map((key) => (
          <div key={key} className="space-y-2 md:bg-card md:px-4 md:py-3">
            <div className={`h-3 w-20 ${PULSE}`} />
            <div className={`h-6 w-24 ${PULSE}`} />
          </div>
        ))}
      </StatsTotals>
      <TokenUsageChartLoading />
    </div>
  );
}

export function TokenUsageChartLoading() {
  return (
    <StatsSection testId="token-usage-chart-loading">
      <div className={`h-60 ${PULSE}`} aria-busy="true" />
    </StatsSection>
  );
}

export function TokenUsageError({ message, onRetry }: { message: string; onRetry: () => void }) {
  const { t } = useTranslation();
  return (
    <Card className="rounded-sm" data-testid="token-usage-error">
      <CardContent className="flex flex-col items-start gap-3 p-6">
        <div>
          <h2 className="text-sm font-medium">{t("stats:failedToLoadTokenUsage")}</h2>
          <p className="mt-1 text-sm text-muted-foreground">{message}</p>
        </div>
        <Button type="button" variant="outline" className="cursor-pointer" onClick={onRetry}>
          {t("stats:retry")}
        </Button>
      </CardContent>
    </Card>
  );
}

export function TokenUsageEmpty({
  hasHistory,
  onAllTime,
  pluginSettingsHref = "/settings/plugins",
}: {
  hasHistory: boolean;
  onAllTime: () => void;
  pluginSettingsHref?: string;
}) {
  const { t } = useTranslation();
  return (
    <Card
      className="rounded-sm"
      data-testid={hasHistory ? "token-usage-empty-range" : "token-usage-empty-history"}
    >
      <CardContent className="flex flex-col items-start gap-3 p-6">
        <div>
          <h2 className="text-sm font-medium">
            {hasHistory ? t("stats:noTokenUsageInRange") : t("stats:noTokenUsageYet")}
          </h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {hasHistory ? t("stats:tryAllTimeRange") : t("stats:tokenUsageSetupHint")}
          </p>
        </div>
        {hasHistory ? (
          <Button type="button" variant="outline" className="cursor-pointer" onClick={onAllTime}>
            {t("stats:rangeAllTime")}
          </Button>
        ) : (
          <Button asChild variant="outline" className="cursor-pointer">
            <Link href={pluginSettingsHref}>{t("stats:openPluginSettings")}</Link>
          </Button>
        )}
      </CardContent>
    </Card>
  );
}

export function TokenUsagePreparing({
  onRetry,
  refreshing,
}: {
  onRetry: () => void;
  refreshing?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <Card className="rounded-sm">
      <CardContent
        data-testid="token-usage-preparing"
        className="flex flex-wrap items-center gap-3 p-6"
        role="status"
        aria-live="polite"
      >
        <p>{t("stats:preparingUsageHistory")}</p>
        <HistoryStatusRetry onRetry={onRetry} refreshing={refreshing} />
      </CardContent>
    </Card>
  );
}

function HistoryStatusRetry({
  onRetry,
  refreshing,
}: {
  onRetry: () => void;
  refreshing?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="outline"
      className="cursor-pointer"
      onClick={onRetry}
      disabled={refreshing}
    >
      {t("stats:retryHistoryStatus")}
    </Button>
  );
}

export function TokenUsageProjectionNotice({
  response,
  refreshing,
  onRetry,
}: {
  response: TokenUsageResponse;
  refreshing?: boolean;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  const pending =
    refreshing || response.projection_pending || response.projection_status === "preparing";
  if (!pending && response.projection_status !== "stale") return null;
  return (
    <div
      data-testid="token-usage-projection-notice"
      role="status"
      aria-live="polite"
      className="flex flex-wrap items-center gap-3 rounded-sm border p-3 text-sm"
    >
      <span>{t(pending ? "stats:updatingUsageHistory" : "stats:usageHistoryStale")}</span>
      <HistoryStatusRetry onRetry={onRetry} refreshing={refreshing} />
    </div>
  );
}
