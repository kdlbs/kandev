import { executorProfileSettingsPath } from "./executor-settings-routes";
import { executorProfileDiscoveryTarget } from "@/lib/settings-discovery/dynamic-targets";

export type EnvironmentScriptTarget =
  | { kind: "prepare" }
  | { kind: "shared" }
  | { kind: "repository"; repositoryId: string };

export function environmentScriptLink(profileId: string, target: EnvironmentScriptTarget): string {
  const profilePath = executorProfileSettingsPath(profileId);
  if (target.kind === "prepare") {
    return `${profilePath}#${encodeURIComponent(executorProfileDiscoveryTarget(profileId, "prepare-script"))}`;
  }
  const query =
    target.kind === "shared"
      ? "tab=environment&setup_script=shared"
      : `tab=environment&setup_script=${encodeURIComponent(target.repositoryId)}`;
  return `${profilePath}?${query}`;
}
