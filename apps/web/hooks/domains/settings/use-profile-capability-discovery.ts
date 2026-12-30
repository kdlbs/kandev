import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type Dispatch,
  type SetStateAction,
} from "react";
import {
  probeAgentProfile,
  refreshAgentProfileCatalog,
} from "@/lib/api/domains/profile-capability-api";
import type {
  CapabilityStatus,
  CLIFlag,
  CommandEntry,
  DynamicModelsResponse,
  ModeEntry,
  ModelEntry,
  ProfileCapabilityRequest,
  ProfileLaunchSettingsRequest,
} from "@/lib/types/http";
import { t } from "@/lib/i18n";

export type ProfileModelSelection = {
  model: string;
  mode: string;
  config_options?: Record<string, string>;
  env_vars?: ProfileLaunchSettingsRequest["env_vars"];
  cli_flags?: CLIFlag[];
  command_prefix?: string;
  copilot_selected_plugins?: string[];
  provider_kind?: string;
};

export type ProfileCapabilityDiscoveryOptions = {
  profileId?: string;
  savedLaunchSettings?: ProfileLaunchSettingsRequest;
  forceInitialProbe?: boolean;
  skipCapabilityProbe?: boolean;
  supportsDynamicModels?: boolean;
};

export type ProfileDiscoveryStatus = "loading" | "ready" | "stale" | "failed";

const CAPABILITY_READY = "ready" as const;

export type ProfileCapabilityState = {
  launchKey: string;
  status: "loading" | "ready" | "failed";
  response: DynamicModelsResponse;
  resolveContext: Omit<ProfileCapabilityRequest, "refresh">;
};

type ProfileLaunchSettingsSource = {
  mode?: string;
  env_vars?: ProfileLaunchSettingsRequest["env_vars"];
  cli_flags?: CLIFlag[];
  command_prefix?: string;
  copilot_selected_plugins?: string[];
};

export function canonicalLaunchSettings(
  profile: ProfileLaunchSettingsSource,
): ProfileLaunchSettingsRequest {
  return {
    mode: profile.mode ?? "",
    env_vars: [...(profile.env_vars ?? [])]
      .map((item) => ({ key: item.key, value: item.value, secret_id: item.secret_id }))
      .sort((left, right) => left.key.localeCompare(right.key)),
    cli_flags: (profile.cli_flags ?? []).map((item) => ({ ...item })),
    command_prefix: profile.command_prefix ?? "",
    ...(profile.copilot_selected_plugins !== undefined
      ? { copilot_selected_plugins: [...profile.copilot_selected_plugins].sort() }
      : {}),
  };
}

export function launchSettingsKey(settings: ProfileLaunchSettingsRequest): string {
  // A mode edit changes the resolve request (permission-intent validation) but
  // not the provider capability identity, so it must not invalidate the cached
  // capability/probe context. Mode still travels in the request body.
  const { mode: _mode, ...launch } = settings;
  return JSON.stringify(launch);
}

export function profileContextKey(
  agentName: string,
  profileId: string | undefined,
  settings: ProfileLaunchSettingsRequest,
) {
  return JSON.stringify([agentName, profileId ?? "draft", launchSettingsKey(settings)]);
}

export function emptyResponse(agentName: string, status: CapabilityStatus): DynamicModelsResponse {
  return { agent_name: agentName, status, models: [], modes: [], commands: [], error: null };
}

export function responseModels(response?: DynamicModelsResponse): ModelEntry[] {
  return response?.status === "ok" ? (response.models ?? []) : [];
}

export function responseModes(response?: DynamicModelsResponse): ModeEntry[] {
  return response?.status === "ok" ? (response.modes ?? []) : [];
}

export function responseCommands(response?: DynamicModelsResponse): CommandEntry[] {
  return response?.status === "ok" ? (response.commands ?? []) : [];
}

export function isSavedLaunchSettingsCurrent(
  agentName: string,
  options: ProfileCapabilityDiscoveryOptions,
  launchKey: string,
): boolean {
  if (!options.profileId || !options.savedLaunchSettings) return false;
  const savedSettings = canonicalLaunchSettings(options.savedLaunchSettings);
  return profileContextKey(agentName, options.profileId, savedSettings) === launchKey;
}

type CapabilitySequenceRef = { current: number };
type CapabilityLaunchKeyRef = { current: string };
type CapabilityStateSetter = Dispatch<SetStateAction<ProfileCapabilityState | null>>;

