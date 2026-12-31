"use client";

import { IconAlertTriangle } from "@tabler/icons-react";
import { Alert, AlertDescription, AlertTitle } from "@kandev/ui/alert";
import { useTranslation } from "react-i18next";
import type { DashboardData } from "@/lib/state/slices/office/types";

export function RoutingMigrationWarnings({ dashboard }: { dashboard: DashboardData | null }) {
  const { t } = useTranslation();
  const warnings = dashboard?.routing_migration_warnings ?? [];
  if (warnings.length === 0) return null;
  return (
    <Alert
      data-testid="office-routing-migration-warnings"
      className="border-amber-500/40 bg-amber-500/10 dark:border-amber-400/30 dark:bg-amber-400/10"
    >
      <IconAlertTriangle className="h-4 w-4 text-amber-600 dark:text-amber-400" />
      <AlertTitle>{t("office:routingMigrationWarningsTitle")}</AlertTitle>
      <AlertDescription className="space-y-2 text-sm">
        <p>{t("office:routingMigrationWarningsDescription")}</p>
        <ul className="list-disc space-y-1 pl-4">
          {warnings.map((warning, index) => {
            const agent = warning.agent_name || warning.agent_id;
            const metadata = [
              agent ? t("office:routingMigrationWarningAgent", { agent }) : null,
              warning.provider_id
                ? t("office:routingMigrationWarningProvider", { provider: warning.provider_id })
                : null,
              warning.tier ? t("office:routingMigrationWarningTier", { tier: warning.tier }) : null,
            ].filter((part): part is string => part !== null);
            return (
              <li key={`${warning.code}-${warning.agent_id ?? ""}-${warning.tier ?? ""}-${index}`}>
                <span>{warning.message}</span>
                {metadata.length > 0 && (
                  <span className="block text-xs text-muted-foreground">
                    {metadata.join(" · ")}
                  </span>
                )}
              </li>
            );
          })}
        </ul>
      </AlertDescription>
    </Alert>
  );
}
