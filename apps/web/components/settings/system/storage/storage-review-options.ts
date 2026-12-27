import type { TFunction } from "i18next";
import type {
  StorageCapabilities,
  StorageMaintenanceSettings,
  StorageOverviewResponse,
  StorageSummary,
} from "@/lib/types/system";
import { storageGoCacheTargetBytes } from "./storage-presets";

export type StorageReviewOutcome = "partial" | "failed" | null;

export interface StorageReviewOption {
  id: string;
  label: string;
  description: string;
  estimateBytes: number | null;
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
  return typeof value === "number" ? value : null;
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
  estimateBytes: number | null;
  unavailableReason?: string;
  withinLimit?: { eligibleBytes: number; triggerBytes: number };
} {
  const goSummary = fresh?.go_cache;
  const goEligible = finiteGoCacheEligibility(fresh);
  const triggerBytes = validGoCacheTrigger(settings);
  if (goSummary?.owned === false) {
    return { estimateBytes: null, unavailableReason: t("system:storageGoCacheNotOwned") };
  }
  if (fresh && goEligible !== null && triggerBytes !== null && goEligible <= triggerBytes) {
    return {
      estimateBytes: null,
      unavailableReason: t("system:storageGoCacheWithinLimit"),
      withinLimit: { eligibleBytes: goEligible, triggerBytes },
    };
  }
  if (fresh && goEligible !== null && triggerBytes !== null) {
    return {
      estimateBytes: Math.max(0, goEligible - storageGoCacheTargetBytes(triggerBytes)),
    };
  }
  return { estimateBytes: null };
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
      estimateBytes: go.estimateBytes,
      unavailableReason: go.unavailableReason,
      withinLimit: go.withinLimit,
    },
    {
      id: "workspaces",
      label: t("system:storageTaskWorkspaces"),
      description: t("system:storageReviewWorkspacesDescription"),
      estimateBytes: optionalNumber(fresh?.workspaces?.candidate_bytes),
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
      estimateBytes: null,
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
      estimateBytes: null,
      unavailableReason: dockerUnavailableReason(t, capabilities, settings, "build"),
    },
    {
      id: "docker_unused_images",
      label: t("system:storageUnusedDockerImages"),
      description: t("system:storageReviewDockerImagesDescription"),
      estimateBytes: optionalNumber(fresh?.docker?.unused_image_bytes),
      unavailableReason: dockerUnavailableReason(t, capabilities, settings, "images"),
    },
    {
      id: "kandev_containers",
      label: t("system:storageKandevContainers"),
      description: t("system:storageReviewContainersDescription"),
      estimateBytes: optionalNumber(fresh?.docker?.managed_container_bytes),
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
      estimateBytes: optionalNumber(fresh?.temporary_artifacts?.stale_bytes),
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
      estimateBytes: null,
    },
    {
      id: "quarantine",
      label: t("system:storageQuarantine"),
      description: t("system:storageReviewQuarantineDescription"),
      estimateBytes: null,
      unavailableReason: t("system:storageReviewQuarantineConfirmation"),
    },
  ];
}