function isCurrentCapabilityRequest(
  sequence: number,
  currentSequence: CapabilitySequenceRef,
  launchKey: string,
  currentLaunchKey: CapabilityLaunchKeyRef,
): boolean {
  return sequence === currentSequence.current && currentLaunchKey.current === launchKey;
}

function capabilityRequestIsStale(
  requestSequence: number,
  currentSequence: number,
  currentLaunchKey: string,
  requestLaunchKey: string,
): boolean {
  return requestSequence !== currentSequence || currentLaunchKey !== requestLaunchKey;
}

type CapabilityResponseCommit = (
  response: DynamicModelsResponse,
  responseLaunchKey: string,
  resolveContext: ProfileCapabilityState["resolveContext"],
) => void;

type SavedProfileProbeInput = {
  agentName: string;
  profileId?: string;
  initialDraftSettings?: ProfileLaunchSettingsRequest;
  forceInitialProbe?: boolean;
  canAutoProbeSaved: boolean;
  launchKey: string;
  isStaticContext: boolean;
  capabilitySequence: CapabilitySequenceRef;
  currentLaunchKeyRef: CapabilityLaunchKeyRef;
  setCapabilityState: CapabilityStateSetter;
  commitCapabilityResponse: CapabilityResponseCommit;
};

function useSavedProfileCapabilityProbe({
  initialDraftSettings,
  agentName,
  profileId,
  forceInitialProbe,
  canAutoProbeSaved,
  launchKey,
  isStaticContext,
  capabilitySequence,
  currentLaunchKeyRef,
  setCapabilityState,
  commitCapabilityResponse,
}: SavedProfileProbeInput): void {
  useEffect(() => {
    if (isStaticContext || !agentName || !canAutoProbeSaved) return;
    const sequence = ++capabilitySequence.current;
    const resolveContext = profileId
      ? { profile_id: profileId }
      : { launch_settings: initialDraftSettings };
    setCapabilityState({
      launchKey,
      status: "loading",
      response: emptyResponse(agentName, "probing"),
      resolveContext,
    });
    void probeAgentProfile(
      agentName,
      forceInitialProbe && !profileId ? { ...resolveContext, refresh: true } : resolveContext,
    )
      .then((response) => {
        if (
          !isCurrentCapabilityRequest(sequence, capabilitySequence, launchKey, currentLaunchKeyRef)
        )
          return;
        commitCapabilityResponse(response, launchKey, resolveContext);
      })
      .catch((err: unknown) => {
        if (
          !isCurrentCapabilityRequest(sequence, capabilitySequence, launchKey, currentLaunchKeyRef)
        )
          return;
        const error = err instanceof Error ? err.message : t("agents:failedToFetchCapabilities");
        setCapabilityState({
          launchKey,
          status: "failed",
          response: { ...emptyResponse(agentName, "failed"), error },
          resolveContext,
        });
      });
    return () => {
      capabilitySequence.current += 1;
      setCapabilityState((current) => (current?.status === "loading" ? null : current));
    };
  }, [
    agentName,
    initialDraftSettings,
    canAutoProbeSaved,
    capabilitySequence,
    commitCapabilityResponse,
    currentLaunchKeyRef,
    isStaticContext,
    launchKey,
    profileId,
    forceInitialProbe,
    setCapabilityState,
  ]);
}

function clearAbandonedCapabilityLoading(
  sequence: number,
  launchKey: string,
  capabilitySequence: CapabilitySequenceRef,
  currentLaunchKeyRef: CapabilityLaunchKeyRef,
  setCapabilityState: CapabilityStateSetter,
) {
  setCapabilityState((current) =>
    sequence === capabilitySequence.current &&
    currentLaunchKeyRef.current !== launchKey &&
    current?.launchKey === launchKey &&
    current.status === "loading"
      ? null
      : current,
  );
}

type ProfileCapabilityRefreshInput = {
  agentName: string;
  profileId?: string;
  publicationProfileId?: string;
  launchSettings: ProfileLaunchSettingsRequest;
  launchKey: string;
  isStaticContext: boolean;
  capabilitySequence: CapabilitySequenceRef;
  currentLaunchKeyRef: CapabilityLaunchKeyRef;
  setCapabilityState: CapabilityStateSetter;
  commitCapabilityResponse: CapabilityResponseCommit;
};

