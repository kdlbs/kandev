"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type MutableRefObject } from "react";
import { useTranslation } from "react-i18next";
import { Alert, AlertDescription, AlertTitle } from "@kandev/ui/alert";
import { Button } from "@kandev/ui/button";
import { Card, CardContent } from "@kandev/ui/card";
import { Spinner } from "@kandev/ui/spinner";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import {
  IconExternalLink,
  IconInfoCircle,
  IconPower,
  IconRotateClockwise,
} from "@tabler/icons-react";
import { useToast } from "@/components/toast-provider";
import Link from "@/components/routing/app-link";
import { useKandevRestart } from "@/hooks/domains/system/use-kandev-restart";
import { isBrowserDemoDevRouteAvailable } from "@/lib/browser-demo/mode";
import { isDebugUI } from "@/lib/config";
import {
  fetchRuntimeFlags,
  updateCoordinatorLevel,
  updateRuntimeFlag,
} from "@/lib/api/domains/runtime-flags-api";
import {
  COORDINATOR_FLAG_KEYS,
  defaultCoordinatorLevel,
  deriveCoordinatorLevelState,
  hasCoordinatorFlags,
  hasCoordinatorOverride,
} from "@/lib/runtime-flags/coordinator-level";
import type { TFunction } from "i18next";
import type {
  CoordinatorLevel,
  CoordinatorLevelState,
  RuntimeFlagState,
  RuntimeFlagsResponse,
} from "@/lib/types/runtime-flags";
import type { RestartCapability } from "@/lib/types/system";
import { CoordinatorLevelSetting } from "./coordinator-level-setting";
import { FeatureToggleCard } from "./feature-toggle-card";
import { RestartProgressDialog } from "./restart-progress-dialog";
import { useSettingsSaveContributor } from "../settings-save-provider";
import {
  INSTALLATION_CONTROLS_HREF,
  ORGANIZATIONS_FLAG_KEY,
  isFeatureToggleFlag,
  mergePersistedHiddenFlags,
  organizationDependencyMissing,
} from "./runtime-flag-groups";

type Props = {
  initialFlags: RuntimeFlagState[];
  restartCapability: RestartCapability | null | undefined;
  browserDemoAvailable?: boolean;
};

let bootstrapRuntimeFlagsRequest: ReturnType<typeof fetchRuntimeFlags> | null = null;

export { organizationDependencyMissing } from "./runtime-flag-groups";

