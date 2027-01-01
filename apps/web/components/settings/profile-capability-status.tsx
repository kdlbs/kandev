import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { IconAlertCircle, IconAlertTriangle, IconRefresh } from "@tabler/icons-react";
import { Spinner } from "@kandev/ui/spinner";
import { Button } from "@kandev/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import type { ModelConfig } from "@/lib/types/http";
import type { ProfileDiscoveryStatus } from "@/hooks/domains/settings/use-profile-model-capabilities";

export type ProfileFieldState = "loading" | "failed";

export function ProfileFieldPreview({
  state,
  value,
}: {
  state: ProfileFieldState;
  value?: string;
}) {
  const { t } = useTranslation();
  return (
    <>
      {value && (
        <span className="min-w-0 truncate" title={value}>
          {value}
        </span>
      )}
      {!value && state === "loading" && (
        <span
          aria-hidden="true"
          className="h-2.5 w-28 min-w-0 animate-pulse rounded bg-muted-foreground/25 motion-reduce:animate-none"
          data-slot="skeleton"
        />
      )}
      {!value && state === "failed" && <span className="truncate">{t("agents:unavailable")}</span>}
      {state === "loading" ? (
        <span
          aria-hidden="true"
          className="ml-auto inline-flex shrink-0 items-center gap-1.5 text-xs text-primary dark:text-indigo-300"
        >
          {t("agents:checkingOptions")}
          <Spinner className="size-3.5 motion-reduce:animate-none" />
        </span>
      ) : (
        <IconAlertTriangle
          className="ml-auto size-4 shrink-0 text-amber-700 dark:text-amber-300"
          aria-hidden="true"
        />
      )}
    </>
  );
}

const CAPABILITY_STATUS_KEYS: Record<string, string> = {
  probing: "agents:capabilityProbing",
  auth_required: "agents:capabilityAuthRequired",
  not_installed: "agents:capabilityNotInstalled",
  failed: "agents:capabilityProbeFailed",
  loading: "agents:capabilityProbing",
  stale: "agents:profileCapabilitiesStale",
  ready: "agents:profileCapabilitiesReady",
};

function capabilityStatusMessage(
  t: TFunction,
  status: ModelConfig["status"] | ProfileDiscoveryStatus,
  reasonCode?: string,
): string | null {
  if (status === "failed" && reasonCode === "policy_unverified") {
    return t("agents:copilotPluginPolicyProbeRecovery");
  }
  const key = status ? CAPABILITY_STATUS_KEYS[status] : undefined;
  return key ? t(key) : null;
}

export function CapabilityStatusMessage({
  status,
  reasonCode,
}: {
  status: ModelConfig["status"] | ProfileDiscoveryStatus;
  reasonCode?: string;
}) {
  const { t } = useTranslation();
  const msg = capabilityStatusMessage(t, status, reasonCode);
  if (!msg) return null;
  return (
    <p
      data-testid="profile-capability-status"
      data-status={status}
      className="text-xs text-muted-foreground"
    >
      {msg}
    </p>
  );
}

export function RefreshCapabilitiesButton({
  onRefresh,
  isLoading,
  error,
}: {
  onRefresh: () => Promise<void>;
  isLoading: boolean;
  error: string | null;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-1.5 shrink-0">
      <Tooltip>
        <TooltipTrigger asChild>
          <span tabIndex={isLoading ? 0 : -1} className="inline-flex">
            <Button
              type="button"
              variant="outline"
              size="icon"
              onClick={onRefresh}
              disabled={isLoading}
              aria-label={t("agents:refreshCapabilities")}
              data-testid="profile-refresh-capabilities"
              className="cursor-pointer shrink-0"
            >
              <IconRefresh className={`h-4 w-4 ${isLoading ? "animate-spin" : ""}`} />
            </Button>
          </span>
        </TooltipTrigger>
        <TooltipContent>
          <p>{t("agents:refreshCapabilitiesTooltip")}</p>
        </TooltipContent>
      </Tooltip>
      {error && (
        <Tooltip>
          <TooltipTrigger asChild>
            <div className="flex items-center">
              <IconAlertCircle className="h-4 w-4 text-amber-500" />
            </div>
          </TooltipTrigger>
          <TooltipContent>
            <p className="max-w-xs">{t("agents:failedToRefresh", { error })}</p>
          </TooltipContent>
        </Tooltip>
      )}
    </div>
  );
}
