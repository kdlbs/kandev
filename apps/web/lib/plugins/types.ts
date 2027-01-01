/**
 * Host-runtime bindings for the public `@kdlbs/plugin-sdk` contract.
 * Provider-facing shapes come from the standalone SDK; this module adds only
 * concrete React/Zustand compatibility needed inside the Kandev web app.
 */
import type * as ReactType from "react";
import type { StoreApi } from "zustand";
import type { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { AppState } from "@/lib/state/store";
import type * as PluginSDK from "@kdlbs/plugin-sdk";
import type { PluginUIApi } from "@kdlbs/plugin-sdk";
import type { CardV1Api } from "./card-host";
export type {
  PluginActionElement,
  PluginActionEvent,
  PluginActionEventHandler,
  PluginActionFocusEvent,
  PluginActionGroupProps,
  PluginActionMenuProps,
  PluginActionKeyboardEvent,
  PluginActionMouseEvent,
  PluginActionPointerEvent,
  PluginActionProps,
  PluginActionRef,
  IntegrationSettingsActionProps,
  IntegrationSettingsActionSurface,
  ChatTopBarSlotProps,
  PluginComposerCapability,
  PluginComposerInterruptResult,
  PluginComposerSlotProps,
  PluginComposerSubmitResult,
  PluginComposerSurface,
  PluginContextApi,
  PluginDataActivity,
  PluginDataOpenStep,
  PluginDataOpenTask,
  PluginDataOpenTasks,
  PluginDataOpenTasksResource,
  PluginDataPage,
  PluginDataResource,
  PluginDataResult,
  PluginDataSession,
  PluginDataSnapshot,
  PluginDataState,
  PluginDataStatus,
  PluginDataTask,
  PluginDataV1,
  PluginHostRepository,
  MainTopBarSlotProps,
  PluginNavSection,
  PluginPersonalSettingsSlotProps,
  PluginSettingsRowProps,
  PluginShortcutLink,
  PluginShortcutLinkEvent,
  PluginStatusName,
  PluginTaskCreatedHandler,
  PluginTaskCreatedIdentity,
  PluginUIApi,
  RegisterPluginTaskCreatedHandler,
  NotificationFormatterBinding,
  NotificationFormatterChoice,
  NotificationFormatterSlotProps,
} from "@kdlbs/plugin-sdk";
export type { PluginIcon } from "@kdlbs/plugin-sdk";

/** Entry in the boot payload's `plugins` array (backend `ActivePlugin`). */
export type FileViewerRegistration =
  | PluginSDK.FileViewerRegistration
  | PluginSDK.RangeFileViewerRegistration;
export type RangeFileViewerProps = PluginSDK.RangeFileViewerProps;
export type FileViewerProps = PluginSDK.FileViewerProps;

export interface ActivePlugin {
  fileViewers?: import("@/lib/types/plugins").PluginFileViewerDeclaration[];
  id: string;
  name: string;
  bundleUrl: string;
  styleUrls?: string[];
  /** Manifest-owned repository provider IDs, supplied by newer boot payloads. */
  repositoryProviderIds?: string[];
}

/** Sidebar/main nav entry registered by a plugin. */
export interface NavItem {
  id: string;
  label: string;
  path: string;
  /** Curated icon name or plugin-owned component; unknown names render the puzzle glyph. */
  icon?: PluginSDK.PluginIcon;
  /**
   * Where the item renders: "main" (default) as a top-level sidebar entry,
   * "integrations" inside the sidebar's Integrations section alongside the
   * first-party integration links, "sidebar-footer" as a labelled item in the
   * desktop footer's utilities menu and the phone menu's Utilities group, "settings"
   * accepted but rendered on no surface.
   */
  section?: PluginSDK.PluginNavSection;
  /**
   * Optional link to an integration this plugin registers. Only an
   * `"integrations"` item with an owner-matched id follows the integration's
   * per-workspace enabled state; other sections, unknown ids, and foreign ids
   * stay unlinked.
   */
  integrationId?: string;
}

/**
 * Configuration for the kandev-style title bar the host renders above a
 * plugin route. Every field is optional — an empty object gets the same
 * derived defaults as omitting options entirely.
 */
export interface PluginPageChrome {
  /**
   * Topbar title. Defaults to the plugin's nav-item label registered for the
   * same path, else the plugin's display name.
   */
  title?: string;
  /** Muted subtitle rendered next to the title. */
  subtitle?: string;
  /**
   * Curated icon name or plugin-owned component. Defaults to the matching nav
   * item's icon; unknown/missing names render no icon.
   */
  icon?: PluginSDK.PluginIcon;
  /** Where the topbar back link navigates (host default: "/"). */
  backHref?: string;
  /** Label for the back link (host default: "Kandev"). */
  backLabel?: string;
  /**
   * Component rendered on the right side of the topbar — use for dynamic
   * page actions (buttons, filters). Rendered with the host React instance.
   */
  actions?: ReactType.ComponentType;
}

/** Options accepted by `PluginRegistry.registerRoute`. */
export interface PluginRouteOptions {
  /**
   * Kandev-style title bar above the page. Default: enabled with derived
   * title. Pass a `PluginPageChrome` to configure it, or `false` to render
   * the route full-bleed and own the chrome yourself (e.g. with
   * `host.ui.PageTopbar`).
   */
  topbar?: boolean | PluginPageChrome;
}

/** Props supplied to a plugin-owned page inside Settings > Integrations. */
export interface PluginIntegrationSettingsProps {
  /** Explicit route workspace; omitted on the legacy global settings route. */
  workspaceId?: string;
}

/** Native integration-settings contribution owned by one active plugin. */
export interface IntegrationSettingsRegistration {
  /** URL-safe integration slug used under `/settings/.../integrations/{id}`. */
  id: string;
  label: string;
  description: string;
  /** Curated icon name or plugin-owned component. */
  icon?: PluginSDK.PluginIcon;
  Component: ReactType.ComponentType<PluginIntegrationSettingsProps>;
  /** Optional action rendered in the detail section header and index card.
   * Receives the routed workspace and the native surface that mounted it. */
  action?: ReactType.ComponentType<PluginSDK.IntegrationSettingsActionProps>;
}

/**
 * Named slot the host renders via `<PluginSlot name .../>`. Initial slots:
 * "task-sidebar", "settings-nav", "chat-input-actions"
 * (icon buttons in the chat composer toolbar, beside the model picker / mic /
 * send — receives `{ taskId, taskTitle, activeSessionId, sessionIds }` as
 * `slotProps`), "chat-submit-decoration" (a layer *over* the send button's own
 * box, for adornments that belong on the send affordance rather than beside it
 * — receives `ChatSubmitDecorationSlotProps`; the host positions the layer and
 * makes it `pointer-events-none`, see chat-submit-plugin-decoration.tsx),
 * "chat-top-bar" (session status/actions — receives `ChatTopBarSlotProps`;
 * phone contributions live in the shared menu), "main-top-bar"
 * (status/actions in the default app top bar on
 * the Home / Kanban / Tasks views, beside the CPU/DB metrics and the
 * view/display controls — the app-wide, task-agnostic counterpart to
 * "chat-top-bar"; receives `{ workspaceId, workspaceLabel, currentPage,
 * presentation }`). On phones, `presentation` is "mobile": contributions
 * live in the listing topbar menu with 44px touch targets and 16px SVG icons.
 * When task controls are present, each plugin's chat-top-bar registrations
 * replace its main-top-bar registrations in that menu. Listings and archived
 * tasks retain workspace controls; sidebar workspace actions stay independent.
 * Slots retain ownership of their controls and disclosure state; arbitrary
 * interactions do not dismiss the host menu. Desktop sizing stays unchanged.
 * "app-status-bar-left" / "app-status-bar-right" (receives
 * `AppStatusBarSlotProps` as `slotProps`), and
 * "plugin-personal-settings" (a member-visible personal contribution on the
 * plugin's own settings page, before shortcuts and installation settings —
 * receives `PluginPersonalSettingsSlotProps` as `slotProps`, including an optional
 * administrator-only installationForm mount point for the host editor and a
 * shortcutEditor mount point for each declared binding) and
 * "plugin-settings" (legacy administrator-only inline UI, above the
 * schema-driven settings form — receives `{ pluginId: string; status:
 * PluginStatus }`). Both slots are owner-scoped: the host renders only the
 * component registered by the plugin being viewed, so a plugin never appears on
 * another plugin's page and authors don't gate on the current id themselves.
 * "task-card-indicators" (small icon/badge rendered beside the PR status icon
 * on every kanban card — receives `{ taskId, workspaceId, workflowStepId }`
 * as `slotProps`), "task-card-tags" (its own row on every kanban card,
 * rendered below the badges row — for contributions too wide for the cramped
 * title-row `task-card-indicators` spot, e.g. a row of tag chips — receives
 * `TaskCardTagsSlotProps` as `slotProps`), "task-row-metadata" (compact,
 * read-only secondary metadata on sidebar and `/tasks` rows — receives
 * `TaskRowMetadataSlotProps` as `slotProps`), and "sidebar-workspace-actions"
 * (icon-button cluster in the sidebar's New Task row, after the built-in
 * Quick Terminal and Quick Chat actions, with the same action group exposed
 * through mobile navigation — receives `SidebarWorkspaceActionsSlotProps`
 * as `slotProps`). Not a closed union — hosts may register additional slot
 * names.
 */
export type PluginSlotName = string;

/**
 * Context the host passes to every app status item. `placement` is its
 * registration/default side; a user's saved order may render it on the other side.
 */
export type AppStatusBarSlotProps = {
  placement: "left" | "right";
  presentation: "bar" | "mobile-drawer";
  density: "full" | "compact";
  pathname: string;
  activeWorkspaceId: string | null;
  activeTaskId: string | null;
  activeSessionId: string | null;
};

/** Context the host passes to the `task-card-tags` slot on every kanban card. */
export type TaskCardTagsSlotProps = {
  taskId: string;
  workspaceId: string | null;
  workflowStepId: string | null;
};

/** Context passed to compact, plugin-agnostic task-row metadata contributions. */
export type TaskRowMetadataSlotProps = {
  taskId: string;
  workspaceId: string | null;
  workflowStepId: string | null;
  surface: "sidebar" | "task-list";
};

/** Context the host forwards to every `sidebar-workspace-actions` component. */
export type SidebarWorkspaceActionsSlotProps = {
  /** Active workspace for the current navigation surface. */
  workspaceId: string;
  /** Human-readable label of that workspace, when known. */
  workspaceLabel?: string;
  /** Desktop sidebar cluster or phone navigation action group. */
  presentation: "desktop" | "mobile";
};

/** Component registered for a named slot; receives host-provided `slotProps`. */
export type SlotComponent = ReactType.ComponentType<{ slotProps?: unknown }>;

/** WS action payload handler registered by a plugin. */
export type WsHandler = (payload: unknown) => void;

/** Resource IDs plus untrusted JSON accepted by a declared plugin action. */
export type PluginActionInput = PluginSDK.ActionInput;

/** Transport controls for an authenticated plugin action. */
export interface PluginActionOptions {
  signal?: AbortSignal;
}

/** A provider-neutral repository/pull-request description returned by URL inspection. */
export type RepositoryInspection = PluginSDK.RepositoryInspection;

/** Credential-free readiness returned by a workspace-scoped repository provider. */
export type RepositoryProviderAvailability = PluginSDK.RepositoryProviderAvailability;

/** Provider-neutral branch descriptor consumed by Kandev's branch picker. */
export type RepositoryProviderBranch = Awaited<
  ReturnType<PluginSDK.RepositoryProviderRegistration["listBranches"]>
>[number];

/** Host context passed to a registered provider after the checkout branch is pushed. */
export type RepositoryChangeRequestCreateContext = Parameters<
  NonNullable<PluginSDK.RepositoryProviderRegistration["createChangeRequest"]>
>[0];

/** Minimal result adapted back into Kandev's native create-change-request feedback. */
export type RepositoryChangeRequestCreateResult = Awaited<
  ReturnType<NonNullable<PluginSDK.RepositoryProviderRegistration["createChangeRequest"]>>
>;

export type RepositoryProviderPage = Extract<
  Awaited<ReturnType<PluginSDK.RepositoryProviderRegistration["listRepositories"]>>,
  { repositories: unknown }
>;

export type RepositoryProviderListResult = Awaited<
  ReturnType<PluginSDK.RepositoryProviderRegistration["listRepositories"]>
>;

/** Repository-provider functions receive a host-managed cancellation signal. */
export type RepositoryProviderRegistration = PluginSDK.RepositoryProviderRegistration;

/** Immutable current-task context supplied when a plugin action runs. */
export type PluginTaskActionContext = PluginSDK.TaskContext;

/** Native task-menu action supplied by a plugin. */
export type TaskActionRegistration = Parameters<PluginSDK.PluginRegistry["registerTaskAction"]>[0];

/** Normalized summary consumed by shared host review selectors and panels. */
export type ReviewTaskPipelineState = PluginSDK.ReviewTaskPipelineState;
export type ReviewTaskStatusCheck = PluginSDK.ReviewTaskStatusCheck;
export type ReviewTaskReviewSummary = NonNullable<PluginSDK.ReviewTaskStatus["review"]>;
/** Provider-neutral status rendered by the host in task topbar/composer chrome. */
export type ReviewTaskStatus = PluginSDK.ReviewTaskStatus;
export type ReviewItemSummary = PluginSDK.ReviewSummary;

/** Lightweight workspace link; rendered linked rows acquire a shared review-summary refresh. */
export type ReviewTaskAssociation = PluginSDK.ReviewTaskAssociation;

/** Verified UI context for removing one task-to-change-request association. */
export type ReviewUnlinkContext = Parameters<
  NonNullable<Parameters<PluginSDK.PluginRegistry["registerReviewProvider"]>[0]["unlink"]>
>[0];

/** Props supplied to a provider-owned panel inside the host review surface. */
export type PluginReviewPanelProps = Parameters<
  Parameters<PluginSDK.PluginRegistry["registerReviewProvider"]>[0]["ReviewPanel"]
>[0];

/** External-store review provider; lifecycle-safe because it registers no React hooks. */
export type ReviewProviderRegistration = Parameters<
  PluginSDK.PluginRegistry["registerReviewProvider"]
>[0];

export type PluginConversationAuthor = PluginSDK.PluginConversationAuthor;
export type PluginConversationSort = PluginSDK.PluginConversationSort;
export type PluginConversationMessage = PluginSDK.PluginConversationMessage;
export type PluginConversationTurn = PluginSDK.PluginConversationTurn;
export type PluginSessionMessagesQuery = PluginSDK.PluginSessionMessagesQuery;
export type PluginConversationErrorCode = PluginSDK.PluginConversationErrorCode;
export type PluginConversationError = PluginSDK.PluginConversationError;
export type PluginSessionMessagesState = PluginSDK.PluginSessionMessagesState;
export type PluginSessionTurnsState = PluginSDK.PluginSessionTurnsState;
export type PluginConversationApi = PluginSDK.PluginConversationApi;
export type PluginOpenMessageResult = PluginSDK.PluginOpenMessageResult;
export type PluginTaskPanelConversationCapability = PluginSDK.PluginTaskPanelConversationCapability;
export type PluginTaskPanelContext = PluginSDK.PluginTaskPanelContext;
export type PluginSessionKind = PluginSDK.PluginSessionKind;
/** Presentation context a task panel or kanban menu action renders under. */
export type PluginPresentation = "desktop" | "mobile";

/**
 * Props forwarded to every plugin component registered for the
 * `chat-submit-decoration` slot. Canonical host counterpart of the
 * `@kdlbs/plugin-sdk` export of the same name; the two are pinned together by
 * `sdk-contract.test.ts`.
 *
 * These are kandev session ids. Resolving them to an agent/ACP transcript id
 * is the plugin's job -- do it server-side in the plugin backend through the
 * Host data API, not here. See PLUGIN-API.md.
 */
export type ChatSubmitDecorationSlotProps = {
  /** Task the composer belongs to, or null for task-less quick chat. */
  taskId: string | null;
  /** Display title of the task, when known. */
  taskTitle?: string;
  /** Session the composer is currently bound to, or null before one exists. */
  activeSessionId: string | null;
  /** Every kandev session id on the task (includes `activeSessionId`). */
  sessionIds: string[];
  presentation: PluginPresentation;
  /** True while the composer is dispatching the current message. */
  isSending: boolean;
  /** True when the agent is mid-turn, so the next send queues behind it. */
  isAgentBusy: boolean;
  /** True when the send button itself is disabled. */
  disabled: boolean;
  /** True when plan mode is on (the button sends a plan request). */
  planModeEnabled: boolean;
};

/** Props passed to a `TaskPanelRegistration.Component`. */
export type PluginTaskPanelProps = PluginSDK.PluginTaskPanelProps;

/**
 * Registration accepted by `PluginRegistry.registerTaskPanel`: contributes a
 * dockview panel to the task workspace `+` (add panel) menu on desktop, and
 * (when `mobileEnabled`) the grouped Panels picker on a phone.
 */
export type TaskPanelRegistration = PluginSDK.TaskPanelRegistration;

/** Read-only context passed to `TaskMenuActionRegistration.visible`/`run`. */
export type PluginTaskMenuContext = PluginSDK.PluginTaskMenuContext;

/**
 * Registration accepted by `PluginRegistry.registerTaskMenuAction`:
 * contributes an item to the kanban card context/dropdown menu. Group
 * "edit" nests the item inside the card's `Edit` submenu; group "primary"
 * renders it as a flat, top-level menu item after the movement group and
 * before the `Archive`/`Delete` removal group.
 *
 * An action that declares `items` becomes a submenu: `label` is its
 * (unselectable) trigger, the returned children are its entries, and `run`
 * remains the fallback for a host that predates the field and for a build
 * whose `items` yields nothing usable.
 */
export type TaskMenuActionRegistration = PluginSDK.TaskMenuActionRegistration;

/** One child of a `TaskMenuActionRegistration` that declares `items`. */
export type TaskMenuSubItemRegistration = PluginSDK.TaskMenuSubItemRegistration;

/** Read-only context passed to `TaskFilterRegistration.matches`. */
export type PluginTaskFilterContext = Parameters<PluginSDK.TaskFilterRegistration["matches"]>[0];

/** One selectable option returned by `TaskFilterRegistration.getOptions`. */
export type PluginTaskFilterOption = PluginSDK.PluginTaskFilterOption;

/** Stable host identity for a plugin task filter (`pluginId:id`). */
export type PluginTaskFilterRegistrationKey = `${string}:${string}`;

/**
 * Registration accepted by `PluginRegistry.registerTaskFilter`: contributes
 * a filter section to the kanban board's Workflow/Repository filter
 * dropdown. Filtering is evaluated client-side against tasks already loaded
 * in the board's in-memory state — there is no host-side pagination or
 * backend query for this filter.
 */
export type TaskFilterRegistration = PluginSDK.TaskFilterRegistration;

/** A plugin-provided, client-side facet for sorting and grouping `/tasks`. */
export type TaskListFacetContext = PluginSDK.TaskListFacetContext;
export type TaskListFacetRegistration = PluginSDK.TaskListFacetRegistration;
export type TaskListFacetValue = PluginSDK.TaskListFacetValue;

/** Working file presentation in Changes, scoped to one repository and section. */
export type ChangesViewFile = PluginSDK.ChangesViewFile;
export type ChangesViewInput = PluginSDK.ChangesViewInput;
export type ChangesViewGroup = PluginSDK.ChangesViewGroup;
export type ChangesViewResult = PluginSDK.ChangesViewResult;
export type ChangesViewRegistration = PluginSDK.ChangesViewRegistration;

/** One entry returned by `host.storage.list`. */
export type PluginStorageEntry = PluginSDK.PluginStorageEntry;

/** Options accepted by `host.storage.set`/`delete`. */
export type PluginStorageSetOptions = NonNullable<Parameters<PluginSDK.PluginStorageApi["set"]>[4]>;

/** Per-user plugin storage scope — mirrors the backend's user-state routes. */
export type PluginStorageScope = PluginSDK.PluginStorageScope;

/**
 * `host.storage` — authenticated, per-user key/value storage backed by
 * `/api/plugins/{id}/user-state/...`. Every read/write is scoped to the
 * calling user; two users writing the same (scope, scopeId, key) never see
 * each other's value. Requires the plugin manifest to declare
 * `capabilities.user_state: true`.
 */
export type PluginStorageApi = PluginSDK.PluginStorageApi;

/** Payload delivered to a `host.storage.subscribe` handler. */
export type PluginUserStateChange = PluginSDK.PluginUserStateChange;

/** Thrown by `host.storage.set` when `ifUnmodifiedSince` conflicts (HTTP 409). */
export class PluginStorageConflictError extends Error {
  constructor() {
    super("plugin storage: value was modified since ifUnmodifiedSince");
    this.name = "PluginStorageConflictError";
  }
}

/** Options accepted by `host.openModal(...)`. */
export type PluginModalOptions = Parameters<PluginSDK.PluginHostApi["openModal"]>[0];

/** Handle returned by `host.openModal(...)`, used to close that modal instance. */
export type PluginModalHandle = ReturnType<PluginSDK.PluginHostApi["openModal"]>;

/** Provider-owned copy and submit behavior for Kandev's native task-link dialog. */
export type PluginTaskLinkDialogOptions = Parameters<
  PluginSDK.PluginHostApi["openTaskLinkDialog"]
>[0];

/** Selects a provider-owned task review in the native desktop or mobile review surface. */
export type PluginTaskReviewOptions = Parameters<PluginSDK.PluginHostApi["openTaskReview"]>[0];

/**
 * API surface passed as the second argument to `KandevPlugin.initialize`.
 * Plugins must render with `host.React` / `host.jsx` — no bundled React.
 */
export type PluginHostApi = PluginSDK.PluginHostApi & {
  /** Concrete host React instance; public plugins consume its structural SDK type. */
  React: typeof ReactType;
  jsx: typeof ReactType.createElement;
  /** Legacy internal-store bridge. External plugins must use `host.context`. */
  store: Pick<StoreApi<AppState>, "getState" | "setState" | "subscribe">;
  /** Concrete Kandev components backing the SDK's curated structural UI map. */
  ui: PluginUIApi & Record<string, unknown>;
  /** Card-only state and task helpers. Absent for installed plugins. */
  cardV1?: CardV1Api;
  useResponsiveBreakpoint: typeof useResponsiveBreakpoint;
};

/**
 * `host.toast` — sonner's `toast`. Typed structurally rather than as
 * `typeof import("sonner").toast` so a plugin's own type-checking does not
 * need sonner installed.
 */
export type PluginToastApi = PluginSDK.PluginToastApi;

export type PluginTranslationValues = PluginSDK.PluginTranslationValues;

export type PluginTranslationOptions = PluginSDK.PluginTranslationOptions;

export type PluginTranslationCatalogs = PluginSDK.PluginTranslationCatalogs;

export type PluginI18nApi = PluginSDK.PluginI18nApi;

/** `host.utils` — shared helpers a plugin would otherwise reimplement. */
export type PluginUtilsApi = PluginSDK.PluginHostApi["utils"];

/**
 * Registry surface passed as the first argument to `KandevPlugin.initialize`.
 * Each plugin receives an instance scoped to its own pluginId — the
 * registrations are tracked internally so the host can bulk-revoke them on
 * disable (see `apps/web/lib/plugins/registry.ts`).
 */
export type PluginRegistry = PluginSDK.PluginRegistry;

/** Shape every plugin bundle registers via `window.registerKandevPlugin(id, plugin)`. */
export interface KandevPlugin {
  initialize(registry: PluginRegistry, host: PluginHostApi): void | Promise<void>;
  destroy?(): void;
}
