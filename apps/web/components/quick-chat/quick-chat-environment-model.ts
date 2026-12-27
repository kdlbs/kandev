export type QuickChatEnvironmentProfile = {
  id: string;
  executor_id: string;
  executor_type?: string;
  name?: string;
};

export type QuickChatEnvironmentFailure = "missing-profile" | "unavailable" | "ambiguous-profile";

export type QuickChatEnvironmentPreference<
  T extends QuickChatEnvironmentProfile = QuickChatEnvironmentProfile,
> = {
  profile?: T;
  source: "remembered" | "default" | "fallback";
  rememberedInvalid: boolean;
  requiresProfile: boolean;
  failure?: QuickChatEnvironmentFailure;
};

type EnvironmentPreferenceArgs<T extends QuickChatEnvironmentProfile> = {
  profiles: T[];
  remembered?: { executorId: string; profileId?: string };
  workspaceDefaultExecutorId?: string | null;
  hasRepositories: boolean;
  chooserVisible: boolean;
  isUsable: (profile: T) => boolean;
};

type ResolveHostProfileArgs<T extends QuickChatEnvironmentProfile> = {
  profiles: T[];
  usableProfiles: T[];
  matchesHost: (profile: T) => boolean;
  hostName: "local" | "worktree";
  workspaceDefaultExecutorId?: string | null;
  chooserVisible: boolean;
  rememberedInvalid: boolean;
};

function isLocalHostType(executorType: string | undefined): boolean {
  return executorType === "local" || executorType === "local_pc";
}

function isWorktreeHostType(executorType: string | undefined): boolean {
  return executorType === "worktree";
}

function resolvedPreference<T extends QuickChatEnvironmentProfile>(
  profile: T,
  source: QuickChatEnvironmentPreference<T>["source"],
  rememberedInvalid: boolean,
): QuickChatEnvironmentPreference<T> {
  return {
    profile,
    source,
    rememberedInvalid,
    requiresProfile: false,
    failure: undefined,
  };
}

function unresolvedPreference<T extends QuickChatEnvironmentProfile>(
  failure: QuickChatEnvironmentFailure,
  source: QuickChatEnvironmentPreference<T>["source"],
  rememberedInvalid: boolean,
): QuickChatEnvironmentPreference<T> {
  return { profile: undefined, source, rememberedInvalid, requiresProfile: true, failure };
}

function resolveHostProfile<T extends QuickChatEnvironmentProfile>({
  profiles,
  usableProfiles,
  matchesHost,
  hostName,
  workspaceDefaultExecutorId,
  chooserVisible,
  rememberedInvalid,
}: ResolveHostProfileArgs<T>): QuickChatEnvironmentPreference<T> {
  const candidates = usableProfiles.filter(matchesHost);
  if (candidates.length === 0) {
    return unresolvedPreference(
      profiles.some(matchesHost) ? "unavailable" : "missing-profile",
      "fallback",
      rememberedInvalid,
    );
  }
  const defaultCandidates = workspaceDefaultExecutorId
    ? candidates.filter((profile) => profile.executor_id === workspaceDefaultExecutorId)
    : [];
  if (defaultCandidates.length === 1) {
    return resolvedPreference(defaultCandidates[0], "default", rememberedInvalid);
  }
  if (defaultCandidates.length > 1 && chooserVisible) {
    return unresolvedPreference("ambiguous-profile", "default", rememberedInvalid);
  }
  const named = candidates.filter(
    (profile) => profile.name?.trim().toLocaleLowerCase() === hostName,
  );
  if (named.length === 1) {
    return resolvedPreference(named[0], "fallback", rememberedInvalid);
  }
  if (candidates.length === 1) {
    return resolvedPreference(candidates[0], "fallback", rememberedInvalid);
  }
  return unresolvedPreference("ambiguous-profile", "fallback", rememberedInvalid);
}

export function resolveQuickChatEnvironmentPreference<T extends QuickChatEnvironmentProfile>({
  profiles,
  remembered,
  workspaceDefaultExecutorId,
  hasRepositories,
  chooserVisible,
  isUsable,
}: EnvironmentPreferenceArgs<T>): QuickChatEnvironmentPreference<T> {
  const usableProfiles = profiles.filter(isUsable);
  const rememberedProfile =
    remembered?.executorId && remembered.profileId
      ? usableProfiles.find(
          (candidate) =>
            candidate.id === remembered.profileId &&
            candidate.executor_id === remembered.executorId,
        )
      : undefined;
  const rememberedInvalid = Boolean(remembered) && !rememberedProfile;

  if (hasRepositories) {
    if (rememberedProfile && isWorktreeHostType(rememberedProfile.executor_type)) {
      return resolvedPreference(rememberedProfile, "remembered", rememberedInvalid);
    }
    return resolveHostProfile({
      profiles,
      usableProfiles,
      matchesHost: (profile) => isWorktreeHostType(profile.executor_type),
      hostName: "worktree",
      workspaceDefaultExecutorId,
      chooserVisible,
      rememberedInvalid,
    });
  }

  if (!chooserVisible) {
    if (rememberedProfile && isLocalHostType(rememberedProfile.executor_type)) {
      return resolvedPreference(rememberedProfile, "remembered", rememberedInvalid);
    }
    return resolveHostProfile({
      profiles,
      usableProfiles,
      matchesHost: (profile) => isLocalHostType(profile.executor_type),
      hostName: "local",
      workspaceDefaultExecutorId,
      chooserVisible,
      rememberedInvalid,
    });
  }

  if (rememberedProfile) {
    return resolvedPreference(rememberedProfile, "remembered", rememberedInvalid);
  }
  const defaultProfiles = workspaceDefaultExecutorId
    ? usableProfiles.filter((profile) => profile.executor_id === workspaceDefaultExecutorId)
    : [];
  if (defaultProfiles.length === 1) {
    return resolvedPreference(defaultProfiles[0], "default", rememberedInvalid);
  }
  if (defaultProfiles.length > 1) {
    return unresolvedPreference("ambiguous-profile", "default", rememberedInvalid);
  }
  return resolveHostProfile({
    profiles,
    usableProfiles,
    matchesHost: (profile) => isLocalHostType(profile.executor_type),
    hostName: "local",
    workspaceDefaultExecutorId: undefined,
    chooserVisible,
    rememberedInvalid,
  });
}
