"use client";

import { useTranslation } from "react-i18next";

import { ProfileMcpConfigCard } from "@/app/settings/agents/[agentId]/profile-mcp-config-card";
import { CustomCLIFlagsCard } from "@/components/settings/cli-flags-field";
import { CursorMcpProfileSelection } from "@/components/settings/cursor-mcp-profile-selection";
import {
  areEnvVarsEqual,
  ProfileEnvVarsSection,
} from "@/components/settings/profile-edit/profile-env-vars-section";
import {
  areStringSetsEqual,
  isProviderConfigDirty,
} from "@/components/settings/agent-profile-dirty";
import { ProviderSection } from "@/components/settings/profile-edit/provider-section";
import { SettingsDisclosureRow } from "@/components/settings/settings-disclosure-row";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { ComponentProps } from "react";

type LaunchRowsProps = {
  mcp: ComponentProps<typeof ProfileMcpConfigCard>;
  cursorMcp?: ComponentProps<typeof CursorMcpProfileSelection>;
  flags: ComponentProps<typeof CustomCLIFlagsCard>;
  provider: ComponentProps<typeof ProviderSection>;
  envVars: ComponentProps<typeof ProfileEnvVarsSection>;
  secrets?: SecretListItem[];
  /** Changes when a blocked save must open the provider row. */
  providerReveal?: number;
  providerInvalid?: boolean;
};

/** MCP servers, variables, CLI flags and AI provider, in the approved order. */
export function ProfileLaunchRows(props: LaunchRowsProps) {
  const { t } = useTranslation();
  const { envVars, provider, cursorMcp } = props;
  const envDirty =
    envVars.baselineEnvVars !== undefined &&
    !areEnvVarsEqual(envVars.envVars, envVars.baselineEnvVars);
  const cursorDirty =
    cursorMcp?.savedMode !== undefined &&
    (cursorMcp.mode !== cursorMcp.savedMode ||
      !areStringSetsEqual(cursorMcp.selectedServerIds, cursorMcp.savedSelectedServerIds));
  return (
    <>
      {props.mcp.supportsMcp && (
        <SettingsDisclosureRow
          label={t("agents:mcpServers")}
          isDirty={cursorDirty}
          testId="profile-mcp-row"
          revealToken={window.location.hash === "#mcp" ? 1 : 0}
        >
          {props.cursorMcp && <CursorMcpProfileSelection {...props.cursorMcp} />}
          <ProfileMcpConfigCard {...props.mcp} />
        </SettingsDisclosureRow>
      )}
      <SettingsDisclosureRow
        label={t("executors:environmentVariables")}
        discoveryTargetId={props.envVars.discoveryTargetId}
        isDirty={envDirty}
        testId="profile-env-vars-row"
      >
        <ProfileEnvVarsSection {...props.envVars} discoveryTargetId={undefined} />
      </SettingsDisclosureRow>
      <SettingsDisclosureRow
        label={t("agents:agentCliFlags")}
        description={t("agents:agentCliFlagsDescription")}
        discoveryTargetId={props.flags.discoveryTargetId}
        testId="profile-cli-flags-row"
      >
        <CustomCLIFlagsCard {...props.flags} discoveryTargetId={undefined} />
      </SettingsDisclosureRow>
      <SettingsDisclosureRow
        label={t("agents:providerSectionTitle")}
        description={t("agents:providerSectionDescription")}
        revealToken={props.providerReveal}
        hasError={props.providerInvalid}
        isDirty={isProviderConfigDirty(provider.draft, provider.savedProfile)}
        testId="profile-provider-row"
      >
        <ProviderSection {...props.provider} />
      </SettingsDisclosureRow>
    </>
  );
}
