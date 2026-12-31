"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type Dispatch,
  type SetStateAction,
} from "react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { fetchTaskMemorySettings, updateTaskMemorySettings } from "@/lib/api/domains/settings-api";
import type {
  TaskMemoryMode,
  TaskMemorySettingsPatch,
  TaskMemorySettingsResponse,
} from "@/lib/types/system-task-memory";
import { useSettingsSaveContributor } from "../settings-save-provider";
import { createSerialQueue, type EnqueueWrite } from "./task-memory-write-queue";

export const TASK_MEMORY_GIB = 1024 ** 3;

export function formatTaskMemoryGibValue(bytes: number): string {
  const rounded = Math.round((bytes / TASK_MEMORY_GIB) * 10) / 10;
  return Number.isInteger(rounded) ? String(rounded) : rounded.toFixed(1);
}

export function taskMemoryGigabytesLabel(t: TFunction, bytes: number): string {
  return t("system:taskMemoryGigabytes", { value: formatTaskMemoryGibValue(bytes) });
}

// Matches the backend bound: custom_gib must be between 1 and floor(usable / GiB). Zero means no custom size fits.
export function maxTaskMemoryCustomGiB(usableBytes: number): number {
  return Math.floor(usableBytes / TASK_MEMORY_GIB);
}

function clampGiB(value: number, maxGiB: number): number {
  if (!Number.isFinite(value)) return 1;
  return Math.min(maxGiB, Math.max(1, Math.round(value)));
}

function normalizeMode(mode: string | undefined): TaskMemoryMode {
  if (mode === "automatic" || mode === "custom") return mode;
  return "off";
}

function isUnsupportedResponse(snapshot: TaskMemorySettingsResponse | null): boolean {
  return snapshot?.reason === "unsupported_platform";
}

function savedMode(snapshot: TaskMemorySettingsResponse): TaskMemoryMode {
  return isUnsupportedResponse(snapshot) ? "off" : normalizeMode(snapshot.settings.mode);
}

export function buildTaskMemoryPatch(
  snapshot: TaskMemorySettingsResponse,
  modeDraft: TaskMemoryMode,
  customGibDraft: number,
  remoteDraft: boolean,
): TaskMemorySettingsPatch {
  const patch: TaskMemorySettingsPatch = {};
  const baselineMode = savedMode(snapshot);
  const localModeDirty =
    modeDraft !== baselineMode ||
    (modeDraft === "custom" && customGibDraft !== snapshot.settings.custom_gib);
  if (localModeDirty) {
    patch.mode = modeDraft;
    if (modeDraft === "custom") patch.custom_gib = customGibDraft;
  }
  if (remoteDraft !== snapshot.settings.remote) patch.remote = remoteDraft;
  return patch;
}

type LoadState = {
  snapshot: TaskMemorySettingsResponse | null;
  setSnapshot: (value: TaskMemorySettingsResponse) => void;
  modeDraft: TaskMemoryMode;
  setModeDraft: Dispatch<SetStateAction<TaskMemoryMode>>;
  customGibDraft: number;
  setCustomGibDraft: Dispatch<SetStateAction<number>>;
  remoteDraft: boolean;
  setRemoteDraft: Dispatch<SetStateAction<boolean>>;
  loading: boolean;
  loadFailed: boolean;
  reload: () => Promise<void>;
};

