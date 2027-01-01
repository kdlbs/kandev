import type { TFunction } from "i18next";
import type {
  StorageCapabilities,
  StorageMaintenanceSettings,
  StorageOverviewResponse,
  StorageSummary,
} from "@/lib/types/system";
import { storageGoCacheTargetBytes } from "./storage-presets";

export type StorageReviewOutcome =
  | "succeeded"
  | "failed"
  | "cancelled"
  | "skipped_busy"
  | "incomplete"
  | "partial"
  | "unavailable"
  | null;

export type StorageReviewEstimate =
  | { status: "measured"; bytes: number }
  | { status: "not_measured" }
  | { status: "no_estimate" };

export interface StorageReviewOption {
  id: string;
  label: string;
  description: string;
  estimate: StorageReviewEstimate;
  unavailableReason?: string;
  note?: string;
  withinLimit?: { eligibleBytes: number; triggerBytes: number };
}

function freshSummary(overview: StorageOverviewResponse | null): StorageSummary | null {
  if (!overview) return null;
  const summary = overview.summary;
  if (!summary) return null;
  if (overview.analysis.state !== "ready") return null;
  if (overview.analysis.stale === true || overview.analysis.error) return null;
  return summary;
}

function optionalNumber(value: number | null | undefined): number | null {
  return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : null;
}

function estimate(value: number | null, hasFreshSummary: boolean): StorageReviewEstimate {
  if (value !== null) return { status: "measured", bytes: value };
  return hasFreshSummary ? { status: "no_estimate" } : { status: "not_measured" };
}

function unavailableUnless(t: TFunction, enabled: boolean, key: string): string | undefined {
  return enabled ? undefined : t(key);
}

function finiteGoCacheEligibility(fresh: StorageSummary | null): number | null {
  const goSummary = fresh?.go_cache;
  const eligible = goSummary?.cleanup_eligible_size_bytes ?? goSummary?.size_bytes ?? null;
  return typeof eligible === "number" && Number.isFinite(eligible) && eligible >= 0
    ? eligible
    : null;
}

function validGoCacheTrigger(settings: StorageMaintenanceSettings): number | null {
  const trigger = settings.go_cache.max_bytes;
  return Number.isFinite(trigger) && trigger > 0 ? trigger : null;
}

function goCacheReviewState(
  fresh: StorageSummary | null,
  settings: StorageMaintenanceSettings,
  t: TFunction,
): {
  estimate: StorageReviewEstimate;
  unavailableReason?: string;
  withinLimit?: { eligibleBytes: number; triggerBytes: number };
} {
  const goSummary = fresh?.go_cache;
  const goEligible = finiteGoCacheEligibility(fresh);
  const triggerBytes = validGoCacheTrigger(settings);
  if (goSummary?.owned === false) {
    return {
      estimate: { status: "no_estimate" },
      unavailableReason: t("system:storageGoCacheNotOwned"),
    };
  }
  if (fresh && goEligible !== null && triggerBytes !== null && goEligible <= triggerBytes) {
    return {
      estimate: { status: "measured", bytes: 0 },
      unavailableReason: t("system:storageGoCacheWithinLimit"),
      withinLimit: { eligibleBytes: goEligible, triggerBytes },
    };
  }
  if (fresh && goEligible !== null && triggerBytes !== null) {
    return {
      estimate: {
        status: "measured",
        bytes: Math.max(0, goEligible - storageGoCacheTargetBytes(triggerBytes)),
      },
    };
  }
  if (goSummary) return { estimate: { status: "not_measured" } };
  return { estimate: estimate(null, fresh !== null) };
}

