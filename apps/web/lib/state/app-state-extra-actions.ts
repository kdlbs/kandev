import type { PRAttentionSliceActions } from "./slices/pr-attention/types";
import type { UISliceActions as UIA } from "./slices/ui/types";
import type {
  SystemSliceActions,
  SessionRuntimeSliceActions,
  AutomationsSliceActions,
  CoordinatorsSliceActions,
  FeaturesSliceActions,
  AuthSliceActions,
  GitHubSliceActions,
  GitLabSliceActions,
  JiraSliceActions,
  LinearSliceActions,
  OfficeSliceActions,
  PluginsSliceActions,
  ReviewSliceActions,
  NeedsYouInboxSliceActions,
  FailedInboxSliceActions,
  PreviewFeedbackSliceActions,
  InboxHistorySliceActions,
} from "./slices";

// Split out of app-state-types.ts to stay under the file line limit. These
// slices contribute actions only (no AppState fields declared here).
export type AppStateExtraActions = Pick<
  UIA,
  | "setThreadActiveView"
  | "createThreadView"
  | "waitForSidebarViewSync"
  | "reconcileSidebarGroupDisclosure"
> &
  Pick<
    SessionRuntimeSliceActions,
    | "applySessionCatalogRefresh"
    | "applySessionProviderCatalog"
    | "observeSessionCatalogRefresh"
    | "hydrateSessionCatalogRefresh"
  > &
  GitHubSliceActions &
  GitLabSliceActions &
  JiraSliceActions &
  LinearSliceActions &
  OfficeSliceActions &
  import("./store-reexports").WorkspaceSourceStoreState &
  SystemSliceActions &
  FeaturesSliceActions &
  AuthSliceActions &
  AutomationsSliceActions &
  CoordinatorsSliceActions &
  PluginsSliceActions &
  ReviewSliceActions &
  NeedsYouInboxSliceActions &
  PRAttentionSliceActions &
  FailedInboxSliceActions &
  InboxHistorySliceActions &
  PreviewFeedbackSliceActions;
