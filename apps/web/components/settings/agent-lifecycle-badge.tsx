"use client";

import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { CURSOR_AGENT_NAME, GROK_AGENT_NAME } from "./grok-profile-migration";

/** Marks the recommended xAI runtime and the Cursor runtime it succeeds. */
export function AgentLifecycleBadge({ agentName }: { agentName: string }) {
  const { t } = useTranslation();
  if (agentName === GROK_AGENT_NAME) {
    return <Badge data-testid="agent-recommended-badge">{t("agents:grokRecommended")}</Badge>;
  }
  if (agentName === CURSOR_AGENT_NAME) {
    return (
      <Badge variant="outline" data-testid="agent-legacy-badge">
        {t("agents:cursorLegacy")}
      </Badge>
    );
  }
  return null;
}
