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
import { useKandevRestart } from "@/hooks/domains/system/use-kandev-restart";
import { isBrowserDemoDevRouteAvailable } from "@/lib/browser-demo/mode";
import { isDebugUI } from "@/lib/config";
import { fetchRuntimeFlags, updateRuntimeFlag } from "@/lib/api/domains/runtime-flags-api";
import type { TFunction } from "i18next";
import type { RuntimeFlagState } from "@/lib/types/runtime-flags";
import type { RestartCapability } from "@/lib/types/system";
import { FeatureToggleCard } from "./feature-toggle-card";
import { RestartProgressDialog } from "./restart-progress-dialog";
import { useSettingsSaveContributor } from "../settings-save-provider";

type Props = {
  initialFlags: RuntimeFlagState[];
  restartCapability: RestartCapability | null | undefined;
  browserDemoAvailable?: boolean;
};

let bootstrapRuntimeFlagsRequest: ReturnType<typeof fetchRuntimeFlags> | null = null;

const AUTH_FLAG_KEY = "features.auth";
const ORGANIZATIONS_FLAG_KEY = "features.multiTenancy";

export function FeatureTogglesSettings({
  initialFlags,
  restartCapability,
  browserDemoAvailable = isBrowserDemoDevRouteAvailable() && isDebugUI(),
}: Props) {
  const { flags, savedFlags, isLoadingFlags, isDirty, dependencyInvalid, reload, setOverride } =
    useRuntimeFlagsDraft(initialFlags);
  const { t } = useTranslation();
  const pendingRestart = useMemo(
    () => flags.some((flag) => flag.requires_restart_to_apply),
    [flags],
  );
  const savedFlagsByKey = useMemo(
    () => new Map(savedFlags.map((flag) => [flag.key, flag])),
    [savedFlags],
  );
  const onRestartComplete = useCallback(() => void reload(), [reload]);
  const restart = useKandevRestart({ onComplete: onRestartComplete });
  const dependencyNotice = dependencyInvalid
    ? t("system:featureToggleOrganizationRequiresAuth")
    : undefined;

  return (
    <div className="space-y-4" data-testid="feature-toggles-settings">
      {pendingRestart && (
        <RestartRequiredAlert
          capability={restartCapability}
          restarting={restart.isRestarting || isDirty}
          onRestart={() => void restart.start()}
        />
      )}
      {flags.map((flag) => (
        <FeatureToggleCard
          key={flag.key}
          flag={flag}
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

function useRuntimeFlagsDraft(initialFlags: RuntimeFlagState[]) {
  const { t } = useTranslation();
  const [flags, setFlags] = useState(initialFlags);
  const [savedFlags, setSavedFlags] = useState(initialFlags);
  const [isLoadingFlags, setIsLoadingFlags] = useState(initialFlags.length === 0);
  const requestSeqRef = useRef(0);
  const attemptedEmptyInitialReloadRef = useRef(false);
  const { toast } = useToast();

  const reload = useCallback(
    async (options?: { bootstrap?: boolean }) => {
      const seq = nextRequestSeq(requestSeqRef);
      setIsLoadingFlags(true);
      try {
        const res = await fetchRuntimeFlagsForReload(options?.bootstrap === true);
        if (seq === requestSeqRef.current) {
          setFlags(res.flags);
          setSavedFlags(res.flags);
        }
      } catch (err) {
        toast({
          title: t("system:featureTogglesLoadFailed"),
          description: errorMessage(err),
          variant: "error",
        });
      } finally {
        if (seq === requestSeqRef.current) {
          setIsLoadingFlags(false);
        }
      }
    },
    [toast, t],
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

  const revision = JSON.stringify(flags.map(({ key, override_value }) => [key, override_value]));
  const savedRevision = JSON.stringify(
    savedFlags.map(({ key, override_value }) => [key, override_value]),
  );
  const isDirty = revision !== savedRevision;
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
      const changed = submitted.filter((flag) => {
        const saved = savedFlags.find((candidate) => candidate.key === flag.key);
        return saved?.override_value !== flag.override_value;
      });
      let persisted = savedFlags;
      try {
        for (const flag of orderChangedFlags(changed, submitted)) {
          const response = await updateRuntimeFlag(flag.key, flag.override_value);
          persisted = response.flags;
        }
        setSavedFlags(persisted);
        setFlags((current) => (current === submitted ? persisted : current));
        toast({ title: t("system:featureTogglesSaved"), variant: "success" });
      } catch (error) {
        // Publish any earlier successful writes without discarding edits the
        // operator made while this save was in flight.
        const recovered = await recoverSavedFlagsAfterFailure(submitted, setFlags, setSavedFlags);
        if (!recovered) setSavedFlags(persisted);
        toast({
          title: t("system:featureTogglesSaveFailed"),
          description: errorMessage(error),
          variant: "error",
        });
        throw error;
      }
    },
    discard: () => setFlags(savedFlags),
  });

  return { flags, savedFlags, isLoadingFlags, isDirty, dependencyInvalid, reload, setOverride };
}

async function recoverSavedFlagsAfterFailure(
  submitted: RuntimeFlagState[],
  setFlags: (update: (current: RuntimeFlagState[]) => RuntimeFlagState[]) => void,
  setSavedFlags: (flags: RuntimeFlagState[]) => void,
): Promise<boolean> {
  try {
    const res = await fetchRuntimeFlags();
    setSavedFlags(res.flags);
    // Keep edits made while the save was in flight. Only replace the draft
    // when it still matches the submitted snapshot.
    setFlags((current) => (current === submitted ? res.flags : current));
    return true;
  } catch {
    return false;
  }
}

export function organizationDependencyMissing(flags: RuntimeFlagState[]): boolean {
  const auth = flags.find((flag) => flag.key === AUTH_FLAG_KEY);
  const organizations = flags.find((flag) => flag.key === ORGANIZATIONS_FLAG_KEY);
  return organizations?.effective_value === true && auth?.effective_value !== true;
}

/** Authentication is enabled before organizations and disabled after them. */
export function orderChangedFlags(
  changed: RuntimeFlagState[],
  flags: RuntimeFlagState[],
): RuntimeFlagState[] {
  const auth = changed.find((flag) => flag.key === AUTH_FLAG_KEY);
  const organizations = changed.find((flag) => flag.key === ORGANIZATIONS_FLAG_KEY);
  if (!auth || !organizations) return changed;
  const enabling = flags.find((flag) => flag.key === AUTH_FLAG_KEY)?.effective_value === true;
  const priority = (flag: RuntimeFlagState) => {
    if (flag.key === AUTH_FLAG_KEY) return enabling ? 0 : 1;
    if (flag.key === ORGANIZATIONS_FLAG_KEY) return enabling ? 1 : 0;
    return 2;
  };
  return changed
    .map((flag, index) => ({ flag, index }))
    .sort((left, right) => priority(left.flag) - priority(right.flag) || left.index - right.index)
    .map(({ flag }) => flag);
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

function FeatureTogglesEmptyState({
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

function RestartRequiredAlert({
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

function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

function nextRequestSeq(seqRef: MutableRefObject<number>): number {
  seqRef.current += 1;
  return seqRef.current;
}
