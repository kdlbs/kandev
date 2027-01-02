"use client";

import { useEffect, useMemo, useRef, useState, type Dispatch, type SetStateAction } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import {
  SettingsSaveCancelledError,
  useSettingsSaveContributor,
} from "../../settings-save-provider";
import type { StorageMaintenanceSettings as Settings } from "@/lib/types/system";
import type { StorageSettingsConfirmations } from "@/lib/api/domains/system-api";
import { policyBlockedReason } from "./storage-gating";
import { validateStorageSettings, type StorageRuleSection } from "./storage-presets";
import type { StorageMaintenanceController } from "./storage-maintenance-controller";

export function serializeSettings(settings: Settings | null): string {
  return settings ? JSON.stringify(settings) : "loading";
}

function detectedDraftPath(
  current: Settings,
  previous: Settings,
  previousDetectedPath: string | undefined,
  detectedPath: string | undefined,
  savedSettings: Settings,
): string {
  const currentPathIsUnsubmittedDetection =
    previousDetectedPath !== undefined &&
    current.go_cache.adopted_path === previousDetectedPath &&
    previous.go_cache.adopted_path !== previousDetectedPath;
  if (!currentPathIsUnsubmittedDetection) return savedSettings.go_cache.adopted_path;
  if (detectedPath === previousDetectedPath) return current.go_cache.adopted_path;
  return detectedPath ?? savedSettings.go_cache.adopted_path;
}

function useServerDraftSync(
  setDraft: Dispatch<SetStateAction<Settings | null>>,
  savedSettings: Settings | null,
  detectedGoCachePath: string | undefined,
) {
  const previousServerSettings = useRef<Settings | null>(null);
  const previousDetectedGoCachePath = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (!savedSettings) return;
    const previous = previousServerSettings.current;
    const previousDetectedPath = previousDetectedGoCachePath.current;
    previousServerSettings.current = savedSettings;
    previousDetectedGoCachePath.current = detectedGoCachePath;
    setDraft((current) => {
      if (!current || !previous || serializeSettings(current) === serializeSettings(previous)) {
        return savedSettings;
      }
      const adoptedPath = detectedDraftPath(
        current,
        previous,
        previousDetectedPath,
        detectedGoCachePath,
        savedSettings,
      );
      return {
        ...current,
        go_cache: { ...current.go_cache, adopted_path: adoptedPath },
      };
    });
  }, [savedSettings, detectedGoCachePath, setDraft]);
}

function saveStatusMessage(
  t: TFunction,
  controller: StorageMaintenanceController,
): string | undefined {
  if (controller.pendingAction === "save" && controller.persistenceRetrying) {
    return t("system:storagePersistenceRetrying");
  }
  return controller.persistenceSaveFailed ? t("system:storagePersistenceFailed") : undefined;
}

export function useStoragePolicyDraft(controller: StorageMaintenanceController, isAdmin: boolean) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<Settings | null>(null);
  const [resetRevision, setResetRevision] = useState(0);
  const [revealIssue, setRevealIssue] = useState<{
    fieldId: string;
    sectionId: StorageRuleSection;
    nonce: number;
  } | null>(null);
  const nonce = useRef(0);
  const savedSettings = controller.policy?.settings ?? controller.overview?.settings ?? null;
  const capabilities = controller.policy?.capabilities ?? controller.overview?.capabilities ?? null;
  const detectedGoCachePath = capabilities?.detected_go_cache_path;
  const policyLoading = controller.loading?.policy ?? !savedSettings;
  useServerDraftSync(setDraft, savedSettings, detectedGoCachePath);

  const validationIssues = useMemo(() => (draft ? validateStorageSettings(draft) : []), [draft]);
  useEffect(() => {
    if (validationIssues.length === 0) setRevealIssue(null);
  }, [validationIssues.length]);

  const invalidReason = policyBlockedReason(t, controller.pendingAction, policyLoading, isAdmin);
  const dirty = Boolean(
    draft && savedSettings && serializeSettings(draft) !== serializeSettings(savedSettings),
  );
  const statusMessage = saveStatusMessage(t, controller);
  useSettingsSaveContributor({
    id: "system:storage-policy",
    revision: serializeSettings(draft),
    isDirty: dirty,
    canSave: !invalidReason,
    invalidReason,
    statusMessage,
    save: async () => {
      if (!draft || !savedSettings) return;
      const issues = validateStorageSettings(draft);
      if (issues.length > 0) {
        nonce.current += 1;
        const first = issues[0];
        setRevealIssue({
          fieldId: first.fieldId,
          sectionId: first.sectionId,
          nonce: nonce.current,
        });
        throw new SettingsSaveCancelledError();
      }
      const confirmations: StorageSettingsConfirmations = {};
      if (
        draft.docker.dedicated_daemon_acknowledged &&
        !savedSettings.docker.dedicated_daemon_acknowledged
      ) {
        confirmations.dedicatedDocker = "DEDICATED";
      }
      if (
        draft.go_cache.enabled &&
        detectedGoCachePath &&
        draft.go_cache.adopted_path === detectedGoCachePath &&
        savedSettings.go_cache.adopted_path !== detectedGoCachePath
      ) {
        confirmations.detectedGoCachePath = detectedGoCachePath;
      }
      await controller.save(
        draft,
        Object.keys(confirmations).length > 0 ? confirmations : undefined,
      );
    },
    discard: () => {
      if (savedSettings) {
        setDraft(savedSettings);
        setResetRevision((current) => current + 1);
      }
    },
  });

  return {
    draft,
    setDraft,
    savedSettings,
    capabilities,
    validationIssues,
    revealIssue,
    resetRevision,
    dirty,
  };
}
