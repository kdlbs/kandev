"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { CardContent } from "@kandev/ui/card";
import { Button } from "@kandev/ui/button";
import { Spinner } from "@kandev/ui/spinner";
import { IconBolt, IconRefresh, IconTrash } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import type { DatabaseStatsQueryResult } from "@/hooks/domains/system/use-database-stats";
import { optimizeDatabase, vacuumDatabase } from "@/lib/api/domains/system-api";
import { useActionFeedback, type ActionFeedbackState } from "@/hooks/use-action-feedback";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import { SYSTEM_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/system";
import { ActionButtonContent } from "./action-button-content";
import { JobProgressIndicator } from "./job-progress-indicator";
import { FactoryResetDialog } from "./factory-reset-dialog";

const ACTION_CLASS = settingsActionClassName("cursor-pointer");

function formatDriver(driver: string): string {
  if (driver === "postgres") return "PostgreSQL";
  if (driver === "sqlite") return "SQLite";
  return driver;
}

function MaintenanceRow({
  testid,
  label,
  description,
  button,
}: {
  testid: string;
  label: string;
  description: string;
  button: React.ReactNode;
}) {
  return (
    <div
      className="flex flex-col gap-3 rounded-md border p-3 sm:flex-row sm:items-start sm:justify-between"
      data-testid={testid}
    >
      <div className="min-w-0 flex-1">
        <p className="text-sm font-medium">{label}</p>
        <p className="mt-1 text-xs text-muted-foreground">{description}</p>
      </div>
      <div className="shrink-0 self-start sm:self-auto">{button}</div>
    </div>
  );
}

type MaintenanceActionsProps = {
  vacuumState: ActionFeedbackState;
  optimizeState: ActionFeedbackState;
  onVacuum: () => void;
  onOptimize: () => void;
  onResetOpen: () => void;
};

function MaintenanceActions({
  vacuumState,
  optimizeState,
  onVacuum,
  onOptimize,
  onResetOpen,
}: MaintenanceActionsProps) {
  const { t } = useTranslation();
  const vacuumHelp = t("system:databaseVacuumHelp");
  const optimizeHelp = t("system:databaseOptimizeHelp");
  const factoryResetHelp = t("system:databaseFactoryResetHelp");
  return (
    <div className="space-y-3">
      <MaintenanceRow
        testid="system-vacuum-row"
        label={t("system:databaseVacuum")}
        description={vacuumHelp}
        button={
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                disabled={vacuumState === "pending"}
                onClick={onVacuum}
                className={settingsActionClassName("min-w-[7.5rem] cursor-pointer justify-center")}
                data-testid="system-vacuum-button"
                data-state={vacuumState}
              >
                <ActionButtonContent
                  state={vacuumState}
                  idleIcon={<IconBolt className="mr-1 h-3.5 w-3.5" />}
                  idleLabel={t("system:databaseRunVacuum")}
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent>{vacuumHelp}</TooltipContent>
          </Tooltip>
        }
      />
      <MaintenanceRow
        testid="system-optimize-row"
        label={t("system:databaseOptimize")}
        description={optimizeHelp}
        button={
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="outline"
                size="sm"
                disabled={optimizeState === "pending"}
                onClick={onOptimize}
                className={settingsActionClassName("min-w-[7.5rem] cursor-pointer justify-center")}
                data-testid="system-optimize-button"
                data-state={optimizeState}
              >
                <ActionButtonContent
                  state={optimizeState}
                  idleIcon={<IconRefresh className="mr-1 h-3.5 w-3.5" />}
                  idleLabel={t("system:databaseRunOptimize")}
                />
              </Button>
            </TooltipTrigger>
            <TooltipContent>{optimizeHelp}</TooltipContent>
          </Tooltip>
        }
      />
      <div className="space-y-2 border-t pt-3">
        <p className="text-sm font-medium text-destructive">
          {t("system:databaseCleanup.dangerArea")}
        </p>
        <MaintenanceRow
          testid="system-factory-reset-row"
          label={t("system:databaseFactoryReset")}
          description={t("system:databaseCleanup.dangerAreaHelp")}
          button={
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="destructive"
                  size="sm"
                  onClick={onResetOpen}
                  className={ACTION_CLASS}
                  data-testid="system-factory-reset-button"
                >
                  <IconTrash className="mr-1 h-3.5 w-3.5" /> {t("system:databaseFactoryReset")}
                </Button>
              </TooltipTrigger>
              <TooltipContent>{factoryResetHelp}</TooltipContent>
            </Tooltip>
          }
        />
      </div>
    </div>
  );
}

function MaintenanceNotices(props: { stats: DatabaseStatsQueryResult; isAdmin: boolean }) {
  const { t } = useTranslation();
  const { database, isLoading, error } = props.stats;
  const driver = database ? database.driver || "sqlite" : null;
  const missing = props.isAdmin && driver === null && !isLoading;
  const unsupported = props.isAdmin && driver !== null && driver !== "sqlite";
  return (
    <>
      {error && (
        <p className="text-xs text-red-500" data-testid="system-database-error">
          {error}
        </p>
      )}
      {!database && isLoading && (
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Spinner className="size-4" /> {t("system:databaseLoading")}
        </div>
      )}
      {!props.isAdmin && (
        <p className="text-xs text-muted-foreground" data-testid="database-maintenance-admin-only">
          {t("system:databaseCleanup.adminOnlyMaintenance")}
        </p>
      )}
      {missing && (
        <p
          className="text-xs text-muted-foreground"
          data-testid="system-database-maintenance-unavailable"
        >
          {t("system:databaseMaintenanceUnavailable", {
            driver: t("system:databaseCleanup.unknown"),
          })}
        </p>
      )}
      {unsupported && driver && (
        <p
          className="text-xs text-muted-foreground"
          data-testid="system-database-maintenance-unavailable"
        >
          {t("system:databaseMaintenanceUnavailable", { driver: formatDriver(driver) })}
        </p>
      )}
    </>
  );
}

function MaintenanceBody(props: {
  stats: DatabaseStatsQueryResult;
  isAdmin: boolean;
  resetOpen: boolean;
  setResetOpen: (open: boolean) => void;
  vacuumState: ActionFeedbackState;
  optimizeState: ActionFeedbackState;
  onVacuum: () => void;
  onOptimize: () => void;
  onResetOpen: () => void;
}) {
  const database = props.stats.database;
  const driver = database ? database.driver || "sqlite" : null;
  const showActions = props.isAdmin && driver === "sqlite";
  return (
    <CardContent className="space-y-4">
      <MaintenanceNotices stats={props.stats} isAdmin={props.isAdmin} />
      {showActions && (
        <MaintenanceActions
          vacuumState={props.vacuumState}
          optimizeState={props.optimizeState}
          onVacuum={props.onVacuum}
          onOptimize={props.onOptimize}
          onResetOpen={props.onResetOpen}
        />
      )}
      <div className="flex flex-col gap-1">
        <JobProgressIndicator kind="vacuum" />
        <JobProgressIndicator kind="optimize" />
        <JobProgressIndicator kind="factory-reset" />
      </div>
      {props.isAdmin && (
        <FactoryResetDialog open={props.resetOpen} onOpenChange={props.setResetOpen} />
      )}
    </CardContent>
  );
}

export function DatabaseStatsCard({
  stats,
  isAdmin = true,
}: {
  stats: DatabaseStatsQueryResult;
  isAdmin?: boolean;
}) {
  const { t } = useTranslation();
  const { reload } = stats;
  const vacuum = useActionFeedback();
  const optimize = useActionFeedback();
  const [resetOpen, setResetOpen] = useState(false);
  const onVacuum = () =>
    void vacuum.run(async () => {
      await vacuumDatabase();
      await reload();
    });
  const onOptimize = () => void optimize.run(async () => void (await optimizeDatabase()));
  return (
    <SettingsCard
      data-testid="system-database-card"
      discoveryTargetId={SYSTEM_SETTINGS_TARGETS.database}
      className="min-w-0"
    >
      <SettingsCardHeader
        title={t("system:databaseCleanup.maintenanceTitle")}
        description={t("system:databaseCleanup.maintenanceDescription")}
      />
      <MaintenanceBody
        stats={stats}
        isAdmin={isAdmin}
        resetOpen={resetOpen}
        setResetOpen={setResetOpen}
        vacuumState={vacuum.state}
        optimizeState={optimize.state}
        onVacuum={onVacuum}
        onOptimize={onOptimize}
        onResetOpen={() => setResetOpen(true)}
      />
    </SettingsCard>
  );
}