function useTaskMemoryLoad(): LoadState {
  const [snapshot, setSnapshot] = useState<TaskMemorySettingsResponse | null>(null);
  const [modeDraft, setModeDraft] = useState<TaskMemoryMode>("off");
  const [customGibDraft, setCustomGibDraft] = useState(0);
  const [remoteDraft, setRemoteDraft] = useState(false);
  const [loading, setLoading] = useState(true);
  const [loadFailed, setLoadFailed] = useState(false);
  const loadVersion = useRef(0);

  const reload = useCallback(async () => {
    const version = ++loadVersion.current;
    setLoading(true);
    setLoadFailed(false);
    try {
      const response = await fetchTaskMemorySettings();
      if (version !== loadVersion.current) return;
      setSnapshot(response);
      setModeDraft(savedMode(response));
      setCustomGibDraft(response.settings.custom_gib);
      setRemoteDraft(response.settings.remote);
    } catch {
      if (version === loadVersion.current) setLoadFailed(true);
    } finally {
      if (version === loadVersion.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void reload();
    return () => {
      loadVersion.current += 1;
    };
  }, [reload]);

  return {
    snapshot,
    setSnapshot,
    modeDraft,
    setModeDraft,
    customGibDraft,
    setCustomGibDraft,
    remoteDraft,
    setRemoteDraft,
    loading,
    loadFailed,
    reload,
  };
}

type ContributorOptions = {
  load: LoadState;
  isDirty: boolean;
  canSave: boolean;
  invalidReason: string | undefined;
  unsupportedPlatform: boolean;
  onSaveFailed: (failed: boolean) => void;
  enqueueWrite: EnqueueWrite;
};

function useTaskMemoryContributor({
  load,
  isDirty,
  canSave,
  invalidReason,
  unsupportedPlatform,
  onSaveFailed,
  enqueueWrite,
}: ContributorOptions) {
  const {
    snapshot,
    setSnapshot,
    modeDraft,
    setModeDraft,
    customGibDraft,
    setCustomGibDraft,
    remoteDraft,
    setRemoteDraft,
  } = load;
  const savedModeDraft = snapshot ? savedMode(snapshot) : "off";
  const savedCustomGib = snapshot?.settings.custom_gib ?? 0;
  const savedRemote = snapshot?.settings.remote ?? false;

  useSettingsSaveContributor({
    id: "system-task-memory",
    revision: `${modeDraft}:${customGibDraft}:${remoteDraft}`,
    isDirty,
    canSave,
    invalidReason,
    save: async () => {
      if (!canSave || !snapshot) throw new Error(invalidReason);
      const submitted = { mode: modeDraft, customGib: customGibDraft, remote: remoteDraft };
      const patch = buildTaskMemoryPatch(
        snapshot,
        submitted.mode,
        submitted.customGib,
        submitted.remote,
      );
      onSaveFailed(false);
      try {
        const response = await enqueueWrite(() => updateTaskMemorySettings(patch));
        setSnapshot(response);
        setModeDraft((current) => (current === submitted.mode ? savedMode(response) : current));
        setCustomGibDraft((current) =>
          current === submitted.customGib ? response.settings.custom_gib : current,
        );
        setRemoteDraft((current) =>
          current === submitted.remote ? response.settings.remote : current,
        );
      } catch (error) {
        onSaveFailed(true);
        throw error;
      }
    },
    discard: () => {
      if (!snapshot) return;
      setModeDraft(unsupportedPlatform ? "off" : savedModeDraft);
      setCustomGibDraft(savedCustomGib);
      setRemoteDraft(savedRemote);
      onSaveFailed(false);
    },
  });
}

function draftTaskMemoryBytes(
  snapshot: TaskMemorySettingsResponse | null,
  localEnabled: boolean,
  modeDraft: TaskMemoryMode,
  customGibDraft: number,
): number | null {
  if (!snapshot || !localEnabled) return null;
  if (modeDraft === "automatic") return snapshot.automatic_bytes;
  return customGibDraft * TASK_MEMORY_GIB;
}

function taskMemorySliderState(
  snapshot: TaskMemorySettingsResponse | null,
  modeDraft: TaskMemoryMode,
  customGibDraft: number,
) {
  const maxCustomGiB = snapshot ? maxTaskMemoryCustomGiB(snapshot.usable_bytes) : 1;
  const automaticGiB = snapshot
    ? clampGiB(snapshot.automatic_bytes / TASK_MEMORY_GIB, maxCustomGiB)
    : 1;
  const sliderValue = Math.max(
    1,
    modeDraft === "custom" ? clampGiB(customGibDraft, maxCustomGiB) : automaticGiB,
  );
  return { maxCustomGiB, sliderValue };
}

function isCustomSizeValid(
  modeDraft: TaskMemoryMode,
  customGibDraft: number,
  maxCustomGiB: number,
): boolean {
  if (modeDraft !== "custom") return true;
  if (!Number.isInteger(customGibDraft)) return false;
  return customGibDraft >= 1 && customGibDraft <= maxCustomGiB;
}

function isTaskMemoryDirty(
  snapshot: TaskMemorySettingsResponse | null,
  modeDraft: TaskMemoryMode,
  customGibDraft: number,
  remoteDraft: boolean,
): boolean {
  if (!snapshot) return false;
  if (remoteDraft !== snapshot.settings.remote) return true;
  if (modeDraft !== savedMode(snapshot)) return true;
  return modeDraft === "custom" && customGibDraft !== snapshot.settings.custom_gib;
}

function deriveTaskMemoryDraft(
  snapshot: TaskMemorySettingsResponse | null,
  modeDraft: TaskMemoryMode,
  customGibDraft: number,
  remoteDraft: boolean,
) {
  const unsupportedPlatform = isUnsupportedResponse(snapshot);
  const localEnabled = snapshot !== null && !unsupportedPlatform && modeDraft !== "off";
  const { maxCustomGiB, sliderValue } = taskMemorySliderState(snapshot, modeDraft, customGibDraft);
  const draftBytes = draftTaskMemoryBytes(snapshot, localEnabled, modeDraft, customGibDraft);
  let keptFreeBytes: number | null = null;
  if (snapshot && draftBytes !== null) {
    keptFreeBytes = Math.max(0, snapshot.usable_bytes - draftBytes);
  }
  return {
    unsupportedPlatform,
    localEnabled,
    maxCustomGiB,
    sliderValue,
    remoteDirty: snapshot !== null && remoteDraft !== snapshot.settings.remote,
    draftBytes,
    keptFreeBytes,
    isDirty: isTaskMemoryDirty(snapshot, modeDraft, customGibDraft, remoteDraft),
    customValid: isCustomSizeValid(modeDraft, customGibDraft, maxCustomGiB),
    localAllowed: !unsupportedPlatform || modeDraft === "off",
  };
}

export function useTaskMemorySettings() {
  const { t } = useTranslation();
  const role = useAppStore((state) => state.auth.user?.role);
  const [saveFailed, setSaveFailed] = useState(false);
  const [actionFailed, setActionFailed] = useState(false);
  const [actionPending, setActionPending] = useState(false);
  const load = useTaskMemoryLoad();
  const [enqueueWrite] = useState(createSerialQueue);
  const {
    snapshot,
    modeDraft,
    customGibDraft,
    remoteDraft,
    setModeDraft,
    setCustomGibDraft,
    setRemoteDraft,
    setSnapshot,
  } = load;
  const isAdmin = role === undefined || role === "admin";
  const draft = deriveTaskMemoryDraft(snapshot, modeDraft, customGibDraft, remoteDraft);
  const canSave = snapshot !== null && isAdmin && draft.localAllowed && draft.customValid;
  const invalidReason = isAdmin ? undefined : t("system:taskMemoryAdminOnly");

  useTaskMemoryContributor({
    load,
    enqueueWrite,
    isDirty: draft.isDirty,
    canSave,
    invalidReason,
    unsupportedPlatform: draft.unsupportedPlatform,
    onSaveFailed: setSaveFailed,
  });

  const setLocalEnabled = useCallback(
    (enabled: boolean) => {
      setModeDraft(enabled ? "automatic" : "off");
    },
    [setModeDraft],
  );
  const selectCustomSize = useCallback(
    (value: number) => {
      setCustomGibDraft(clampGiB(value, draft.maxCustomGiB));
      setModeDraft("custom");
    },
    [draft.maxCustomGiB, setCustomGibDraft, setModeDraft],
  );
  const useAutomatic = useCallback(() => {
    setModeDraft("automatic");
  }, [setModeDraft]);

  const setPaused = useCallback(
    async (paused: boolean) => {
      if (!snapshot || !isAdmin || actionPending) return;
      setActionPending(true);
      setActionFailed(false);
      try {
        const response = await enqueueWrite(() => updateTaskMemorySettings({ paused }));
        setSnapshot(response);
      } catch {
        setActionFailed(true);
      } finally {
        setActionPending(false);
      }
    },
    [snapshot, isAdmin, actionPending, setSnapshot, enqueueWrite],
  );

  return {
    ...load,
    ...draft,
    isAdmin,
    canSave,
    invalidReason,
    saveFailed,
    actionFailed,
    actionPending,
    setLocalEnabled,
    selectCustomSize,
    useAutomatic,
    setRemoteDraft,
    setPaused,
  };
}
