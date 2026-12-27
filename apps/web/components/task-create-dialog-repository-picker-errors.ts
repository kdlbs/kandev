import type { RemoteRepositorySourceError } from "@/hooks/domains/integrations/use-remote-repositories";

/**
 * The single-source error for the active tab. In All sources no error is
 * attributed to the list, and `sourceFailed` tells the list that a provider
 * failed so that it omits the empty message.
 */
export function repositoryErrorState(
  activeSource: string,
  errors: RemoteRepositorySourceError[] | undefined,
  providerIds: readonly string[],
): { activeError?: Error; sourceFailed: boolean } {
  if (activeSource === "local") return { sourceFailed: false };
  if (activeSource) {
    return {
      activeError: errors?.find((entry) => entry.provider === activeSource)?.error,
      sourceFailed: false,
    };
  }
  return {
    sourceFailed: (errors ?? []).some((entry) => providerIds.includes(entry.provider)),
  };
}
