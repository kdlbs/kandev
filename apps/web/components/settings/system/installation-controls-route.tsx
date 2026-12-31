"use client";

import { useRestartCapability } from "@/hooks/domains/system/use-restart-capability";
import { InstallationControlsSettings } from "./installation-controls-settings";

export function InstallationControlsRoute() {
  const { capability: restartCapability } = useRestartCapability();

  return <InstallationControlsSettings initialFlags={[]} restartCapability={restartCapability} />;
}