// eslint-disable-next-line max-lines-per-function -- owns the scoped runtime-flag draft, coordinator level, and restart flow together.
export function FeatureTogglesSettings({
  initialFlags,
  restartCapability,
  browserDemoAvailable = isBrowserDemoDevRouteAvailable() && isDebugUI(),
}: Props) {
  const {
    flags,
    savedFlags,
    coordinatorLevel,
    savedCoordinatorLevel,
    draftLevel,
    resetDraft,
    isLoadingFlags,
    isDirty,
    dependencyInvalid,
    reload,
    setOverride,
    selectLevel,
    resetCoordinator,
  } = useRuntimeFlagsDraft(initialFlags);
  const { t } = useTranslation();
  const pendingRestart = useMemo(() => {
    const rawFlagRestart = flags.some(
      (flag) =>
        !COORDINATOR_FLAG_KEYS.includes(flag.key as never) && flag.requires_restart_to_apply,
    );
    if (rawFlagRestart) return true;
    if (!coordinatorLevel) return false;
    const requestedLevel = resetDraft ? defaultCoordinatorLevel(flags) : draftLevel;
    return (
      coordinatorLevel.running !== coordinatorLevel.requested ||
      requestedLevel !== coordinatorLevel.running
    );
  }, [flags, coordinatorLevel, draftLevel, resetDraft]);
  const savedFlagsByKey = useMemo(
    () => new Map(savedFlags.map((flag) => [flag.key, flag])),
    [savedFlags],
  );
  const visibleFlags = useMemo(() => flags.filter(isFeatureToggleFlag), [flags]);
  const coordinatorPresent = useMemo(() => hasCoordinatorFlags(flags), [flags]);
  const savedRequestedLevel = savedCoordinatorLevel?.requested ?? "disabled";
  const coordinatorCardDirty =
    coordinatorPresent && (resetDraft || draftLevel !== savedRequestedLevel);
  const onRestartComplete = useCallback(() => void reload(), [reload]);
  const restart = useKandevRestart({ onComplete: onRestartComplete });
  const dependencyNotice = dependencyInvalid ? (
    <span>
      {t("system:featureToggleOrganizationRequiresAuth")}{" "}
      <Link href={INSTALLATION_CONTROLS_HREF} className="underline">
        {t("system:installationControlsLink")}
      </Link>
    </span>
  ) : undefined;

  return (
    <div className="space-y-4" data-testid="feature-toggles-settings">
      <p className="text-sm text-muted-foreground">
        {t("system:featureTogglesInstallationPointer")}{" "}
        <Link href={INSTALLATION_CONTROLS_HREF} className="underline">
          {t("system:navInstallationControls")}
        </Link>
      </p>
      {pendingRestart && (
        <RestartRequiredAlert
          capability={restartCapability}
          restarting={restart.isRestarting || isDirty}
          onRestart={() => void restart.start()}
        />
      )}
      {coordinatorPresent && coordinatorLevel && (
        <CoordinatorLevelSetting
          levelState={coordinatorLevel}
          draftLevel={draftLevel}
          defaultLevel={defaultCoordinatorLevel(flags)}
          resetDraft={resetDraft}
          hasOverride={hasCoordinatorOverride(flags)}
          isDirty={coordinatorCardDirty}
          saving={restart.isRestarting}
          onSelect={selectLevel}
          onReset={resetCoordinator}
        />
      )}
      {visibleFlags.map((flag) => (
        <FeatureToggleCard
          key={flag.key}
          flag={flag}
          persistedFlag={savedFlagsByKey.get(flag.key)}
          isDirty={flag.override_value !== savedFlagsByKey.get(flag.key)?.override_value}
          saving={restart.isRestarting}
          onChange={(next) => setOverride(flag, next)}
          onReset={() => setOverride(flag, null)}
          notice={flag.key === ORGANIZATIONS_FLAG_KEY ? dependencyNotice : undefined}
          action={
            browserDemoAvailable && flag.key === "debug.devMode" ? <BrowserDemoAction /> : null
          }
        />
      ))}
      {flags.length === 0 && (
        <FeatureTogglesEmptyState isLoading={isLoadingFlags} onRetry={() => void reload()} />
      )}
      <RestartProgressDialog
        phase={restart.phase}
        errorMessage={restart.errorMessage}
        onDismiss={restart.dismiss}
      />
    </div>
  );
}

