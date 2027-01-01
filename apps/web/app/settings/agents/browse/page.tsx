"use client";

import { useTranslation } from "react-i18next";
import { useSearchParams } from "@/lib/routing/client-router";
import { AgentInstallCatalog } from "@/components/settings/agents/agent-install-catalog";
import { SettingsPageHeader } from "@/components/settings/settings-typography";

export default function AgentsBrowsePage() {
  const { t } = useTranslation();
  const agentHint = useSearchParams().get("agent") ?? undefined;
  return (
    <div className="space-y-6">
      <SettingsPageHeader
        title={t("agents:browseAvailableAgents")}
        description={t("agents:availableToInstallDescription")}
      />
      <AgentInstallCatalog agentHint={agentHint} />
    </div>
  );
}