function useProfileCapabilityRefresh({
  agentName,
  profileId,
  publicationProfileId,
  launchSettings,
  launchKey,
  isStaticContext,
  capabilitySequence,
  currentLaunchKeyRef,
  setCapabilityState,
  commitCapabilityResponse,
}: ProfileCapabilityRefreshInput) {
  return useCallback(
    async (publishSaved: boolean) => {
      if (isStaticContext || !agentName) return;
      const sequence = ++capabilitySequence.current;
      const resolveContext: ProfileCapabilityState["resolveContext"] = {
        ...(profileId ? { profile_id: profileId } : {}),
        launch_settings: launchSettings,
      };
      setCapabilityState((current) => ({
        launchKey,
        status: "loading",
        response:
          current?.launchKey === launchKey && current.response.status === "ok"
            ? current.response
            : emptyResponse(agentName, "probing"),
        resolveContext,
      }));
      try {
        const response =
          publishSaved && publicationProfileId
            ? await refreshAgentProfileCatalog(publicationProfileId)
            : await probeAgentProfile(agentName, { ...resolveContext, refresh: true });
        if (
          capabilityRequestIsStale(
            sequence,
            capabilitySequence.current,
            currentLaunchKeyRef.current,
            launchKey,
          )
        ) {
          clearAbandonedCapabilityLoading(
            sequence,
            launchKey,
            capabilitySequence,
            currentLaunchKeyRef,
            setCapabilityState,
          );
          return;
        }
        commitCapabilityResponse(response, launchKey, resolveContext);
      } catch (err) {
        if (
          capabilityRequestIsStale(
            sequence,
            capabilitySequence.current,
            currentLaunchKeyRef.current,
            launchKey,
          )
        ) {
          clearAbandonedCapabilityLoading(
            sequence,
            launchKey,
            capabilitySequence,
            currentLaunchKeyRef,
            setCapabilityState,
          );
          return;
        }
        const error = err instanceof Error ? err.message : t("agents:failedToFetchCapabilities");
        setCapabilityState((current) => {
          const priorResponse =
            current?.launchKey === launchKey && current.response.status === "ok"
              ? current.response
              : emptyResponse(agentName, "failed");
          return {
            launchKey,
            status: "failed",
            response: { ...priorResponse, error },
            resolveContext,
          };
        });
      }
    },
    [
      agentName,
      capabilitySequence,
      commitCapabilityResponse,
      currentLaunchKeyRef,
      isStaticContext,
      launchKey,
      launchSettings,
      profileId,
      publicationProfileId,
      setCapabilityState,
    ],
  );
}

function useInitialCapabilityContext(
  profileIdentity: string,
  launchKey: string,
  launchSettings: ProfileLaunchSettingsRequest,
  agentName: string,
  options: ProfileCapabilityDiscoveryOptions,
) {
  const initialDraft = useRef({
    identity: profileIdentity,
    launchKey,
    launchSettings,
    edited: false,
  });
  const identityChanged = initialDraft.current.identity !== profileIdentity;
  const currentDraft = identityChanged
    ? { identity: profileIdentity, launchKey, launchSettings, edited: false }
    : initialDraft.current;
  const canAutoProbeSaved =
    isSavedLaunchSettingsCurrent(agentName, options, launchKey) ||
    (!options.profileId && !currentDraft.edited && currentDraft.launchKey === launchKey);
  useEffect(() => {
    if (identityChanged) {
      initialDraft.current = currentDraft;
    } else if (initialDraft.current.launchKey !== launchKey) {
      initialDraft.current.edited = true;
    }
  }, [currentDraft, identityChanged, launchKey]);
  return { initialDraftSettings: currentDraft.launchSettings, canAutoProbeSaved };
}

function useCapabilityCommit(setCapabilityState: CapabilityStateSetter) {
  return useCallback(
    (
      response: DynamicModelsResponse,
      responseLaunchKey: string,
      resolveContext: ProfileCapabilityState["resolveContext"],
    ) => {
      setCapabilityState({
        launchKey: responseLaunchKey,
        status: response.status === "ok" ? CAPABILITY_READY : "failed",
        response,
        resolveContext,
      });
    },
    [setCapabilityState],
  );
}