// eslint-disable-next-line max-lines-per-function -- owns the draft, coordinator level, and shared save contract together.
function useRuntimeFlagsDraft(initialFlags: RuntimeFlagState[]) {
  const { t } = useTranslation();
  const initialCoordinator = deriveCoordinatorLevelState(initialFlags);
  const [flags, setFlags] = useState(initialFlags);
  const [savedFlags, setSavedFlags] = useState(initialFlags);
  const [coordinatorLevel, setCoordinatorLevel] = useState<CoordinatorLevelState | null>(
    initialCoordinator,
  );
  const [savedCoordinatorLevel, setSavedCoordinatorLevel] = useState<CoordinatorLevelState | null>(
    initialCoordinator,
  );
  const [draftLevel, setDraftLevel] = useState<CoordinatorLevel>(
    initialCoordinator?.requested ?? "disabled",
  );
  const [resetDraft, setResetDraft] = useState(false);
  const [isLoadingFlags, setIsLoadingFlags] = useState(initialFlags.length === 0);
  const requestSeqRef = useRef(0);
  const attemptedEmptyInitialReloadRef = useRef(false);
  const coordinatorRevision = JSON.stringify({
    reset: resetDraft,
    level: draftLevel,
  });
  const latestCoordinatorRevisionRef = useRef(coordinatorRevision);
  latestCoordinatorRevisionRef.current = coordinatorRevision;
  const { toast } = useToast();

  const applyPersisted = useCallback(
    (response: RuntimeFlagsResponse, coordinatorRevisionAtStart: string) => {
      const level = response.coordinator_level ?? deriveCoordinatorLevelState(response.flags);
      setFlags(response.flags);
      setSavedFlags(response.flags);
      setCoordinatorLevel(level);
      setSavedCoordinatorLevel(level);
      if (latestCoordinatorRevisionRef.current === coordinatorRevisionAtStart) {
        setDraftLevel(level?.requested ?? "disabled");
        setResetDraft(false);
      }
    },
    [],
  );

  const reload = useCallback(
    async (options?: { bootstrap?: boolean }) => {
      const coordinatorRevisionAtStart = latestCoordinatorRevisionRef.current;
      const seq = nextRequestSeq(requestSeqRef);
      setIsLoadingFlags(true);
      try {
        const res = await fetchRuntimeFlagsForReload(options?.bootstrap === true);
        if (seq === requestSeqRef.current) {
          applyPersisted(res, coordinatorRevisionAtStart);
        }
      } catch (err) {
        toast({
          title: t("system:featureTogglesLoadFailed"),
          description: runtimeFlagsErrorMessage(err),
          variant: "error",
        });
      } finally {
        if (seq === requestSeqRef.current) {
          setIsLoadingFlags(false);
        }
      }
    },
    [applyPersisted, toast, t],
  );

  useEffect(() => {
    if (flags.length > 0 || attemptedEmptyInitialReloadRef.current) return;
    attemptedEmptyInitialReloadRef.current = true;
    void reload({ bootstrap: true });
  }, [flags.length, reload]);

  const setOverride = (flag: RuntimeFlagState, override: boolean | null) => {
    setFlags((current) =>
      current.map((item) =>
        item.key === flag.key
          ? {
              ...item,
              override_value: override,
              effective_value: override ?? item.default_value,
              source: override === null ? "default" : "override",
            }
          : item,
      ),
    );
  };

  const selectLevel = (level: CoordinatorLevel) => {
    setDraftLevel(level);
    setResetDraft(false);
  };

  const resetCoordinator = () => {
    setDraftLevel(defaultCoordinatorLevel(flags));
    setResetDraft(true);
  };

  const savedRequested = savedCoordinatorLevel?.requested ?? null;
  const coordinatorDirty =
    savedCoordinatorLevel !== null &&
    (resetDraft || (savedRequested !== null && draftLevel !== savedRequested));
  const revision = JSON.stringify({
    flags: nonCoordinatorFlagFingerprint(flags),
    coordinator: coordinatorRevision,
  });
  const savedRevision = JSON.stringify({
    flags: nonCoordinatorFlagFingerprint(savedFlags),
    coordinator: JSON.stringify({ reset: false, level: savedRequested ?? "disabled" }),
  });
  const isDirty = revision !== savedRevision || coordinatorDirty;
  const dependencyInvalid = organizationDependencyMissing(flags);
  useSettingsSaveContributor({
    id: "system-feature-toggles",
    revision,
    isDirty,
    canSave: !dependencyInvalid,
    invalidReason: dependencyInvalid
      ? t("system:featureToggleOrganizationRequiresAuth")
      : undefined,
    save: async () => {
      const submitted = flags;
      const submittedLevel = draftLevel;
      const submittedReset = resetDraft;
      const submittedCoordinatorRevision = latestCoordinatorRevisionRef.current;
      const changed = submitted.filter((flag) => {
        if (!isFeatureToggleFlag(flag)) return false;
        const saved = savedFlags.find((candidate) => candidate.key === flag.key);
        return saved?.override_value !== flag.override_value;
      });
      let persisted = savedFlags;
      let persistedLevel = savedCoordinatorLevel;
      try {
        for (const flag of changed) {
          const response = await updateRuntimeFlag(flag.key, flag.override_value);
          persisted = response.flags;
          if (response.coordinator_level) {
            persistedLevel = response.coordinator_level;
          } else if (hasCoordinatorFlags(response.flags)) {
            persistedLevel = deriveCoordinatorLevelState(response.flags);
          }
        }
        if (coordinatorDirty) {
          const response = await updateCoordinatorLevel(submittedReset ? null : submittedLevel);
          persisted = response.flags;
          persistedLevel =
            response.coordinator_level ??
            (hasCoordinatorFlags(response.flags)
              ? deriveCoordinatorLevelState(response.flags)
              : persistedLevel);
        }
        setSavedFlags(persisted);
        setFlags((current) =>
          current === submitted
            ? persisted
            : mergePersistedHiddenFlags(current, persisted, isFeatureToggleFlag),
        );
        setSavedCoordinatorLevel(persistedLevel);
        setCoordinatorLevel(persistedLevel);
        if (latestCoordinatorRevisionRef.current === submittedCoordinatorRevision) {
          setDraftLevel(persistedLevel?.requested ?? "disabled");
          setResetDraft(false);
        }
        toast({ title: t("system:featureTogglesSaved"), variant: "success" });
      } catch (error) {
        // Publish any earlier successful writes without discarding edits the
        // operator made while this save was in flight.
        const recovered = await recoverSavedStateAfterFailure({
          submitted,
          submittedCoordinatorRevision,
          latestCoordinatorRevisionRef,
          setFlags,
          setSavedFlags,
          setCoordinatorLevel,
          setSavedCoordinatorLevel,
          setDraftLevel,
          setResetDraft,
        });
        if (!recovered) {
          setSavedFlags(persisted);
          setSavedCoordinatorLevel(persistedLevel);
        }
        toast({
          title: t("system:featureTogglesSaveFailed"),
          description: runtimeFlagsErrorMessage(error),
          variant: "error",
        });
        throw error;
      }
    },
    discard: () => {
      setFlags(savedFlags);
      setCoordinatorLevel(savedCoordinatorLevel);
      setDraftLevel(savedCoordinatorLevel?.requested ?? "disabled");
      setResetDraft(false);
    },
  });

  return {
    flags,
    savedFlags,
    coordinatorLevel,
    savedCoordinatorLevel,
    draftLevel,
    resetDraft,
    isLoadingFlags,
    isDirty,
    dependencyInvalid,
    reload,
    setOverride,
    selectLevel,
    resetCoordinator,
  };
}

