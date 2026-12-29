"use client";

import { useTranslation } from "react-i18next";
import type { SessionResourceFrame, SessionResourceProcess } from "@/lib/types/session-resources";
import { formatBytes } from "@/lib/utils/format-bytes";

const TOP_PROCESS_LIMIT = 5;

export function useResourceFormat() {
  const { t, i18n } = useTranslation();
  const missing = "-";
  return {
    cores: (value: number | null | undefined) =>
      value == null
        ? missing
        : t("task:sessionResourcesCores", {
            value: value.toLocaleString(i18n.language, { maximumFractionDigits: 2 }),
          }),
    bytes: formatBytes,
    rate: (value: number | null | undefined) =>
      value == null ? missing : t("task:sessionResourcesPerSecond", { size: formatBytes(value) }),
  };
}

function topProcesses(processes: SessionResourceProcess[]) {
  return [...processes]
    .sort(
      (a, b) =>
        (b.cpu_cores ?? 0) - (a.cpu_cores ?? 0) || (b.memory_bytes ?? 0) - (a.memory_bytes ?? 0),
    )
    .slice(0, TOP_PROCESS_LIMIT);
}

function ProcessList({ processes }: { processes: SessionResourceProcess[] }) {
  const { t } = useTranslation();
  const format = useResourceFormat();
  return (
    <div className="space-y-1">
      <p className="text-muted-foreground">{t("task:sessionResourcesTopCommands")}</p>
      <ul className="space-y-1">
        {topProcesses(processes).map((process) => (
          <li key={`${process.pid}-${process.birth}`} className="flex items-center gap-3">
            <span className="min-w-0 flex-1 truncate">
              <span className="font-mono">{process.name}</span>
              {process.overhead && (
                <span className="ml-1.5 text-muted-foreground">
                  {t("task:sessionResourcesAgentOverhead")}
                </span>
              )}
            </span>
            <span className="tabular-nums">{format.cores(process.cpu_cores)}</span>
            <span className="tabular-nums">{format.bytes(process.memory_bytes)}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

export function SessionResourceDetails({ frame }: { frame: SessionResourceFrame | undefined }) {
  const { t } = useTranslation();
  const format = useResourceFormat();
  if (!frame?.available) {
    return (
      <p className="text-xs text-muted-foreground">
        {frame ? t("task:sessionResourcesUnavailable") : t("task:sessionResourcesWaiting")}
      </p>
    );
  }
  const rows = [
    { label: t("task:sessionResourcesCpu"), value: format.cores(frame.totals.cpu_cores) },
    { label: t("task:sessionResourcesRam"), value: format.bytes(frame.totals.memory_bytes) },
    {
      label: t("task:sessionResourcesRead"),
      value: format.rate(frame.totals.read_bytes_per_second),
    },
    {
      label: t("task:sessionResourcesWrite"),
      value: format.rate(frame.totals.write_bytes_per_second),
    },
  ];
  return (
    <div className="space-y-3 text-xs" data-testid="session-resources-details">
      <dl className="grid grid-cols-[1fr_auto] gap-x-4 gap-y-1">
        {rows.map((row) => (
          <div key={row.label} className="contents">
            <dt className="text-muted-foreground">{row.label}</dt>
            <dd className="text-right tabular-nums">{row.value}</dd>
          </div>
        ))}
      </dl>
      {frame.processes?.length ? <ProcessList processes={frame.processes} /> : null}
      {frame.partial && (
        <p className="text-muted-foreground">{t("task:sessionResourcesPartial")}</p>
      )}
    </div>
  );
}
