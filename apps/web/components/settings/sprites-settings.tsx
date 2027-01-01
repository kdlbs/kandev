"use client";

import { useRef, useState, useCallback } from "react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { CardContent, CardHeader, CardTitle, CardDescription } from "@kandev/ui/card";
import { Separator } from "@kandev/ui/separator";
import { IconTrash, IconTestPipe, IconLoader2, IconSparkles } from "@tabler/icons-react";
import { useSprites } from "@/hooks/domains/settings/use-sprites";
import { useAppStore } from "@/components/state-provider";
import { testSpritesConnection, destroySprites } from "@/lib/api/domains/sprites-api";
import type { SpritesInstance, SpritesTestResult } from "@/lib/types/http-sprites";
import { Trans, useTranslation } from "react-i18next";
import { GENERAL_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/preferences";
import { SettingsCard } from "./settings-card";
import { SpritesDestroyConfirmation } from "./sprites-destroy-confirmation";
import { TestResultDisplay } from "./profile-edit/sprites-api-key-card";
import { settingsActionClassName } from "./settings-control";

const SPRITES_TOKEN_ENV_VAR = "SPRITES_API_TOKEN";

export function SpritesConnectionCard({ secretId }: { secretId?: string }) {
  const { t } = useTranslation();
  const { status } = useSprites(secretId);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<SpritesTestResult | null>(null);

  const handleTest = useCallback(async () => {
    setTesting(true);
    setTestResult(null);
    try {
      const result = await testSpritesConnection(secretId);
      setTestResult(result);
    } catch {
      setTestResult({
        success: false,
        steps: [],
        total_duration_ms: 0,
        sprite_name: "",
        error: t("settings:failedToConnectToBackend"),
      });
    } finally {
      setTesting(false);
    }
  }, [secretId, t]);

  return (
    // `sprites-connection-card` is the pseudo-coverage oracle's render anchor for
    // this screen (e2e/tests/i18n/pseudo-coverage.spec.ts). Renaming it makes that
    // spec time out rather than silently scan an unrendered route.
    <SettingsCard
      discoveryTargetId={GENERAL_SETTINGS_TARGETS.spritesConnection}
      data-testid="sprites-connection-card"
    >
      <CardHeader>
        <div className="flex items-center justify-between">
          <div>
            <CardTitle className="flex items-center gap-2">
              <IconSparkles className="h-5 w-5" />
              {t("settings:connection")}
            </CardTitle>
            <CardDescription>
              {t("settings:spritesDevProvidesEphemeralCloudSandboxes")}
            </CardDescription>
          </div>
          <TokenBadge
            configured={status?.token_configured ?? false}
            connected={status?.connected ?? false}
          />
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="text-sm text-muted-foreground">
          {status?.token_configured ? (
            <p>
              {t("settings:apiTokenIsConfigured")}{" "}
              {status.connected
                ? t("settings:activeSprites", { count: status.instance_count })
                : t("settings:unableToConnect")}
            </p>
          ) : (
            <p>
              <Trans
                i18nKey="settings:configureSpritesApiToken"
                values={{ envVar: SPRITES_TOKEN_ENV_VAR }}
              >
                Configure a <code className="text-xs">{SPRITES_TOKEN_ENV_VAR}</code> environment
                variable in the executor profile, referencing a secret with your Sprites.dev API
                token.
              </Trans>
            </p>
          )}
        </div>
        <div className="flex items-center gap-3">
          <Button
            variant="outline"
            size="sm"
            onClick={handleTest}
            disabled={testing || !status?.token_configured}
            className="cursor-pointer"
          >
            {testing ? (
              <IconLoader2 className="mr-1.5 h-4 w-4 animate-spin" />
            ) : (
              <IconTestPipe className="mr-1.5 h-4 w-4" />
            )}
            {t("settings:testConnection")}
          </Button>
        </div>
        {testResult && <TestResultDisplay result={testResult} namespace="settings" />}
      </CardContent>
    </SettingsCard>
  );
}

function TokenBadge({ configured, connected }: { configured: boolean; connected: boolean }) {
  const { t } = useTranslation();
  if (!configured) {
    return <Badge variant="secondary">{t("settings:notConfigured")}</Badge>;
  }
  if (connected) {
    return (
      <Badge variant="default" className="bg-green-600">
        {t("settings:connected")}
      </Badge>
    );
  }
  return <Badge variant="destructive">{t("settings:disconnected")}</Badge>;
}

/** Remounts per token, so a confirmation or failure never outlives the token it belongs to. */
export function SpritesInstancesCard({ secretId }: { secretId?: string }) {
  return <TokenInstancesCard key={secretId ?? ""} secretId={secretId} />;
}

function TokenInstancesCard({ secretId }: { secretId?: string }) {
  const { instances, loading, loadFailed, retry } = useSprites(secretId);
  const actions = useSpritesDestroyActions(secretId);

  return (
    <SettingsCard
      discoveryTargetId={GENERAL_SETTINGS_TARGETS.spritesInstances}
      data-testid="sprites-instances-card"
    >
      <CardHeader>
        <InstancesCardHeader
          instances={instances}
          destroying={actions.destroying}
          onOpen={actions.openConfirmation}
        />
      </CardHeader>
      <CardContent>
        <InstancesContent
          loading={loading}
          loadFailed={loadFailed}
          onRetry={retry}
          instances={instances}
          destroying={actions.destroying}
          failures={actions.failures}
          onDestroy={(instance, anchor) =>
            actions.openConfirmation([instance.name], false, instance.in_use ? 1 : 0, anchor)
          }
        />
      </CardContent>
      {actions.confirmation && (
        <SpritesDestroyConfirmation
          names={actions.confirmation.names}
          bulk={actions.confirmation.bulk}
          inUseCount={actions.confirmation.inUseCount}
          open
          anchorRef={actions.anchorRef}
          onOpenChange={(open) => !open && actions.closeConfirmation()}
          onCancel={actions.closeConfirmation}
          onConfirm={actions.handleConfirm}
        />
      )}
    </SettingsCard>
  );
}

type OpenDestroyConfirmation = (
  names: string[],
  bulk: boolean,
  inUseCount: number,
  anchor?: HTMLElement,
) => void;

type DestroyConfirmationState = {
  names: string[];
  bulk: boolean;
  inUseCount: number;
};

function InstancesCardHeader({
  instances,
  destroying,
  onOpen,
}: {
  instances: SpritesInstance[];
  destroying: boolean;
  onOpen: OpenDestroyConfirmation;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center justify-between">
      <div>
        <CardTitle>{t("settings:runningSprites")}</CardTitle>
        <CardDescription>{t("settings:activeKandevSpritesSpritesAreDestroyed")}</CardDescription>
      </div>
      {instances.length > 0 && (
        <Button
          variant="destructive"
          onClick={(event) =>
            onOpen(
              instances.map((instance) => instance.name),
              true,
              instances.filter((instance) => instance.in_use).length,
              event.currentTarget,
            )
          }
          disabled={destroying}
          data-testid="sprites-destroy-all"
          className={settingsActionClassName("cursor-pointer")}
        >
          {destroying ? (
            <IconLoader2 className="mr-1.5 h-4 w-4 animate-spin" />
          ) : (
            <IconTrash className="mr-1.5 h-4 w-4" />
          )}
          {t("settings:destroyAll")}
        </Button>
      )}
    </div>
  );
}

function useSpritesDestroyActions(secretId?: string) {
  const { t } = useTranslation();
  const removeSpritesInstance = useAppStore((state) => state.removeSpritesInstance);
  const anchorRef = useRef<HTMLElement | null>(null);
  const [destroying, setDestroying] = useState(false);
  const [failures, setFailures] = useState<Record<string, string>>({});
  const [confirmation, setConfirmation] = useState<DestroyConfirmationState | null>(null);

  const openConfirmation: OpenDestroyConfirmation = useCallback(
    (names, bulk, inUseCount, anchor) => {
      anchorRef.current = anchor ?? null;
      setConfirmation({ names: [...names], bulk, inUseCount });
    },
    [],
  );

  const handleConfirm = useCallback(async () => {
    const names = confirmation?.names;
    if (!names?.length) return;
    setConfirmation(null);
    setDestroying(true);
    setFailures((current) =>
      Object.fromEntries(Object.entries(current).filter(([name]) => !names.includes(name))),
    );
    try {
      const { results } = await destroySprites(names, secretId);
      for (const result of results) {
        if (result.destroyed) {
          removeSpritesInstance(result.name, secretId);
        } else {
          setFailures((current) => ({
            ...current,
            [result.name]: result.reason ?? t("settings:spritesDestroyFailedFallback"),
          }));
        }
      }
    } catch {
      for (const name of names) {
        setFailures((current) => ({
          ...current,
          [name]: t("settings:spritesDestroyFailedFallback"),
        }));
      }
    } finally {
      setDestroying(false);
    }
  }, [confirmation, removeSpritesInstance, secretId, t]);

  return {
    destroying,
    failures,
    confirmation,
    anchorRef,
    openConfirmation,
    closeConfirmation: () => setConfirmation(null),
    handleConfirm,
  };
}

function ListLoadError({ retrying, onRetry }: { retrying: boolean; onRetry: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 py-2">
      <p role="status" data-testid="sprites-list-error" className="text-sm text-destructive">
        {t("settings:spritesListFailed")}
      </p>
      <Button
        variant="outline"
        onClick={onRetry}
        disabled={retrying}
        data-testid="sprites-list-retry"
        className={settingsActionClassName("cursor-pointer")}
      >
        {retrying && <IconLoader2 className="mr-1.5 h-4 w-4 animate-spin" />}
        {t("settings:spritesListRetry")}
      </Button>
    </div>
  );
}

function InstancesContent({
  loading,
  loadFailed,
  onRetry,
  instances,
  destroying,
  failures,
  onDestroy,
}: {
  loading: boolean;
  loadFailed: boolean;
  onRetry: () => void;
  instances: SpritesInstance[];
  destroying: boolean;
  failures: Record<string, string>;
  onDestroy: (instance: SpritesInstance, anchor: HTMLElement) => void;
}) {
  const { t } = useTranslation();
  if (loadFailed) return <ListLoadError retrying={loading} onRetry={onRetry} />;
  if (loading) {
    return (
      <div className="flex items-center gap-2 text-sm text-muted-foreground py-4">
        <IconLoader2 className="h-4 w-4 animate-spin" />
        {t("settings:loading")}
      </div>
    );
  }
  if (instances.length === 0) {
    return <p className="text-sm text-muted-foreground py-4">{t("settings:noActiveSprites")}</p>;
  }
  return (
    <div className="divide-y rounded-md border" data-testid="sprites-instance-list">
      {instances.map((inst) => (
        <div
          key={inst.name}
          data-testid="sprites-instance-row"
          data-sprite-name={inst.name}
          className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2 p-3 sm:grid-cols-[minmax(0,1fr)_auto_auto_auto_auto]"
        >
          <div className="min-w-0 font-mono text-sm [overflow-wrap:anywhere]">
            <span className="block">{inst.name}</span>
            {failures[inst.name] && (
              <span
                role="status"
                data-testid="sprites-destroy-error"
                className="mt-1 block max-w-[32rem] font-sans text-xs text-destructive [overflow-wrap:anywhere]"
              >
                {t("settings:spritesDestroyFailed", { reason: failures[inst.name] })}
              </span>
            )}
          </div>
          <div className="flex min-w-0 items-center gap-2">
            <HealthBadge status={inst.health_status} />
          </div>
          <span className="text-sm text-muted-foreground">{formatUptime(inst.uptime_seconds)}</span>
          <span>
            {inst.in_use ? (
              <Badge variant="secondary" data-testid="sprite-in-use">
                {t("settings:inUse")}
              </Badge>
            ) : (
              <span className="text-sm text-muted-foreground">{t("settings:notInUse")}</span>
            )}
          </span>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("settings:destroySpriteNamed", { name: inst.name })}
            data-testid="sprites-destroy-one"
            onClick={(event) => onDestroy(inst, event.currentTarget)}
            disabled={destroying}
            className="cursor-pointer"
          >
            {destroying ? (
              <IconLoader2 className="h-4 w-4 animate-spin" />
            ) : (
              <IconTrash className="h-4 w-4" />
            )}
          </Button>
        </div>
      ))}
    </div>
  );
}