type SavedStateRecovery = {
  submitted: RuntimeFlagState[];
  submittedCoordinatorRevision: string;
  latestCoordinatorRevisionRef: MutableRefObject<string>;
  setFlags: (update: (current: RuntimeFlagState[]) => RuntimeFlagState[]) => void;
  setSavedFlags: (flags: RuntimeFlagState[]) => void;
  setCoordinatorLevel: (level: CoordinatorLevelState | null) => void;
  setSavedCoordinatorLevel: (level: CoordinatorLevelState | null) => void;
  setDraftLevel: (level: CoordinatorLevel) => void;
  setResetDraft: (reset: boolean) => void;
};

async function recoverSavedStateAfterFailure(state: SavedStateRecovery): Promise<boolean> {
  const {
    submitted,
    submittedCoordinatorRevision,
    latestCoordinatorRevisionRef,
    setFlags,
    setSavedFlags,
    setCoordinatorLevel,
    setSavedCoordinatorLevel,
    setDraftLevel,
    setResetDraft,
  } = state;
  try {
    const res = await fetchRuntimeFlags();
    const level = res.coordinator_level ?? deriveCoordinatorLevelState(res.flags);
    setSavedFlags(res.flags);
    // Keep visible edits made while the save was in flight while refreshing
    // hidden installation controls so dependency checks use current server data.
    setFlags((current) =>
      current === submitted
        ? res.flags
        : mergePersistedHiddenFlags(current, res.flags, isFeatureToggleFlag),
    );
    setSavedCoordinatorLevel(level);
    setCoordinatorLevel(level);
    if (latestCoordinatorRevisionRef.current === submittedCoordinatorRevision) {
      setDraftLevel(level?.requested ?? "disabled");
      setResetDraft(false);
    }
    return true;
  } catch {
    return false;
  }
}