export function useProfileCapabilityDiscovery(
  agentName: string,
  profile: ProfileLaunchSettingsSource,
  options: ProfileCapabilityDiscoveryOptions = {},
) {
  const isStaticContext = options.skipCapabilityProbe || !options.supportsDynamicModels;
  const launchSettings = useMemo(
    () => canonicalLaunchSettings(profile),
    [
      profile.mode,
      profile.env_vars,
      profile.cli_flags,
      profile.command_prefix,
      profile.copilot_selected_plugins,
    ],
  );
  const launchKey = profileContextKey(agentName, options.profileId, launchSettings);
  const profileIdentity = `${agentName}:${options.profileId ?? "draft"}`;
  const profileIdentityRef = useRef(profileIdentity);
  const capabilitySequence = useRef(0);
  const currentLaunchKeyRef = useRef(launchKey);
  currentLaunchKeyRef.current = launchKey;
  const [capabilityState, setCapabilityState] = useState<ProfileCapabilityState | null>(null);
  const { initialDraftSettings, canAutoProbeSaved } = useInitialCapabilityContext(
    profileIdentity,
    launchKey,
    launchSettings,
    agentName,
    options,
  );

  useEffect(() => {
    if (profileIdentityRef.current === profileIdentity) return;
    profileIdentityRef.current = profileIdentity;
    setCapabilityState(null);
  }, [profileIdentity]);

  const commitCapabilityResponse = useCapabilityCommit(setCapabilityState);

  useSavedProfileCapabilityProbe({
    initialDraftSettings,
    agentName,
    profileId: options.profileId,
    forceInitialProbe: options.forceInitialProbe,
    canAutoProbeSaved,
    launchKey,
    isStaticContext,
    capabilitySequence,
    currentLaunchKeyRef,
    setCapabilityState,
    commitCapabilityResponse,
  });

  const requestRefresh = useProfileCapabilityRefresh({
    agentName,
    profileId: options.profileId,
    publicationProfileId: savedPublicationProfileId(options, launchSettings),
    launchSettings,
    launchKey,
    isStaticContext,
    capabilitySequence,
    currentLaunchKeyRef,
    setCapabilityState,
    commitCapabilityResponse,
  });
  const refresh = useCallback(() => requestRefresh(true), [requestRefresh]);
  const refreshProbe = useCallback(() => requestRefresh(false), [requestRefresh]);

  const activeCapability = capabilityState?.launchKey === launchKey ? capabilityState : null;
  const discoveryState: ProfileDiscoveryStatus = getDiscoveryState(
    isStaticContext,
    activeCapability,
    canAutoProbeSaved,
  );
  const markCapabilityFailed = useCallback((failedLaunchKey: string) => {
    setCapabilityState((current) =>
      current?.launchKey === failedLaunchKey ? { ...current, status: "failed" } : current,
    );
  }, []);

  return {
    activeCapability,
    discoveryState,
    ...capabilityDiscoveryView(
      activeCapability,
      capabilityState,
      profileIdentityRef.current === profileIdentity,
      discoveryState,
    ),
    refresh,
    refreshProbe,
    markCapabilityFailed,
    launchKey,
  };
}

function savedPublicationProfileId(
  options: ProfileCapabilityDiscoveryOptions,
  launchSettings: ProfileLaunchSettingsRequest,
): string | undefined {
  if (!options.profileId || !options.savedLaunchSettings) return undefined;
  return JSON.stringify(canonicalLaunchSettings(options.savedLaunchSettings)) ===
    JSON.stringify(launchSettings)
    ? options.profileId
    : undefined;
}

function capabilityDiscoveryView(
  activeCapability: ProfileCapabilityState | null,
  capabilityState: ProfileCapabilityState | null,
  isSameProfile: boolean,
  discoveryState: ProfileDiscoveryStatus,
) {
  return {
    error: discoveryState === "failed" ? (activeCapability?.response.error ?? null) : null,
    publicationFailed: activeCapability?.response.publication?.status === "failed",
    models: responseModels(activeCapability?.response),
    modes: responseModes(activeCapability?.response),
    commands: responseCommands(activeCapability?.response),
    currentModelId: activeCapability?.response.current_model_id,
    currentModeId: activeCapability?.response.current_mode_id,
    status: activeCapability?.response.status,
    runtimeInfo: retainedRuntimeInfo(activeCapability, capabilityState, isSameProfile),
  };
}

function retainedRuntimeInfo(
  activeCapability: ProfileCapabilityState | null,
  capabilityState: ProfileCapabilityState | null,
  isSameProfile: boolean,
) {
  return (
    activeCapability?.response.runtime_info ??
    (isSameProfile ? capabilityState?.response.runtime_info : undefined)
  );
}

export function getDiscoveryState(
  isStaticContext: boolean | undefined,
  activeCapability: ProfileCapabilityState | null,
  canAutoProbeSaved: boolean,
): ProfileDiscoveryStatus {
  if (isStaticContext) return CAPABILITY_READY;
  if (activeCapability) return activeCapability.status;
  return canAutoProbeSaved ? "loading" : "stale";
}
