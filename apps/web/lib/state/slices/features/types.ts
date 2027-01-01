// Runtime feature-flag state. The shape mirrors the backend's
// /api/v1/features response (FeaturesConfig in
// apps/backend/internal/common/config/config.go). New flags are additive:
// declare the fallback defaults once and derive the names and state from it.
// The SSR layer overwrites these with the backend's effective values after
// startup. See docs/decisions/0007-runtime-feature-flags.md.

export const defaultFeatureFlags = {
  // New release toggles start disabled in frontend fallback state unless the
  // shipped profile default is on; dynamic agent routing and usage history
  // now ship on.
  sshConnectionManager: false,
  office: false,
  workspaceCollaboration: false,
  agentProjects: false,
  workbench: false,
  auth: false,
  canvases: false,
  multiTenancy: false,
  dynamicAgentRouting: true,
  needsYouInbox: false,
  agentSurvival: false,
  coordinator: false,
  coordinatorPhase2: false,
  coordinatorPhase3: false,
  coordinatorPhase31: false,
  codexAppServer: false,
  usageHistory: true,
} as const;

export type FeatureName = keyof typeof defaultFeatureFlags;

export type FeatureFlags = {
  [K in FeatureName]: boolean;
};

export type FeaturesSliceState = {
  features: FeatureFlags;
};

export type FeaturesSliceActions = {
  setFeatures: (features: FeatureFlags) => void;
};

export type FeaturesSlice = FeaturesSliceState & FeaturesSliceActions;
