export type QuickChatEnvironmentProfile = {
  id: string;
  executor_id: string;
  executor_type?: string;
  name?: string;
};

export type QuickChatEnvironmentPreference<
  T extends QuickChatEnvironmentProfile = QuickChatEnvironmentProfile,
> = {
  profile?: T;
  source: "remembered" | "default" | "fallback";
  rememberedInvalid: boolean;
  requiresProfile: boolean;
};

export function resolveQuickChatEnvironmentPreference<T extends QuickChatEnvironmentProfile>(args: {
  profiles: T[];
  remembered?: { executorId: string; profileId?: string };
  workspaceDefaultExecutorId?: string | null;
  hasRepositories: boolean;
  isUsable: (profile: T) => boolean;
}): QuickChatEnvironmentPreference<T> {
  const profiles = args.profiles.filter(args.isUsable);
  const remembered = args.remembered;
  if (remembered?.executorId && remembered.profileId) {
    const profile = profiles.find(
      (candidate) =>
        candidate.id === remembered.profileId && candidate.executor_id === remembered.executorId,
    );
    if (profile) {
      return { profile, source: "remembered", rememberedInvalid: false, requiresProfile: false };
    }
  }

  const defaultProfiles = args.workspaceDefaultExecutorId
    ? profiles.filter((profile) => profile.executor_id === args.workspaceDefaultExecutorId)
    : [];
  if (defaultProfiles.length === 1) {
    return {
      profile: defaultProfiles[0],
      source: "default",
      rememberedInvalid: Boolean(remembered),
      requiresProfile: false,
    };
  }
  if (defaultProfiles.length > 1) {
    return {
      profile: undefined,
      source: "default",
      rememberedInvalid: Boolean(remembered),
      requiresProfile: true,
    };
  }

  const fallbackType = args.hasRepositories ? "worktree" : "local";
  const fallbackProfiles = profiles.filter((profile) =>
    fallbackType === "local"
      ? profile.executor_type === "local" || profile.executor_type === "local_pc"
      : profile.executor_type === fallbackType,
  );
  const namedFallback = fallbackProfiles.filter(
    (profile) => profile.name?.toLocaleLowerCase() === fallbackType,
  );
  const fallback = resolveUniqueFallback(fallbackProfiles, namedFallback);
  return {
    profile: fallback,
    source: "fallback",
    rememberedInvalid: Boolean(remembered),
    requiresProfile: !fallback,
  };
}

function resolveUniqueFallback<T>(profiles: T[], namedProfiles: T[]): T | undefined {
  if (profiles.length === 1) return profiles[0];
  if (namedProfiles.length === 1) return namedProfiles[0];
  return undefined;
}

export function shouldSwitchLocalToWorktree(
  executorType: string | undefined,
  explicitlyChosen: boolean,
): boolean {
  return (executorType === "local" || executorType === "local_pc") && !explicitlyChosen;
}

export function shouldSwitchWorktreeToLocal(
  executorType: string | undefined,
  explicitlyChosen: boolean,
): boolean {
  return executorType === "worktree" && !explicitlyChosen;
}
