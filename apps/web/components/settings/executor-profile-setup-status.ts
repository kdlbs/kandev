import type { EnvironmentSetupSnapshot } from "@/lib/api/domains/environment-setup-api";
import { deriveSectionSetup } from "@/components/settings/environment-setup/environment-setup-section-model";

type ExecutorProfileSetupStatus = "needs-attention" | "setting-up" | "set-up";

export function executorProfileSetupStatus(
  loaded: boolean,
  snapshot: EnvironmentSetupSnapshot | null,
): ExecutorProfileSetupStatus | null {
  if (!loaded || !snapshot) return null;
  const setup = deriveSectionSetup(snapshot);
  if (
    setup.failedRun ||
    setup.cleanupErrorRun ||
    setup.failedOpenCheck ||
    setup.verifyFailedCheck ||
    setup.open?.status === "failed"
  ) {
    return "needs-attention";
  }
  if (
    setup.open ||
    setup.activeRun?.status === "starting" ||
    setup.activeRun?.status === "active"
  ) {
    return "setting-up";
  }
  return setup.active ? "set-up" : null;
}
