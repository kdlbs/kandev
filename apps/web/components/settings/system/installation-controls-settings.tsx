"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { Button } from "@kandev/ui/button";
import { useToast } from "@/components/toast-provider";
import Link from "@/components/routing/app-link";
import { useKandevRestart } from "@/hooks/domains/system/use-kandev-restart";
import { fetchRuntimeFlags, updateRuntimeFlag } from "@/lib/api/domains/runtime-flags-api";
import type { RuntimeFlagState } from "@/lib/types/runtime-flags";
import type { RestartCapability } from "@/lib/types/system";
import { RestartProgressDialog } from "./restart-progress-dialog";
import {
  FeatureTogglesEmptyState,
  RestartRequiredAlert,
  runtimeFlagsErrorMessage,
} from "./feature-toggles-settings";
import { FeatureToggleCard } from "./feature-toggle-card";
import {
  AUTH_FLAG_KEY,
  FEATURE_TOGGLES_HREF,
  isInstallationControlFlag,
  organizationDependencyMissing,
} from "./runtime-flag-groups";
import {
  SettingsSaveDeferredError,
  useSettingsSaveContributor,
  useSettingsSaveCoordinator,
} from "../settings-save-provider";

type Props = {
  initialFlags: RuntimeFlagState[];
  restartCapability: RestartCapability | null | undefined;
};

type PendingAuthConfirmation = {
  from: boolean;
  to: boolean;
  revision: string;
  submitted: RuntimeFlagState[];
};

function installationFingerprint(flags: RuntimeFlagState[]) {
  return JSON.stringify(
    flags
      .filter(isInstallationControlFlag)
      .map((flag) => [flag.key, flag.override_value, flag.effective_value]),
  );
}

function sameFlagState(a: RuntimeFlagState, b: RuntimeFlagState): boolean {
  return (
    a.effective_value === b.effective_value &&
    a.override_value === b.override_value &&
    a.source === b.source &&
    a.env_locked === b.env_locked &&
    a.requires_restart_to_apply === b.requires_restart_to_apply
  );
}

function mergeInstallationFlags(
  current: RuntimeFlagState[],
  persisted: RuntimeFlagState[],
  replaceVisible: boolean,
): RuntimeFlagState[] {
  const persistedByKey = new Map(persisted.map((flag) => [flag.key, flag]));
  let changed = false;
  const merged = current.map((item) => {
    const saved = persistedByKey.get(item.key);
    if (!saved) return item;
    if (isInstallationControlFlag(item) && !replaceVisible) return item;
    if (sameFlagState(item, saved)) return item;
    changed = true;
    return saved;
  });
  const present = new Set(current.map((flag) => flag.key));
  const additions = persisted.filter(
    (flag) => !isInstallationControlFlag(flag) && !present.has(flag.key),
  );
  if (additions.length > 0) return [...merged, ...additions];
  return changed ? merged : current;
}

function applyOverride(
  flags: RuntimeFlagState[],
  flag: RuntimeFlagState,
  override: boolean | null,
): RuntimeFlagState[] {
  return flags.map((item) =>
    item.key === flag.key
      ? {
          ...item,
          override_value: override,
          effective_value: override ?? item.default_value,
          source: override === null ? ("default" as const) : ("override" as const),
        }
      : item,
  );
}

