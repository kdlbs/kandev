import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconDatabase } from "@tabler/icons-react";
import { Progress } from "@kandev/ui/progress";
import { useMaintenanceText } from "@/hooks/domains/system/use-maintenance-text";
import Link from "@/components/routing/app-link";
import {
  MAINTENANCE_DATABASE_SECTION_HREF,
  maintenanceOperationCopy,
} from "@/lib/system/maintenance-operation-copy";
import type { MaintenanceOperation } from "@/lib/types/system";
import { AppNoticeBar } from "./app-notice-bar";

type MaintenanceProgressNoticeProps = {
  operation: MaintenanceOperation;
  toggle?: ReactNode;
  onClose: () => void;
};

/** A long database maintenance run that Kandev does in the background. */
export function MaintenanceProgressNotice({
  operation,
  toggle,
  onClose,
}: MaintenanceProgressNoticeProps) {
  const { t } = useTranslation();
  const copy = maintenanceOperationCopy(operation.kind);
  const paused = operation.state === "waiting";
  return (
    <AppNoticeBar
      tone="neutral"
      icon={IconDatabase}
      title={t(copy.noticeTitle)}
      body={t(paused ? "system:maintenance.state.paused" : "system:maintenance.cpuNotice")}
      detail={
        operation.percent === null ? null : (
          <ProgressMeter operation={operation} percent={operation.percent} />
        )
      }
      onClose={onClose}
      closeLabel={t("system:close")}
      testId={`maintenance-progress-notice-${operation.kind}`}
    >
      <DatabaseSectionLink label={t("system:maintenance.viewProgress")} />
      {toggle}
    </AppNoticeBar>
  );
}

function ProgressMeter({
  operation,
  percent,
}: {
  operation: MaintenanceOperation;
  percent: number;
}) {
  const text = useMaintenanceText();
  return (
    <>
      <Progress value={percent} className="h-1 w-[140px] max-md:flex-1" />
      <span className="whitespace-nowrap tabular-nums">
        {text.percentAndTime(percent, operation.estimated_seconds_remaining)}
      </span>
    </>
  );
}

/** Opens the database section of Data & Logs. It starts nothing. */
export function DatabaseSectionLink({ label }: { label: string }) {
  return (
    <Link href={MAINTENANCE_DATABASE_SECTION_HREF} className="inline-flex items-center max-md:h-11">
      <span className="inline-flex h-7 items-center whitespace-nowrap rounded-md border border-border bg-background px-2.5 text-[13px] font-medium text-foreground">
        {label}
      </span>
    </Link>
  );
}
