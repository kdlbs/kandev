import {
  IconActivity,
  IconCpu,
  IconDatabase,
  IconDisc,
  IconFlame,
  IconGauge,
} from "@tabler/icons-react";
import { cn } from "@/lib/utils";

const ICONS: Record<string, typeof IconActivity> = {
  cpu_percent: IconCpu,
  memory_percent: IconDatabase,
  disk_percent: IconDisc,
  cpu_temp: IconFlame,
  io_load: IconGauge,
};

export function MetricIcon({ id, className }: { id: string; className: string }) {
  const Icon = ICONS[id] ?? IconActivity;
  return <Icon className={cn("shrink-0 opacity-80", className)} stroke={1.6} />;
}
