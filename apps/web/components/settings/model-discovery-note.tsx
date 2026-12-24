"use client";

import { useTranslation } from "react-i18next";
import { presentModelDiscovery } from "@/lib/agent-host-cli";
import { cn } from "@/lib/utils";
import type { ModelDiscovery } from "@/lib/types/http";

/**
 * States the source and version of the profile model list, or the last
 * discovery failure. Renders nothing for an agent type without a host CLI
 * and while the first discovery attempt is still pending.
 */
export function ModelDiscoveryNote({
  discovery,
  className,
}: {
  discovery?: ModelDiscovery;
  className?: string;
}) {
  const { t } = useTranslation();
  const presentation = presentModelDiscovery(discovery);
  if (!presentation) return null;

  let text: string;
  switch (presentation.kind) {
    case "cli":
      text = presentation.version
        ? t("agents:modelDiscoveryFromCli", {
            executable: presentation.executable,
            version: presentation.version,
          })
        : t("agents:modelDiscoveryFromCliNoVersion", { executable: presentation.executable });
      break;
    case "no_listing":
      text = t("agents:modelDiscoveryNoListing", { executable: presentation.executable });
      break;
    case "failed": {
      let reason = presentation.reason;
      if (presentation.status === "not_installed") {
        reason = t("agents:modelDiscoveryNotInstalled");
      } else if (presentation.status === "not_logged_in") {
        reason = t("agents:modelDiscoveryNotLoggedIn");
      } else if (presentation.status === "timeout") {
        reason = t("agents:modelDiscoveryTimeout");
      }
      text = t("agents:modelDiscoveryFailed", { reason });
      break;
    }
  }

  return (
    <p
      className={cn("text-xs text-muted-foreground", className)}
      data-testid="model-discovery-note"
    >
      {text}
    </p>
  );
}
