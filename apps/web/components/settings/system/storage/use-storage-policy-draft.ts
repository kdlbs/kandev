"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  SettingsSaveCancelledError,
  useSettingsSaveContributor,
} from "../../settings-save-provider";
import type { StorageMaintenanceSettings as Settings } from "@/lib/types/system";
import { policyBlockedReason } from "./storage-gating";
import { validateStorageSettings, type StorageRuleSection } from "./storage-presets";
import type { StorageMaintenanceController } from "./storage-maintenance-controller";

export function serializeSettings(settings: Settings | null): string {
  return settings ? JSON.stringify(settings) : "loading";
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
  const previousServerSettings = useRef<Settings | null>(null);
  const savedSettings = controller.policy?.settings ?? controller.overview?.settings ?? null;
  const capabilities = controller.policy?.capabilities ?? controller.overview?.capabilities ?? null;
  const policyLoading = controller.loading?.policy ?? !savedSettings;

  useEffect(() => {
    if (!savedSettings) return;
    const previous = previousServerSettings.current;
    previousServerSettings.current = savedSettings;
    setDraft((current) => {
      if (!current || !previous || serializeSettings(current) === serializeSettings(previous)) {
        return savedSettings;
      }
      return {
        ...current,
        go_cache: { ...current.go_cache, adopted_path: savedSettings.go_cache.adopted_path },
      };
    });
  }, [savedSettings]);

  const validationIssues = useMemo(() => (draft ? validateStorageSettings(draft) : []), [draft]);
  useEffect(() => {
    if (validationIssues.length === 0) setRevealIssue(null);
  }, [validationIssues.length]);

  const invalidReason = policyBlockedReason(t, controller.pendingAction, policyLoading, isAdmin);
  const dirty = Boolean(
    draft && savedSettings && serializeSettings(draft) !== serializeSettings(savedSettings),
  );
  useSettingsSaveContributor({
    id: "system:storage-policy",
    revision: serializeSettings(draft),
    isDirty: dirty,
    canSave: !invalidReason,
    invalidReason,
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
      const confirmation =
        draft.docker.dedicated_daemon_acknowledged &&
        !savedSettings.docker.dedicated_daemon_acknowledged
          ? "DEDICATED"
          : undefined;
      await controller.save(draft, confirmation);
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