/**
 * Health status arrives from the backend as a sentinel and is switched on below,
 * so it is never translated — only the rendered label is, via a per-status key.
 *
 * The backend lower-cases whatever Sprites.dev reports and does not constrain it
 * (`NormalizeSpriteStatus`), so a status outside this map is possible; those keep
 * the previous capitalize-the-sentinel rendering rather than showing raw
 * lowercase.
 */
const HEALTH_STATUS_LABEL_KEYS: Record<string, string> = {
  running: "settings:spriteHealthRunning",
  cold: "settings:spriteHealthCold",
  starting: "settings:spriteHealthStarting",
  stopped: "settings:spriteHealthStopped",
  stopping: "settings:spriteHealthStopping",
  failed: "settings:spriteHealthFailed",
  healthy: "settings:spriteHealthHealthy",
  unhealthy: "settings:spriteHealthUnhealthy",
  unknown: "settings:spriteHealthUnknown",
};

function HealthBadge({ status }: { status: string }) {
  const { t } = useTranslation();
  const labelKey = HEALTH_STATUS_LABEL_KEYS[status];
  const label = labelKey ? t(labelKey) : status.charAt(0).toUpperCase() + status.slice(1);
  switch (status) {
    case "running":
      return (
        <Badge variant="default" className="bg-green-600">
          {label}
        </Badge>
      );
    case "cold":
      return (
        <Badge variant="secondary" className="bg-blue-600 text-white">
          {label}
        </Badge>
      );
    case "starting":
      return <Badge variant="secondary">{label}</Badge>;
    case "stopped":
    case "stopping":
    case "failed":
      return <Badge variant="destructive">{label}</Badge>;
    default:
      return <Badge variant="secondary">{label}</Badge>;
  }
}

function formatUptime(seconds: number): string {
  if (seconds < 60) return `${seconds}s`;
  const mins = Math.floor(seconds / 60);
  if (mins < 60) return `${mins}m`;
  const hours = Math.floor(mins / 60);
  const remainMins = mins % 60;
  return `${hours}h ${remainMins}m`;
}

export function SpritesSettings() {
  const { t } = useTranslation();
  return (
    <div className="space-y-8">
      <div>
        {/* Brand noun — not translatable copy (docs/i18n.md, "Do not translate"). */}
        <h2 className="text-2xl font-bold">Sprites.dev</h2>
        <p className="text-sm text-muted-foreground mt-1">
          {t("settings:manageSpritesDevRemoteSandboxIntegration")}
        </p>
      </div>
      <Separator />
      <div className="space-y-6">
        <SpritesConnectionCard />
        <SpritesInstancesCard />
      </div>
    </div>
  );
}
