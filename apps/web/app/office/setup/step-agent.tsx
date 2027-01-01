"use client";

import { useState } from "react";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Badge } from "@kandev/ui/badge";
import { useAppStore } from "@/components/state-provider";
import { AgentSelector } from "@/components/task-create-dialog-selectors";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";
import { Combobox, type ComboboxOption } from "@/components/combobox";
import { getExecutorIcon } from "@/lib/executor-icons";
import {
  CreateProfileButton,
  CreateProfilePanel,
  useSelectableProfileOptions,
} from "./agent-profile-setup-controls";
import { useTranslation } from "react-i18next";
import { controlSizingClassName } from "@kandev/ui/control-sizing";

type ProfileSelectOption = ReturnType<typeof useSelectableProfileOptions>["profileOptions"][number];

type StepAgentProps = {
  agentName: string;
  agentProfileId: string;
  executorPreference: string;
  agentProfiles: AgentProfileOption[];
  onChange: (patch: {
    agentName?: string;
    agentProfileId?: string;
    executorPreference?: string;
  }) => void;
  onAgentProfilesChange?: (profiles: AgentProfileOption[]) => void;
};

// Fallback used only when meta has not been hydrated yet (graceful degradation).
// Catalog keys, not copy — module scope freezes a `t()` at the boot locale. The
// `id`s are the persisted executor-type values.
const FALLBACK_EXECUTOR_OPTIONS = [
  {
    id: "local_pc",
    labelKey: "office:localStandalone",
    descriptionKey: "office:runOnHostMachine",
  },
  {
    id: "local_docker",
    labelKey: "office:localDocker",
    descriptionKey: "office:runInALocalDockerContainer",
  },
  {
    id: "sprites",
    labelKey: "office:spritesRemoteSandbox",
    descriptionKey: "office:runInASpritesCloudEnvironment",
  },
];

export function StepAgent({
  agentName,
  agentProfileId,
  executorPreference,
  agentProfiles,
  onChange,
  onAgentProfilesChange,
}: StepAgentProps) {
  const { t } = useTranslation();
  const meta = useAppStore((s) => s.office.meta);
  const executorOptions =
    meta?.executorTypes ??
    FALLBACK_EXECUTOR_OPTIONS.map((o) => ({
      id: o.id,
      label: t(o.labelKey),
      description: t(o.descriptionKey),
    }));
  const settingsAgents = useAppStore((s) => s.settingsAgents.items);
  const setAgentProfiles = useAppStore((s) => s.setAgentProfiles);

  const { sortedProfiles, profileOptions } = useSelectableProfileOptions(agentProfiles);

  const selectedProfile = sortedProfiles.find((p) => p.id === agentProfileId);
  const [showCreate, setShowCreate] = useState(profileOptions.length === 0);

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-semibold">{t("office:createYourCoordinatorAgent")}</h2>
        <p className="text-sm text-muted-foreground mt-1">
          {t("office:theCoordinatorManagesOtherAgentsDelegates")}
        </p>
      </div>
      <div className="space-y-4">
        <div>
          <Label htmlFor="agent-name">{t("office:agentName")}</Label>
          <Input
            id="agent-name"
            value={agentName}
            onChange={(e) => onChange({ agentName: e.target.value })}
            placeholder="CEO"
            className="mt-1"
            autoFocus
          />
        </div>
        <div>
          <ProfileSelectorSection
            showCreate={showCreate}
            profileOptions={profileOptions}
            agentProfileId={agentProfileId}
            selectedProfile={selectedProfile}
            onChange={onChange}
            onCreateClick={() => setShowCreate(true)}
          />
          {showCreate && (
            <CreateProfilePanel
              settingsAgents={settingsAgents}
              wizardProfiles={agentProfiles}
              canCancel={profileOptions.length > 0}
              setAgentProfiles={setAgentProfiles}
              onAgentProfilesChange={onAgentProfilesChange}
              onProfileSaved={(profileId) => onChange({ agentProfileId: profileId })}
              onClose={() => setShowCreate(false)}
            />
          )}
        </div>
        <ExecutorSelector
          value={executorPreference}
          options={executorOptions}
          onChange={(v) => onChange({ executorPreference: v })}
        />
      </div>
    </div>
  );
}