// eslint-disable-next-line max-lines-per-function -- owns the scoped installation draft, dependency check, Auth confirmation and restart flow together.
export function InstallationControlsSettings({ initialFlags, restartCapability }: Props) {
  const { t } = useTranslation();
  const { toast } = useToast();
  const [flags, setFlags] = useState(initialFlags);
  const [savedFlags, setSavedFlags] = useState(initialFlags);
  const [isLoading, setIsLoading] = useState(initialFlags.length === 0);
  const [pendingAuth, setPendingAuth] = useState<PendingAuthConfirmation | null>(null);
  const [confirmingAuth, setConfirmingAuth] = useState(false);
  const coordinator = useSettingsSaveCoordinator();
  const attemptedReload = useRef(false);
  const confirmedRevisionRef = useRef<string | null>(null);
  const confirmPendingRef = useRef(false);

  const visibleFlags = useMemo(() => flags.filter(isInstallationControlFlag), [flags]);
  const savedVisible = useMemo(() => savedFlags.filter(isInstallationControlFlag), [savedFlags]);
  const savedVisibleByKey = useMemo(
    () => new Map(savedVisible.map((flag) => [flag.key, flag])),
    [savedVisible],
  );
  const revision = installationFingerprint(flags);
  const savedRevision = installationFingerprint(savedFlags);
  const isDirty = revision !== savedRevision;
  const dependencyInvalid = organizationDependencyMissing(flags);
  const pendingRestart = flags.some(
    (flag) => !isCoordinatorKey(flag.key) && flag.requires_restart_to_apply,
  );

  const applyPersisted = useCallback((response: { flags: RuntimeFlagState[] }) => {
    setFlags(response.flags);
    setSavedFlags(response.flags);
  }, []);

  const reload = useCallback(async () => {
    setIsLoading(true);
    try {
      applyPersisted(await fetchRuntimeFlags());
    } catch (error) {
      toast({
        title: t("system:installationControlsLoadFailed"),
        description: runtimeFlagsErrorMessage(error),
        variant: "error",
      });
    } finally {
      setIsLoading(false);
    }
  }, [applyPersisted, t, toast]);

  useEffect(() => {
    if (flags.length > 0 || attemptedReload.current) return;
    attemptedReload.current = true;
    void reload();
  }, [flags.length, reload]);

  useEffect(() => {
    if (pendingAuth && pendingAuth.revision !== revision) {
      setPendingAuth(null);
    }
  }, [pendingAuth, revision]);

  const restart = useKandevRestart({ onComplete: () => void reload() });

  const performSave = useCallback(
    async (submitted: RuntimeFlagState[]) => {
      const savedAtStart = savedFlags;
      const submittedFingerprint = installationFingerprint(submitted);
      const changed = submitted.filter((flag) => {
        if (!isInstallationControlFlag(flag)) return false;
        const saved = savedAtStart.find((candidate) => candidate.key === flag.key);
        return saved?.override_value !== flag.override_value;
      });
      let persisted = savedAtStart;
      try {
        for (const flag of changed) {
          const response = await updateRuntimeFlag(flag.key, flag.override_value);
          persisted = response.flags;
        }
        setSavedFlags(persisted);
        setFlags((current) =>
          mergeInstallationFlags(
            current,
            persisted,
            installationFingerprint(current) === submittedFingerprint,
          ),
        );
        toast({ title: t("system:installationControlsSaved"), variant: "success" });
      } catch (error) {
        try {
          persisted = (await fetchRuntimeFlags()).flags;
          setSavedFlags(persisted);
          setFlags((current) => mergeInstallationFlags(current, persisted, false));
        } catch {
          setSavedFlags(persisted);
        }
        toast({
          title: t("system:installationControlsSaveFailed"),
          description: runtimeFlagsErrorMessage(error),
          variant: "error",
        });
        throw error;
      }
    },
    [savedFlags, t, toast],
  );

  useSettingsSaveContributor({
    id: "system-installation-controls",
    revision,
    isDirty,
    canSave: !dependencyInvalid,
    invalidReason: dependencyInvalid
      ? t("system:installationControlAuthBlockedByOrganizations")
      : undefined,
    save: async () => {
      const submitted = flags;
      const auth = submitted.find((flag) => flag.key === AUTH_FLAG_KEY);
      const savedAuth = savedFlags.find((flag) => flag.key === AUTH_FLAG_KEY);
      const authChanged =
        auth !== undefined &&
        savedAuth !== undefined &&
        auth.effective_value !== savedAuth.effective_value;
      const submittedRevision = installationFingerprint(submitted);
      if (authChanged && confirmedRevisionRef.current !== submittedRevision) {
        setPendingAuth({
          from: savedAuth.effective_value,
          to: auth.effective_value,
          revision: submittedRevision,
          submitted,
        });
        throw new SettingsSaveDeferredError();
      }
      confirmedRevisionRef.current = null;
      await performSave(submitted);
    },
    discard: () => {
      setPendingAuth(null);
      confirmedRevisionRef.current = null;
      setFlags(savedFlags);
    },
  });

  const cancelAuthConfirmation = () => {
    const savedAuth = savedFlags.find((flag) => flag.key === AUTH_FLAG_KEY);
    setFlags((current) => {
      if (!savedAuth) return current;
      return current.map((flag) => (flag.key === AUTH_FLAG_KEY ? savedAuth : flag));
    });
    setPendingAuth(null);
    requestAnimationFrame(() => {
      const buttons = document.querySelectorAll<HTMLButtonElement>(
        '[data-testid="settings-floating-save"] button',
      );
      buttons.item(buttons.length - 1)?.focus();
    });
  };

  const confirmAuthChange = async () => {
    if (!pendingAuth || confirmPendingRef.current) return;
    confirmPendingRef.current = true;
    setConfirmingAuth(true);
    confirmedRevisionRef.current = pendingAuth.revision;
    try {
      await coordinator.saveAll();
    } catch {
      // The save provider owns error status; the draft remains retryable.
    } finally {
      confirmPendingRef.current = false;
      setConfirmingAuth(false);
      confirmedRevisionRef.current = null;
      setPendingAuth(null);
    }
  };

  return (
    <div className="space-y-4" data-testid="installation-controls-settings">
      {pendingRestart && (
        <RestartRequiredAlert
          capability={restartCapability}
          restarting={restart.isRestarting || isDirty}
          onRestart={() => void restart.start()}
        />
      )}
      {dependencyInvalid && (
        <p
          className="text-sm leading-6 text-amber-700"
          data-testid="installation-control-auth-blocked"
        >
          {t("system:installationControlAuthBlockedByOrganizations")}{" "}
          <Link href={FEATURE_TOGGLES_HREF} className="underline">
            {t("system:navFeatureToggles")}
          </Link>
        </p>
      )}
      {visibleFlags.map((flag) => (
        <FeatureToggleCard
          key={flag.key}
          flag={flag}
          persistedFlag={savedVisibleByKey.get(flag.key)}
          isDirty={flag.override_value !== savedVisibleByKey.get(flag.key)?.override_value}
          saving={restart.isRestarting}
          onChange={(next) => setFlags((current) => applyOverride(current, flag, next))}
          onReset={() => setFlags((current) => applyOverride(current, flag, null))}
        />
      ))}
      {flags.length === 0 && (
        <FeatureTogglesEmptyState isLoading={isLoading} onRetry={() => void reload()} />
      )}
      <AlertDialog
        open={pendingAuth !== null}
        onOpenChange={(open) => {
          if (!open && pendingAuth) cancelAuthConfirmation();
        }}
      >
        <AlertDialogContent data-testid="auth-change-confirmation">
          <AlertDialogHeader>
            <AlertDialogTitle>
              {pendingAuth?.to
                ? t("system:installationAuthEnableTitle")
                : t("system:installationAuthDisableTitle")}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {pendingAuth?.to
                ? t("system:installationAuthEnableDescription")
                : t("system:installationAuthDisableDescription")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel onClick={cancelAuthConfirmation}>
              {t("common:cancel")}
            </AlertDialogCancel>
            <Button
              type="button"
              className="cursor-pointer"
              disabled={confirmingAuth || restart.isRestarting}
              onClick={() => void confirmAuthChange()}
            >
              {pendingAuth?.to
                ? t("system:installationAuthEnableAction")
                : t("system:installationAuthDisableAction")}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
      <RestartProgressDialog
        phase={restart.phase}
        errorMessage={restart.errorMessage}
        onDismiss={restart.dismiss}
      />
    </div>
  );
}

function isCoordinatorKey(key: string): boolean {
  return (
    key === "features.coordinator" ||
    key === "features.coordinatorPhase2" ||
    key === "features.coordinatorPhase3" ||
    key === "features.coordinatorPhase31"
  );
}
