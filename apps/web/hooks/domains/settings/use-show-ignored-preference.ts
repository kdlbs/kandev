"use client";

import { useCallback, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import { updateUserSettings } from "@/lib/api/domains/settings-api";
import { getWebSocketClient } from "@/lib/ws/connection";

export type ShowIgnoredField = "changesPanelShowIgnored" | "filesPanelShowIgnored";

const WIRE_FIELDS = {
  changesPanelShowIgnored: "changes_panel_show_ignored",
  filesPanelShowIgnored: "files_panel_show_ignored",
} as const;

// Shared across mounts so saves for one field cannot overlap.
const pending = new Set<ShowIgnoredField>();
const listeners = new Set<() => void>();

function setPending(field: ShowIgnoredField, saving: boolean) {
  if (saving) pending.add(field);
  else pending.delete(field);
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

async function save(payload: Record<string, boolean>) {
  const client = getWebSocketClient();
  if (client) {
    try {
      await client.request("user.settings.update", payload);
      return;
    } catch {
      // Fall through to the HTTP transport.
    }
  }
  await updateUserSettings(payload, { cache: "no-store" });
}

/** One panel's saved "show ignored files" choice, applied optimistically. */
export function useShowIgnoredPreference(field: ShowIgnoredField) {
  const { t } = useTranslation();
  const { toast } = useToast();
  const store = useAppStoreApi();
  const showIgnored = useAppStore((state) => state.userSettings[field]);
  const saving = useSyncExternalStore(
    subscribe,
    () => pending.has(field),
    () => false,
  );

  const setShowIgnored = useCallback(
    async (next: boolean) => {
      if (pending.has(field)) return;
      // Always patch the latest settings so the other panel's choice survives.
      const apply = (value: boolean) => {
        const { userSettings, setUserSettings } = store.getState();
        setUserSettings({ ...userSettings, [field]: value });
      };
      const confirmed = store.getState().userSettings[field];
      setPending(field, true);
      apply(next);
      try {
        await save({ [WIRE_FIELDS[field]]: next });
      } catch {
        apply(confirmed);
        toast({ description: t("task:ignoredFilesSaveFailed"), variant: "error" });
      } finally {
        setPending(field, false);
      }
    },
    [field, store, t, toast],
  );

  return { showIgnored, saving, setShowIgnored };
}
