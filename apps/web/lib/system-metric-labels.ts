import type { SystemMetricLabels } from "@/lib/types/system";

/** Matches the server's limit. */
export const METRIC_LABEL_MAX_LENGTH = 6;

/** Used until the user saves their own. An empty label shows only the ring. */
export const DEFAULT_METRIC_LABELS: SystemMetricLabels = { cpu: "C", memory: "M", disk: "D" };