function nonCoordinatorFlagFingerprint(flags: RuntimeFlagState[]) {
  return flags.filter(isFeatureToggleFlag).map(({ key, override_value }) => [key, override_value]);
}

function BrowserDemoAction() {
  const { t } = useTranslation();
  return (
    <Button variant="outline" size="sm" asChild>
      <a href="/demo" target="_blank" rel="noopener noreferrer">
        <IconExternalLink className="mr-1 h-3.5 w-3.5" />
        {t("system:browserDemoOpen")}
      </a>
    </Button>
  );
}

function fetchRuntimeFlagsForReload(bootstrap: boolean): ReturnType<typeof fetchRuntimeFlags> {
  if (!bootstrap) return fetchRuntimeFlags();
  if (bootstrapRuntimeFlagsRequest === null) {
    bootstrapRuntimeFlagsRequest = fetchRuntimeFlags().finally(() => {
      bootstrapRuntimeFlagsRequest = null;
    });
  }
  return bootstrapRuntimeFlagsRequest;
}

export function FeatureTogglesEmptyState({
  isLoading,
  onRetry,
}: {
  isLoading: boolean;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (isLoading) {
    return (
      <Card>
        <CardContent className="flex items-center gap-2 py-6 text-sm text-muted-foreground">
          <Spinner className="size-4" />
          {t("system:featureTogglesLoading")}
        </CardContent>
      </Card>
    );
  }
  return (
    <Card>
      <CardContent className="py-6 text-sm text-muted-foreground">
        {t("system:featureTogglesLoadError")}
        <Button variant="link" className="h-auto px-1 cursor-pointer" onClick={onRetry}>
          {t("system:featureTogglesRetry")}
        </Button>
      </CardContent>
    </Card>
  );
}

export function RestartRequiredAlert({
  capability,
  restarting,
  onRestart,
}: {
  capability: RestartCapability | null | undefined;
  restarting: boolean;
  onRestart: () => void;
}) {
  const { t } = useTranslation();
  const loading = capability === undefined;
  const supported = !loading && capability?.supported === true;
  return (
    <Alert className="border-border/70 bg-muted/30">
      <IconRotateClockwise className="h-4 w-4 text-muted-foreground" />
      <AlertTitle className="flex items-center gap-2">
        {t("system:restartRequired")}
        {!loading && <RestartSupportInfo supported={supported} reason={capability?.reason} />}
      </AlertTitle>
      <AlertDescription className="flex flex-col gap-3 text-muted-foreground sm:flex-row sm:items-center sm:justify-between">
        <span>
          {t("system:restartPendingChanges")}
          {!loading && !supported && ` ${t("system:restartManualHint")}`}
        </span>
        {!loading && supported && (
          <Button
            onClick={onRestart}
            disabled={restarting}
            className="w-full cursor-pointer sm:w-auto"
          >
            <IconPower className="mr-1 h-3.5 w-3.5" />
            {t("system:restartAction")}
          </Button>
        )}
      </AlertDescription>
    </Alert>
  );
}

function RestartSupportInfo({
  supported,
  reason,
}: {
  supported: boolean;
  reason: string | undefined;
}) {
  const { t } = useTranslation();
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          aria-label={t("system:restartSupportDetails")}
          className="inline-flex h-6 w-6 cursor-help items-center justify-center rounded-md text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <IconInfoCircle className="h-4 w-4" />
        </button>
      </TooltipTrigger>
      <TooltipContent side="right" className="max-w-xs text-xs leading-relaxed">
        {restartSupportMessage(supported, reason, t)}
      </TooltipContent>
    </Tooltip>
  );
}

/** `reason`, when present, is the backend's own explanation and stays as sent. */
function restartSupportMessage(
  supported: boolean,
  reason: string | undefined,
  t: TFunction,
): string {
  if (supported) return t("system:restartSupportedHelp");
  return reason ?? t("system:restartUnsupportedHelp");
}

export function runtimeFlagsErrorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

function nextRequestSeq(seqRef: MutableRefObject<number>): number {
  seqRef.current += 1;
  return seqRef.current;
}