function ProfileSelectorSection({
  showCreate,
  profileOptions,
  agentProfileId,
  selectedProfile,
  onChange,
  onCreateClick,
}: {
  showCreate: boolean;
  profileOptions: ProfileSelectOption[];
  agentProfileId: string;
  selectedProfile: AgentProfileOption | undefined;
  onChange: StepAgentProps["onChange"];
  onCreateClick: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Label>{t("office:cliAgentProfile")}</Label>
      {!showCreate && (
        <AgentSelector
          options={profileOptions}
          value={agentProfileId}
          onValueChange={(v) => onChange({ agentProfileId: v })}
          disabled={profileOptions.length === 0}
          placeholder={t("office:selectAnAgentProfile")}
          triggerClassName={controlSizingClassName(
            "standard",
            "mt-1 border border-input rounded-md px-3",
          )}
        />
      )}
      {!showCreate && (
        <ProfilePickerHint
          hasProfiles={profileOptions.length > 0}
          selected={selectedProfile}
          onCreateClick={onCreateClick}
        />
      )}
    </>
  );
}

function ProfilePickerHint({
  hasProfiles,
  selected,
  onCreateClick,
}: {
  hasProfiles: boolean;
  selected: AgentProfileOption | undefined;
  onCreateClick: () => void;
}) {
  const { t } = useTranslation();
  if (!hasProfiles) {
    return (
      <div className="mt-2 text-xs text-muted-foreground space-y-1">
        <p>{t("office:noCliAgentProfilesAvailableYet")}</p>
        <CreateProfileButton hasProfiles={false} onCreateClick={onCreateClick} />
      </div>
    );
  }
  return (
    <div className="mt-2 space-y-2 text-xs text-muted-foreground">
      {selected ? (
        <div className="flex items-center gap-2 flex-wrap">
          <Badge variant="secondary">{selected.agent_name}</Badge>
          {selected.cli_passthrough ? (
            <Badge variant="outline">{t("common:cliPassthrough")}</Badge>
          ) : null}
        </div>
      ) : (
        <p>{t("office:picksTheCliClientModelMode")}</p>
      )}
      <CreateProfileButton hasProfiles={hasProfiles} onCreateClick={onCreateClick} />
    </div>
  );
}

// Maps onboarding executor-preference IDs to the icon catalog keys in
// `lib/executor-icons.ts` (which uses runtime executor type names).
const EXECUTOR_ICON_TYPE: Record<string, string> = {
  local_pc: "local",
  local_docker: "local_docker",
  remote_docker: "remote_docker",
  sprites: "sprites",
};

function ExecutorSelector({
  value,
  options,
  onChange,
}: {
  value: string;
  options: { id: string; label: string; description: string }[];
  onChange: (v: string) => void;
}) {
  const { t } = useTranslation();
  const current = value || "local_pc";
  const selected = options.find((o) => o.id === current);
  const comboOptions: ComboboxOption[] = options.map((opt) => {
    const Icon = getExecutorIcon(EXECUTOR_ICON_TYPE[opt.id] ?? "local");
    const disabled = opt.id !== "local_pc";
    return {
      value: opt.id,
      label: opt.label,
      description: opt.description,
      disabled,
      disabledReason: disabled ? t("office:comingSoonOnlyLocalIsSupported") : undefined,
      renderLabel: () => (
        <span className="flex min-w-0 flex-1 items-center gap-2">
          <Icon className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
          <span className="truncate">{opt.label}</span>
        </span>
      ),
    };
  });
  return (
    <div>
      <Label>{t("office:executorPreference")}</Label>
      <Combobox
        options={comboOptions}
        value={current}
        onValueChange={onChange}
        placeholder={t("office:selectExecutor")}
        showSearch={false}
        triggerClassName={controlSizingClassName(
          "standard",
          "mt-1 border border-input rounded-md px-3",
        )}
      />
      {selected ? (
        <p className="text-xs text-muted-foreground mt-1">{selected.description}</p>
      ) : null}
    </div>
  );
}
