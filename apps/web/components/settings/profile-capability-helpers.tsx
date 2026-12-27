import { Trans, useTranslation } from "react-i18next";
import { useEffect, useRef } from "react";
import { IconTerminal2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@kandev/ui/dialog";
import { useProfileModelCapabilities } from "@/hooks/domains/settings/use-profile-model-capabilities";
import { modelConfigOptions } from "@/components/settings/profile-model-config";
import type { CommandEntry, ModeEntry, ModelConfig, ModelEntry } from "@/lib/types/http";
import type { ProfileLaunchSettingsRequest } from "@/lib/types/http";
import type { ProfileFormData } from "./profile-model-fields";

type ProfileFormCapabilitySelection = {
  model: string;
  mode: string;
  provider_kind?: string;
  config_options?: Record<string, string>;
  env_vars?: ProfileLaunchSettingsRequest["env_vars"];
  cli_flags?: ProfileLaunchSettingsRequest["cli_flags"];
  command_prefix?: string;
  copilot_selected_plugins?: string[];
};

type ProfileCapabilityContext = {
  profileId?: string;
  savedLaunchSettings?: ProfileLaunchSettingsRequest;
};

type ProfileFormCapabilityOptions = ProfileCapabilityContext & {
  onPendingChange?: (pending: boolean) => void;
  /** Receives the account's model list once verified, otherwise null. */
  onCatalogChange?: (models: ModelEntry[] | null) => void;
};

export function useProfileFormCapabilities(
  agentName: string,
  profile: ProfileFormCapabilitySelection,
  modelConfig: ModelConfig,
  onChange: (patch: { config_options: Record<string, string> }) => void,
  options: ProfileFormCapabilityOptions = {},
) {
  const { onPendingChange, onCatalogChange, ...context } = options;
  const result = useProfileModelCapabilities(agentName, profile, modelConfig, onChange, {
    ...context,
    skipCapabilityProbe: profile.provider_kind === "openai_compatible",
  });

  useEffect(() => {
    onPendingChange?.(result.isConfigResolutionPending);
  }, [onPendingChange, result.isConfigResolutionPending]);

  const { models } = result.capabilities;
  const verifiedModels = result.discoveryState === "ready" && models.length > 0 ? models : null;
  useEffect(() => {
    onCatalogChange?.(verifiedModels);
  }, [onCatalogChange, verifiedModels]);

  // A migration draft has no saved profile ID to trigger saved-profile auto-probe,
  // so probe the account once on mount to match the source model automatically.
  const autoProbedDraft = useRef(false);
  const needsDraftProbe = Boolean(onCatalogChange) && !context.profileId;
  useEffect(() => {
    if (!needsDraftProbe || autoProbedDraft.current || result.discoveryState !== "stale") return;
    autoProbedDraft.current = true;
    void result.refresh();
  }, [needsDraftProbe, result.discoveryState, result.refresh]);

  return {
    ...result,
    configOptions: modelConfigOptions(
      result.configOptions ? { ...modelConfig, config_options: result.configOptions } : modelConfig,
    ),
  };
}

// An example slash command the user types verbatim — an identifier, not copy.
const EXAMPLE_COMMAND = "/init";

export function CommandsButton({ commands }: { commands: CommandEntry[] }) {
  const { t } = useTranslation();
  if (commands.length === 0) return null;
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="h-7 max-w-full cursor-pointer whitespace-normal max-md:min-h-[44px] [@media(pointer:coarse)]:min-h-[44px]"
          data-testid="profile-commands-button"
        >
          <IconTerminal2 className="mr-2 h-4 w-4" />
          {t("agents:availableCommandsCount", { count: commands.length })}
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("agents:availableSlashCommands")}</DialogTitle>
          <DialogDescription>
            <Trans
              i18nKey="agents:availableSlashCommandsHelp"
              values={{ example: EXAMPLE_COMMAND }}
            >
              <code />
            </Trans>
          </DialogDescription>
        </DialogHeader>
        <div className="max-h-[60vh] overflow-y-auto space-y-2">
          {commands.map((command) => (
            <div key={command.name} className="rounded-md border p-3">
              <code className="text-sm font-semibold">/{command.name}</code>
              {command.description && (
                <p className="text-xs text-muted-foreground mt-1">{command.description}</p>
              )}
            </div>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  );
}

export function findActiveMode(
  modes: ModeEntry[],
  selectedMode: string,
  currentModeId?: string,
): ModeEntry | undefined {
  if (modes.length === 0) return undefined;
  const modeId = selectedMode || currentModeId || modes[0]?.id;
  return modes.find((mode) => mode.id === modeId);
}

export function profileModelIsDirty(profile: ProfileFormData, baseline?: ProfileFormData): boolean {
  if (!baseline) return false;
  return (
    profile.model !== baseline.model ||
    JSON.stringify(profile.config_options ?? {}) !== JSON.stringify(baseline.config_options ?? {})
  );
}

export function profileFallbackModelIsDirty(
  profile: ProfileFormData,
  baseline?: ProfileFormData,
): boolean {
  return Boolean(baseline && (profile.fallback_model ?? "") !== (baseline.fallback_model ?? ""));
}

export function profileAutoFallbackIsDirty(
  profile: ProfileFormData,
  baseline?: ProfileFormData,
): boolean {
  return Boolean(
    baseline && (profile.auto_fallback ?? false) !== (baseline.auto_fallback ?? false),
  );
}

export function profileRequireExactModelIsDirty(
  profile: ProfileFormData,
  baseline?: ProfileFormData,
): boolean {
  return Boolean(
    baseline && (profile.require_exact_model ?? false) !== (baseline.require_exact_model ?? false),
  );
}

export function profileModeIsDirty(profile: ProfileFormData, baseline?: ProfileFormData): boolean {
  return Boolean(baseline && profile.mode !== baseline.mode);
}
