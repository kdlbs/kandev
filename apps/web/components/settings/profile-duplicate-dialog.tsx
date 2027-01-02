"use client";

import { useRef, useState, type FormEvent } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";

import { duplicateAgentProfileAction, type DuplicateProfilePayload } from "@/app/actions/agents";
import type { PendingMcpConfig } from "@/app/settings/agents/[agentId]/profile-mcp-config-card";
import { useAgentModelConfig } from "@/app/settings/agents/[agentId]/profiles/[profileId]/use-agent-profile-settings";
import { normalizeServers } from "@/app/settings/agents/[agentId]/use-profile-mcp-config";
import { ProfileCapabilitiesSection } from "@/components/settings/profile-capabilities-row";
import { toProfileFormData } from "@/components/settings/profile-form-data";
import {
  useProfileFormModel,
  type ProfileFormData,
} from "@/components/settings/profile-form-fields";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsOperationError } from "@/components/settings/settings-error";
import { SettingsField } from "@/components/settings/settings-typography";
import { isHandledApiError } from "@/lib/api/client";
import type { Agent, AgentProfile } from "@/lib/types/http";

export type ProfileDuplicateDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  agent: Agent;
  /** The profile as the caller currently shows it, including unsaved edits. */
  source: AgentProfile;
  /** Unsaved edits of the source; they go to the copy only. */
  changes?: DuplicateProfilePayload["changes"];
  pendingMcp?: () => PendingMcpConfig | null;
  onDuplicated: (created: AgentProfile) => void;
  getReturnFocus?: () => HTMLElement | null;
};

/** The start values the dialog lets the user change for the copy. */
function pickedChanges(picked: Partial<ProfileFormData>) {
  const { model, mode, config_options, cli_flags } = picked;
  return {
    ...(cli_flags !== undefined && { cli_flags }),
    ...(model !== undefined && { model }),
    ...(mode !== undefined && { mode }),
    ...(config_options !== undefined && { config_options }),
  };
}

function mcpPayload(pending: PendingMcpConfig): DuplicateProfilePayload["mcp_config"] {
  if (pending.error) throw new Error(pending.error);
  return {
    enabled: pending.enabled,
    mcpServers: pending.servers.trim() ? normalizeServers(JSON.parse(pending.servers)) : {},
    meta: pending.meta,
  };
}

function useDuplicateSubmit(props: ProfileDuplicateDialogProps, name: string) {
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [nameMissing, setNameMissing] = useState(false);
  const inFlight = useRef(false);

  const submit = async (picked: Partial<ProfileFormData>) => {
    setNameMissing(!name.trim());
    if (!name.trim() || inFlight.current) return;
    inFlight.current = true;
    setSubmitting(true);
    setError(null);
    try {
      const pending = props.pendingMcp?.();
      const created = await duplicateAgentProfileAction(props.source.id, {
        changes: { ...props.changes, ...pickedChanges(picked), name: name.trim() },
        ...(pending && { mcp_config: mcpPayload(pending) }),
      });
      props.onOpenChange(false);
      props.onDuplicated(created);
    } catch (cause) {
      if (!isHandledApiError(cause)) {
        setError(cause instanceof Error ? cause.message : String(cause));
      }
    } finally {
      inFlight.current = false;
      setSubmitting(false);
    }
  };

  return { submit, submitting, error, nameMissing };
}

function StartFields({
  agent,
  source,
  picked,
  onPick,
}: {
  agent: Agent;
  source: AgentProfile;
  picked: Partial<ProfileFormData>;
  onPick: (patch: Partial<ProfileFormData>) => void;
}) {
  const { modelConfig, permissionSettings } = useAgentModelConfig(agent.name);
  const start = toProfileFormData(source, permissionSettings);
  const profile = { ...start, ...picked };
  const model = useProfileFormModel({
    agentName: agent.name,
    profile,
    baselineProfile: start,
    onChange: onPick,
    modelConfig,
    capabilityProfileId: source.id,
  });
  return (
    <ProfileCapabilitiesSection
      stacked
      isCompact={false}
      agentName={agent.name}
      profile={profile}
      onChange={onPick}
      modelConfig={modelConfig}
      result={model.capabilityResult}
      resolveConfigurationOptions={model.resolveConfigurationOptions}
      onConfigurationApply={model.applyConfiguration}
    />
  );
}

/** Name, start model and start mode for a copy of one profile. */
export function ProfileDuplicateDialog(props: ProfileDuplicateDialogProps) {
  const { open, onOpenChange, agent, source, changes, pendingMcp } = props;
  const { t } = useTranslation();
  const [name, setName] = useState(() => t("agents:duplicateDefaultName", { name: source.name }));
  const [picked, setPicked] = useState<Partial<ProfileFormData>>({});
  const { submit, submitting, error, nameMissing } = useDuplicateSubmit(props, name);
  const unsaved = Boolean(changes) || Boolean(pendingMcp?.());

  return (
    <SettingsDialog
      open={open}
      onOpenChange={(next) => {
        // Closing mid-request would let a second copy start from a new dialog.
        if (next || !submitting) onOpenChange(next);
      }}
      disableClose={submitting}
      title={t("agents:duplicateProfileNamed", { name: source.name })}
      contentTestId="profile-duplicate-dialog"
      getReturnFocus={props.getReturnFocus}
      onSubmit={(event: FormEvent) => {
        event.preventDefault();
        void submit(picked);
      }}
      error={
        error && (
          <SettingsOperationError title={t("agents:failedToDuplicateProfile")} cause={error} />
        )
      }
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => onOpenChange(false)}
            disabled={submitting}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="submit"
            className={settingsActionClassName("cursor-pointer")}
            disabled={submitting}
            aria-busy={submitting}
            data-testid="profile-duplicate-confirm"
          >
            {t("agents:createCopy")}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <SettingsField
          label={t("agents:profileName")}
          labelProps={{ htmlFor: "profile-duplicate-name" }}
          error={nameMissing ? t("agents:profileNameRequired") : undefined}
        >
          <Input
            id="profile-duplicate-name"
            className={settingsControlClassName("w-full")}
            value={name}
            onChange={(event) => setName(event.target.value)}
            onFocus={(event) => event.currentTarget.select()}
          />
        </SettingsField>
        <StartFields
          agent={agent}
          source={source}
          picked={picked}
          onPick={(patch) => setPicked((current) => ({ ...current, ...patch }))}
        />
        <p className="text-sm text-muted-foreground">
          {unsaved && `${t("agents:duplicateCopyNoteUnsaved")} `}
          {t("agents:duplicateCopyNote")}
        </p>
      </div>
    </SettingsDialog>
  );
}
