"use client";

import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { CURSOR_AGENT_NAME } from "./grok-profile-migration";

/** Marks the legacy Cursor runtime. No agent is marked as recommended. */
export function AgentLifecycleBadge({ agentName }: { agentName: string }) {
  const { t } = useTranslation();
  if (agentName === CURSOR_AGENT_NAME) {
    return (
      <Badge variant="outline" data-testid="agent-legacy-badge">
        {t("agents:cursorLegacy")}
      </Badge>
    );
  }
  return null;
}