function dockerUnavailableReason(
  t: TFunction,
  capabilities: StorageCapabilities,
  settings: StorageMaintenanceSettings,
  kind: "build" | "images",
): string | undefined {
  if (!capabilities.docker_available) return t("system:storageDockerUnavailable");
  if (!settings.docker.dedicated_daemon_acknowledged) {
    return t("system:storageAcknowledgeDedicatedFirst");
  }
  if (kind === "build" && !settings.docker.build_cache_enabled) {
    return t("system:storageReviewEnableDockerBuildCache");
  }
  if (kind === "images" && !settings.docker.unused_images_enabled) {
    return t("system:storageReviewEnableDockerImages");
  }
  return undefined;
}

export function buildStorageReviewOptions({
  overview,
  settings,
  capabilities,
  t,
}: {
  overview: StorageOverviewResponse | null;
  settings: StorageMaintenanceSettings;
  capabilities: StorageCapabilities;
  t: TFunction;
}): StorageReviewOption[] {
  const fresh = freshSummary(overview);
  const go = goCacheReviewState(fresh, settings, t);
  return [
    {
      id: "go_cache",
      label: t("system:storageGoBuildCache"),
      description: t("system:storageReviewGoDescription"),
      estimate: go.estimate,
      unavailableReason: go.unavailableReason,
      withinLimit: go.withinLimit,
    },
    {
      id: "workspaces",
      label: t("system:storageTaskWorkspaces"),
      description: t("system:storageReviewWorkspacesDescription"),
      estimate: estimate(optionalNumber(fresh?.workspaces?.candidate_bytes), fresh !== null),
      unavailableReason: unavailableUnless(
        t,
        settings.workspaces.enabled,
        "system:storageReviewEnableWorkspaceCleanup",
      ),
    },
    {
      id: "workspace_dependencies",
      label: t("system:storageWorkspaceDependencies"),
      description: t("system:storageReviewDependenciesDescription"),
      estimate: { status: "no_estimate" },
      unavailableReason: unavailableUnless(
        t,
        settings.workspaces.enabled && settings.workspaces.dependency_cleanup_enabled,
        "system:storageReviewEnableWorkspaceDependencies",
      ),
    },
    {
      id: "docker_build_cache",
      label: t("system:storageDockerBuildCache"),
      description: t("system:storageReviewDockerBuildDescription"),
      estimate: { status: "no_estimate" },
      unavailableReason: dockerUnavailableReason(t, capabilities, settings, "build"),
    },
    {
      id: "docker_unused_images",
      label: t("system:storageUnusedDockerImages"),
      description: t("system:storageReviewDockerImagesDescription"),
      estimate: estimate(optionalNumber(fresh?.docker?.unused_image_bytes), fresh !== null),
      unavailableReason: dockerUnavailableReason(t, capabilities, settings, "images"),
    },
    {
      id: "kandev_containers",
      label: t("system:storageKandevContainers"),
      description: t("system:storageReviewContainersDescription"),
      estimate: estimate(optionalNumber(fresh?.docker?.managed_container_bytes), fresh !== null),
      unavailableReason: unavailableUnless(
        t,
        settings.kandev_containers.enabled,
        "system:storageReviewEnableContainers",
      ),
    },
    {
      id: "temporary_artifacts",
      label: t("system:storageTemporaryFiles"),
      description: t("system:storageReviewTemporaryDescription"),
      estimate: estimate(optionalNumber(fresh?.temporary_artifacts?.stale_bytes), fresh !== null),
      unavailableReason: unavailableUnless(
        t,
        capabilities.temporary_artifacts_available,
        "system:storageTemporaryArtifactsUnavailable",
      ),
    },
    {
      id: "archived_managed_branches",
      label: t("system:storageArchivedManagedBranches"),
      description: t("system:storageReviewArchivedBranchesDescription"),
      estimate: { status: "no_estimate" },
    },
    {
      id: "quarantine",
      label: t("system:storageQuarantine"),
      description: t("system:storageReviewQuarantineDescription"),
      estimate: { status: "no_estimate" },
      unavailableReason: t("system:storageReviewQuarantineConfirmation"),
    },
  ];
}
