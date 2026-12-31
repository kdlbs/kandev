/**
 * Public, runtime-free frontend contract for Kandev plugins.
 *
 * This package deliberately has no imports from React, the Kandev web
 * application, Zustand, or host UI implementation modules. Plugins receive
 * all runtime values during initialize and use these structural types at
 * compile time only.
 */

/** Host-resolved complete grouping, distinct from page-local task-list facets. */
export type SidebarGroupingReference = `plugin:${string}:${string}`;
export interface SidebarGroupingProvider {
  reference: SidebarGroupingReference;
  label: string;
  labelKey?: string;
  generation: string;
}
export interface SidebarGroupingSnapshot {
  version: 1;
  revision: string;
  complete: true;
  groups: Array<{ id: string; label: string; color?: string }>;
  memberships: Array<{ task_id: string; group_id: string }>;
}
export type HostNode = unknown;
// `any` is deliberate at these two React compatibility seams. Reproducing
// React's overloaded createElement and recursive ReactNode types would make
// this runtime-free package depend on React's private type graph again.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type ElementFactory = (...args: any[]) => HostNode;
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type Component<Props = {}> = (props: Props) => any;
export type HostComponent = unknown;

/** A subset of the real host button that preserves pointer capture for plugins. */
export interface PluginActionElement extends EventTarget {
  disabled: boolean;
  click(): void;
  focus(options?: FocusOptions): void;
  blur(): void;
  setPointerCapture(pointerId: number): void;
  releasePointerCapture(pointerId: number): void;
  hasPointerCapture(pointerId: number): boolean;
}

export interface PluginActionEvent<Target extends PluginActionElement = PluginActionElement> {
  currentTarget: Target;
  target: EventTarget;
  preventDefault(): void;
  stopPropagation(): void;
}

export interface PluginActionMouseEvent extends PluginActionEvent {
  button: number;
  buttons: number;
  clientX: number;
  clientY: number;
  altKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
}

export interface PluginActionPointerEvent extends PluginActionMouseEvent {
  pointerId: number;
  pointerType: string;
  isPrimary: boolean;
}

export interface PluginActionKeyboardEvent extends PluginActionEvent {
  key: string;
  code: string;
  repeat: boolean;
  altKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
}

export interface PluginActionFocusEvent extends PluginActionEvent {
  relatedTarget: EventTarget | null;
}

export type PluginActionEventHandler<Event extends PluginActionEvent> = {
  bivarianceHack(event: Event): void;
}["bivarianceHack"];

export type PluginActionRef =
  | {
      bivarianceHack(instance: PluginActionElement | null): void;
    }["bivarianceHack"]
  | { readonly current: PluginActionElement | null };

/** Props accepted by the host-owned action control in supported plugin slots. */
export interface PluginActionProps {
  /** Localized, stable accessible name. */
  label: string;
  /** Decorative icon or custom glyph, rendered inside the host-owned icon box. */
  icon?: HostNode;
  /** Optional visible value or short label. */
  text?: string;
  /** Optional short decorative badge. */
  badge?: string;
  tone?: "neutral" | "success" | "warning" | "danger";
  pressed?: boolean;
  disabled?: boolean;
  /** Shows activity feedback but does not disable the action. */
  busy?: boolean;
  /** Empty disables the host tooltip. Icon-only actions default to `label`. */
  tooltip?: string;
  ref?: PluginActionRef;
  id?: string;
  "aria-expanded"?: boolean;
  "aria-controls"?: string;
  "aria-haspopup"?: boolean | "menu" | "listbox" | "tree" | "grid" | "dialog";
  "aria-describedby"?: string;
  "data-testid"?: string;
  "data-state"?: string;
  "data-side"?: "top" | "right" | "bottom" | "left";
  "data-align"?: "start" | "center" | "end";
  "data-disabled"?: boolean | string;
  onClick?: PluginActionEventHandler<PluginActionMouseEvent>;
  onFocus?: PluginActionEventHandler<PluginActionFocusEvent>;
  onBlur?: PluginActionEventHandler<PluginActionFocusEvent>;
  onKeyDown?: PluginActionEventHandler<PluginActionKeyboardEvent>;
  onPointerDown?: PluginActionEventHandler<PluginActionPointerEvent>;
  onPointerUp?: PluginActionEventHandler<PluginActionPointerEvent>;
  onPointerCancel?: PluginActionEventHandler<PluginActionPointerEvent>;
  onPointerEnter?: PluginActionEventHandler<PluginActionPointerEvent>;
  onPointerMove?: PluginActionEventHandler<PluginActionPointerEvent>;
  onPointerLeave?: PluginActionEventHandler<PluginActionPointerEvent>;
  onLostPointerCapture?: PluginActionEventHandler<PluginActionPointerEvent>;
  onMouseEnter?: PluginActionEventHandler<PluginActionMouseEvent>;
  onMouseLeave?: PluginActionEventHandler<PluginActionMouseEvent>;
}

/** Immutable task identity passed to a task-create completion handler. */
export interface PluginTaskCreatedIdentity {
  readonly id: string;
  readonly workspace_id: string;
}

/** Handler invoked after its owning create dialog successfully creates a task. */
export type PluginTaskCreatedHandler = (task: PluginTaskCreatedIdentity) => void | Promise<void>;

/** Registers a task-created handler for the lifetime of its slot contribution. */
export type RegisterPluginTaskCreatedHandler = (handler: PluginTaskCreatedHandler) => () => void;

export type PluginComposerSurface = "task-chat" | "quick-chat" | "task-create" | "new-session";

export type PluginComposerSubmitResult =
  | { status: "submitted" }
  | { status: "blocked"; reason?: string }
  | { status: "unavailable" };

export type PluginComposerInterruptResult = { status: "cancelled" | "idle" | "unavailable" };

export interface PluginComposerCapability {
  insertText(text: string): { status: "inserted" | "ignored" | "unavailable" };
  focus(): { status: "focused" | "unavailable" };
  submit(): Promise<PluginComposerSubmitResult>;
  /** Inserts one newline at the caret. */
  insertLineBreak?(): { status: "inserted" | "unavailable" };
  /**
   * Reverts the latest change made through this capability. Call it again for
   * earlier changes. Returns "nothing" when no change is left or the draft was
   * edited since, so user edits are never overwritten. A send clears the history.
   */
  undo?(): { status: "undone" | "nothing" | "unavailable" };
  /** Empties the draft text and keeps attachments. `undo` restores the text. */
  clear?(): { status: "cleared" | "nothing" | "unavailable" };
  /** Requests interruption for the current verified turn on supported chat composers. */
  interrupt?(signal: AbortSignal): Promise<PluginComposerInterruptResult>;
}

/** Typed context passed to native composer action slots. */
export interface PluginComposerSlotProps {
  surface: PluginComposerSurface;
  presentation: "desktop" | "mobile";
  taskId: string | null;
  taskTitle?: string;
  activeSessionId: string | null;
  sessionIds: string[];
  disabled: boolean;
  submittable: boolean;
  disabledReason?: string;
  composer: PluginComposerCapability;
  /**
   * Present only on create-mode `task-create-input-actions`. The returned
   * cleanup unregisters the callback when the slot contribution unmounts.
   */
  registerTaskCreatedHandler?: RegisterPluginTaskCreatedHandler;
}
export interface PluginActionGroupProps {
  children?: HostNode;
  label?: string;
}

export interface PluginIconProps {
  className?: string;
  "aria-hidden"?: boolean | "true" | "false";
}

/** Curated host icon name or a plugin-owned component rendered with host React. */
export type PluginIcon = string | Component<PluginIconProps>;

/** Placement for a registered nav item; see `PluginRegistry.registerNavItem`. */
export type PluginNavSection = "main" | "settings" | "integrations" | "sidebar-footer";

/**
 * Context for the `main-top-bar` slot. Phone listing contributions live in the
 * menu with 44px touch targets; interactions retain the slot's local state.
 * On phones with task controls, the same plugin's chat-top-bar replaces this
 * slot once it renders content. Null-rendering task controls retain this
 * fallback. Listings and archived tasks retain the workspace toolbar.
 */
export interface MainTopBarSlotProps {
  workspaceId: string | null;
  workspaceLabel?: string;
  currentPage: "kanban" | "tasks";
  presentation: "desktop" | "mobile";
}

/**
 * Context for the `chat-top-bar` slot. Phone task contributions live in the
 * shared menu; tablet and desktop contributions remain inline in the top bar.
 * When task controls are present, every registration in this slot renders
 * instead of the same plugin's main-top-bar registrations in the phone menu.
 */
export interface ChatTopBarSlotProps {
  /** Task the top bar belongs to, or null before one exists. */
  taskId: string | null;
  /** Display title of the task, when known. */
  taskTitle?: string;
  /** Workspace the task lives in, when known. */
  workspaceId: string | null;
  /** Session the top bar is currently bound to, or null before one exists. */
  activeSessionId: string | null;
  /** Every Kandev session id on the task, including `activeSessionId`. */
  sessionIds: string[];
  /** Host surface that mounted the contribution. */
  presentation: "desktop" | "mobile";
}

/**
 * Context passed to components registered for the `chat-submit-decoration`
 * slot, which renders *over* the chat composer's send button rather than
 * beside it. The host positions the layer against the button's box and makes
 * it `pointer-events-none`. Keep decorations inert when possible; hover or
 * focus disclosure can observe the host button from an effect. A decoration
 * renders inside the layer, not beside the button, and `pointer-events-auto`
 * is a last resort for a separate hit target that does not obstruct send.
 */
export interface ChatSubmitDecorationSlotProps {
  /** Task the composer belongs to, or null for task-less quick chat. */
  taskId: string | null;
  /** Display title of the task, when known. */
  taskTitle?: string;
  /** Session the composer is currently bound to, or null before one exists. */
  activeSessionId: string | null;
  /** Every kandev session id on the task (includes `activeSessionId`). */
  sessionIds: string[];
  presentation: "desktop" | "mobile";
  /** True while the composer is dispatching the current message. */
  isSending: boolean;
  /** True when the agent is mid-turn, so the next send queues behind it. */
  isAgentBusy: boolean;
  /** True when the send button itself is disabled. */
  disabled: boolean;
  /** True when plan mode is on (the button sends a plan request). */
  planModeEnabled: boolean;
}

export type StateUpdater<Value> = Value | ((previous: Value) => Value);
export type StateSetter<Value> = (value: StateUpdater<Value>) => void;

export interface MutableRef<Value> {
  current: Value;
}

export interface ResponsiveBreakpoint {
  isMobile: boolean;
  usesDesktopWorkbench?: boolean;
}

/** React-compatible primitives supplied by the host; no React package is required to consume them. */
export interface HostReact {
  readonly Fragment: HostComponent;
  createElement: ElementFactory;
  useState<Value>(initialValue: Value | (() => Value)): [Value, StateSetter<Value>];
  useEffect(effect: () => void | (() => void), dependencies?: readonly unknown[]): void;
  useLayoutEffect(effect: () => void | (() => void), dependencies?: readonly unknown[]): void;
  useMemo<Value>(factory: () => Value, dependencies: readonly unknown[]): Value;
  useCallback<Callback extends (...args: never[]) => unknown>(
    callback: Callback,
    dependencies: readonly unknown[],
  ): Callback;
  useRef<Value>(initialValue: Value): MutableRef<Value>;
}

export interface ActionInput {
  notificationProviderId?: string;
  notificationFormatter?: NotificationFormatterActionContext;
  workspaceId?: string;
  taskId?: string;
  sessionId?: string;
  repositoryId?: string;
  body?: unknown;
}

export interface NotificationFormatterActionContext {
  installationId: string;
  formatterKey: string;
  expectedBindingRevision: string;
  mode: "candidate" | "active";
}

/** Content-extension declaration selected for an owned notification provider. */
export interface NotificationFormatterChoice {
  plugin_id: string;
  installation_id: string;
  key: string;
  version: string;
}

export interface NotificationFormatterBinding {
  provider_id: string;
  provider_type: string;
  plugin_id: string;
  installation_id: string;
  formatter_key: string;
  configuration_revision: string;
  digest: string;
  revision: string;
}

/** Props for the owner-isolated notification-formatter slot. The backend
 * reauthorizes provider and installation identity for every operation. */
export interface NotificationFormatterSlotProps {
  provider: { id: string; name: string; type: string; events: readonly string[] };
  events: readonly string[];
  formatter: NotificationFormatterChoice;
  binding: NotificationFormatterBinding | null;
  /** Register selection-only drafts with shared Save; first activation stays explicit. */
  selectionChanged?: boolean;
  activateConfiguration(
    prepared: { revision: string; digest: string },
    expectedBindingRevision: string,
  ): Promise<NotificationFormatterBinding>;
  reload(): Promise<void>;
  readActiveBinding(): Promise<NotificationFormatterBinding | null>;
  previewConfiguration(
    draft: unknown,
    event: string,
    sample: string,
    signal?: AbortSignal,
  ): Promise<{ title: string; body: string; used_fallback: boolean }>;
}

export interface PluginHostRepository {
  id: string;
  workspace_id: string;
  name: string;
  provider: string;
  source_type?: string;
  provider_repo_id?: string;
  provider_host?: string;
  provider_scope?: string;
  provider_owner?: string;
  provider_name?: string;
  remote_url?: string;
  default_branch?: string;
}

export interface TaskCreationStep {
  id: string;
  title: string;
  events?: Record<string, unknown>;
}

export interface TaskCreationContext {
  workspaceId: string;
  workflowId: string;
  defaultStepId: string;
  steps: readonly TaskCreationStep[];
  repositories: readonly PluginHostRepository[];
}

export interface RepositoryIdentityInput {
  workspaceId: string;
  providerId: string;
  providerScope: string;
  providerRepositoryId: string;
}

/** Display name for a workspace that is currently available to the user. */
export interface PluginWorkspaceLabel {
  id: string;
  label: string;
}

/** Provider-neutral reads that replace knowledge of Kandev's private app store. */
export interface PluginContextApi {
  getActiveWorkspaceId(): string | undefined;
  subscribeActiveWorkspace(listener: (workspaceId: string | undefined) => void): () => void;
  /** Returns the ids of all workspaces currently available to the user. */
  getWorkspaceIds(): readonly string[];
  /** Notifies the plugin when the available workspace ids change. */
  subscribeWorkspaces(listener: (workspaceIds: readonly string[]) => void): () => void;
  /** Optional on older Hosts; returns labels only for currently available workspaces. */
  getWorkspaceLabels?(): readonly PluginWorkspaceLabel[];
  /** Optional on older Hosts; notifies when a visible workspace label changes. */
  subscribeWorkspaceLabels?(
    listener: (workspaces: readonly PluginWorkspaceLabel[]) => void,
  ): () => void;
  getTaskCreationContext(workspaceId: string): TaskCreationContext | null;
  subscribeTaskCreationContext(
    workspaceId: string,
    listener: (context: TaskCreationContext | null) => void,
  ): () => void;
  resolveRepositoryId(identity: RepositoryIdentityInput): string | undefined;
}

export interface RepositoryInspection {
  providerId: string;
  providerHost: string;
  providerScope?: string;
  ownerOrProject: string;
  repositoryId: string;
  repositoryName: string;
  cloneUrl: string;
  defaultBranch?: string;
  baseBranch?: string;
  headBranch?: string;
  pullRequest?: { number: number; title: string };
}

export interface RepositoryProviderAvailability {
  configured: boolean;
  enabled: boolean;
  tested: boolean;
}

export interface RepositoryProviderRegistration {
  id: string;
  label: string;
  icon?: PluginIcon;
  /** Credential-free workspace readiness. All three values must be true to browse. */
  getAvailability?(context: {
    workspaceId: string;
    signal: AbortSignal;
  }): Promise<RepositoryProviderAvailability>;
  listRepositories(context: {
    workspaceId: string;
    query?: string;
    cursor?: string;
    limit?: number;
    signal: AbortSignal;
  }): Promise<
    RepositoryInspection[] | { repositories: RepositoryInspection[]; nextCursor?: string }
  >;
  /** Optional cheap hint only; inspectURL is the ownership authority. */
  matchesURL?(url: string): boolean;
  listBranches(context: {
    workspaceId: string;
    repository: RepositoryInspection;
    signal: AbortSignal;
  }): Promise<Array<{ name: string }>>;
  inspectURL(context: {
    workspaceId: string;
    url: string;
    signal: AbortSignal;
  }): Promise<RepositoryInspection | null>;
  supportsDraft?: boolean;
  createChangeRequest?(context: {
    workspaceId: string;
    taskId: string;
    sessionId: string;
    repositoryId: string;
    repository: PluginHostRepository;
    title: string;
    body: string;
    baseBranch?: string;
    draft: boolean;
    signal: AbortSignal;
  }): Promise<{
    url: string;
    provider?: string;
    output?: string;
    linked?: boolean;
    associationError?: string;
  }>;
}

export interface TaskContext {
  workspaceId: string;
  taskId: string;
  repositories: readonly PluginHostRepository[];
  pathname: string;
  presentation: "desktop" | "mobile";
}

export type ReviewTaskPipelineState = "success" | "failure" | "pending" | "neutral";

export interface ReviewTaskStatusCheck {
  id: string;
  label: string;
  state: ReviewTaskPipelineState;
  detail?: string;
  url?: string;
}

export interface ReviewTaskStatus {
  number: number | string;
  state: "open" | "merged" | "closed" | "draft";
  pipelineState: ReviewTaskPipelineState;
  checks: readonly ReviewTaskStatusCheck[];
  review?: {
    state: "approved" | "changes_requested" | "pending";
    approved: number;
    required?: number;
    requested?: number;
  };
  unresolvedComments?: number;
  loading?: boolean;
  error?: string;
  updatedAt?: number;
}

export interface ReviewSummary {
  providerId: string;
  reviewKey: string;
  title: string;
  url: string;
  connectionScope: string;
  repositoryId: string;
  changeRequestNumber: string | number;
  state: string;
  statusBadge?: { label: string; tone?: string };
  taskStatus?: ReviewTaskStatus;
}

export interface ReviewTaskAssociation {
  providerId: string;
  taskId: string;
  reviewKey: string;
  connectionScope: string;
  repositoryId: string;
  changeRequestNumber: string | number;
}

export interface QueryState<T> {
  data: T | null;
  loading: boolean;
  error: string | null;
  lastFetchedAt: Date | null;
  refresh(): void;
}

export interface PluginPageChrome {
  title?: string;
  subtitle?: string;
  icon?: PluginIcon;
  backHref?: string;
  backLabel?: string;
  actions?: Component;
}

export interface PluginRouteOptions {
  topbar?: boolean | PluginPageChrome;
}

export type PluginSessionKind = "managed" | "passthrough" | null;
export type PluginConversationAuthor = "user" | "agent";
export type PluginConversationSort = "asc" | "desc";

export interface PluginConversationMessage {
  id: string;
  taskId: string | null;
  sessionId: string;
  turnId?: string;
  authorType: PluginConversationAuthor;
  type: string;
  content: string;
  createdAt: string;
  updatedAt: string;
  promptIndex?: number;
  senderTaskId?: string;
}

export interface PluginConversationTurn {
  id: string;
  taskId: string | null;
  sessionId: string;
  startedAt: string;
  completedAt?: string;
  updatedAt: string;
}

export interface PluginSessionMessagesQuery {
  sessionId: string | null;
  taskId?: string | null;
  authorTypes?: readonly PluginConversationAuthor[];
  sort?: PluginConversationSort;
  pageSize?: number;
}

export type PluginConversationErrorCode =
  | "unauthenticated"
  | "not_found"
  | "invalid_query"
  | "upstream_failure";

export interface PluginConversationError {
  code: PluginConversationErrorCode;
  message: string;
  retryable: boolean;
}

export interface PluginSessionMessagesState {
  messages: readonly PluginConversationMessage[];
  loading: boolean;
  hydrated: boolean;
  loadingMore: boolean;
  error: PluginConversationError | null;
  hasMore: boolean;
  removed: boolean;
  loadMore(): Promise<number>;
  retry(): void;
}

export interface PluginSessionTurnsState {
  turns: readonly PluginConversationTurn[];
  loading: boolean;
  hydrated: boolean;
  error: PluginConversationError | null;
  removed: boolean;
  retry(): void;
}

export interface PluginConversationApi {
  useSessionMessages(query: PluginSessionMessagesQuery): PluginSessionMessagesState;
  useSessionTurns(sessionId: string | null, taskId?: string | null): PluginSessionTurnsState;
  useMessageFavorite(sessionId: string | null, messageId: string): boolean;
}

export interface PluginTaskStatusSnapshot {
  taskId: string;
  title: string;
  state: string;
  workflowStepId?: string;
  statusSummary?: {
    revision: number;
    foregroundActivity?: string;
    activeSubagentCount?: number;
    queuedPromptCount?: number;
    completionGate?: { verifiedCount: number; criteriaCount: number; blocked: boolean };
    activeError?: { preview: string; category?: string };
  } | null;
}

export interface PluginTaskUsageSnapshot {
  taskId: string;
  sessionId?: string;
  tokensIn: number;
  tokensCachedRead: number;
  tokensCachedWrite: number;
  tokensOut: number;
  tokensThought: number;
  tokensTotal: number;
  /** Hundredths of a cent, as returned by Kandev's task usage API. */
  costSubcents: number;
  eventCount: number;
  estimatedEventCount: number;
  unpricedEventCount: number;
  outputTokensComplete: boolean;
  firstEventAt?: string | null;
  lastEventAt?: string | null;
}

export interface PluginQueryState<Value> {
  data: Value | null;
  loading: boolean;
  error: string | null;
  refetch(): Promise<void>;
}

export interface PluginHostQueriesApi {
  useTaskStatus(taskId: string | null): PluginQueryState<PluginTaskStatusSnapshot>;
  useTaskUsage(
    taskId: string | null,
    sessionId?: string | null,
  ): PluginQueryState<PluginTaskUsageSnapshot>;
}

/** Outcome of a host data command: done, refused, or not possible right now. */
export type PluginDataResult = "ok" | "denied" | "unavailable";

/** Immutable read state exposed by a `host.dataV1` resource. */
export type PluginDataSnapshot<T> =
  | { kind: "loading" }
  | { kind: "ready"; value: T }
  | { kind: "error"; code: "denied" | "offline" | "unavailable" | "invalidCursor" };

/** Shared live read for `useSyncExternalStore`; identity stays stable until a change. */
export interface PluginDataResource<T> {
  getSnapshot(): PluginDataSnapshot<T>;
  subscribe(onChange: () => void): () => void;
  refetch(): Promise<void>;
}

/** Agent session states, with UNKNOWN for values added by a newer host. */
export type PluginDataState =
  | "CREATED"
  | "STARTING"
  | "RUNNING"
  | "IDLE"
  | "WAITING_FOR_INPUT"
  | "COMPLETED"
  | "FAILED"
  | "CANCELLED"
  | "UNKNOWN";

export interface PluginDataTask {
  id: string;
  title: string;
  workflowId: string;
  stepId: string;
  version: string;
}

/** What an open task's agent sessions are doing right now. */
export type PluginDataActivity = "working" | "background" | "waiting" | "";

export interface PluginDataOpenTask extends PluginDataTask {
  state: string;
  stepName: string;
  stepOrder: number;
  activity: PluginDataActivity;
}

export interface PluginDataOpenStep {
  name: string;
  order: number;
}

export interface PluginDataOpenTasks {
  items: readonly PluginDataOpenTask[];
  total: number;
  steps?: readonly PluginDataOpenStep[];
}

export interface PluginDataOpenTasksResource extends PluginDataResource<PluginDataOpenTasks> {
  loadMore(): Promise<void>;
}

export interface PluginDataSession {
  id: string;
  taskId: string;
  agentLabel: string;
  state: PluginDataState;
}

export type PluginDataStatus = Pick<PluginDataSession, "agentLabel" | "state">;

export interface PluginDataPage<T> {
  items: readonly T[];
  next?: string;
}

/** Browser reads and navigation for typed plugin views. Every read is authorized by the host. */
export interface PluginDataV1 {
  selectedAgent(): PluginDataResource<PluginDataStatus | null>;
  tasks(workflowId: string, cursor?: string): PluginDataResource<PluginDataPage<PluginDataTask>>;
  sessions(taskId: string, cursor?: string): PluginDataResource<PluginDataPage<PluginDataSession>>;
  /** The workspace's open tasks. Optional on older runtimes. */
  openTasks?(): PluginDataOpenTasksResource;
  openTask(taskId: string, sessionId?: string): Promise<PluginDataResult>;
  openChat(): Promise<PluginDataResult>;
}

export type PluginManagedConversationState =
  | "loading"
  | "ready"
  | "paused"
  | "disconnected"
  | "revoked"
  | "unsupported"
  | "unavailable"
  | "detached";

export interface PluginManagedConversationOption {
  id: string;
  label: string;
  description?: string;
}

export interface PluginManagedConversationQuestion {
  id: string;
  title: string;
  prompt?: string;
  options?: readonly PluginManagedConversationOption[];
}

export interface PluginManagedConversationClarificationAnswer {
  questionId: string;
  selectedOptions?: readonly string[];
  customText?: string;
}

export interface PluginManagedConversationInteraction {
  id: string;
  kind: "permission" | "clarification";
  title: string;
  context?: string;
  expectedResourceVersion: string;
  options?: readonly PluginManagedConversationOption[];
  questions?: readonly PluginManagedConversationQuestion[];
  agentDisconnected?: boolean;
}

export interface PluginManagedConversationSnapshot {
  workspaceId: string;
  instanceKey: string;
  taskId: string;
  sessionId: string | null;
  /** Host conversation revision for managed input and lifecycle commands. */
  revision: number;
  /** Current session resource version used by safe execution recovery. */
  sessionResourceVersion: string;
  executionId?: string;
  sessionState?: string;
  state: PluginManagedConversationState;
  readOnly?: boolean;
  statusReason?: string;
  recoverySupported?: boolean;
  recoveryReason?: string;
  pendingInteractions: readonly PluginManagedConversationInteraction[];
}

export interface PluginManagedConversationInputIntent {
  requestId: string;
  idempotencyKey: string;
  occurrenceKey: string;
  origin: "human";
  payload: string;
}

export interface PluginManagedConversationController {
  getStatus(): Promise<PluginManagedConversationSnapshot>;
  listInputs(input: { sequenceCursor: number; limit: number }): Promise<{
    inputs: readonly PluginHostV2ManagedAgentInputReceipt[];
    nextSequenceCursor: number;
    hasMore: boolean;
  }>;
  enqueue(
    input: PluginManagedConversationInputIntent & { expectedConversationRevision: number },
  ): Promise<{
    receipt: PluginHostV2ManagedAgentInputReceipt;
  }>;
  cancelInput(input: {
    requestId: string;
    idempotencyKey: string;
    expectedConversationRevision: number;
    hostInputId: string;
    expectedExecutionId?: string;
  }): Promise<{ receipt: PluginHostV2ManagedAgentInputReceipt }>;
  setPaused(input: {
    requestId: string;
    idempotencyKey: string;
    expectedConversationRevision: number;
    paused: boolean;
  }): Promise<PluginManagedConversationSnapshot>;
  recover(input: {
    requestId: string;
    idempotencyKey: string;
    expectedConversationRevision: number;
    expectedSessionResourceVersion: string;
    expectedExecutionId: string;
  }): Promise<PluginManagedConversationSnapshot>;
  respondToPermission(input: {
    requestId: string;
    interactionId: string;
    expectedResourceVersion: string;
    optionId?: string;
    cancelled?: boolean;
    humanResponseReceiptId: string;
  }): Promise<void>;
  answerClarification(input: {
    requestId: string;
    interactionId: string;
    expectedResourceVersion: string;
    answers: readonly PluginManagedConversationClarificationAnswer[];
    humanResponseReceiptId: string;
  }): Promise<void>;
}

export interface PluginManagedConversationInstance {
  key: string;
  label: string;
}

export interface PluginWorkspaceAgentChatProps {
  conversation: PluginManagedConversationSnapshot;
  controller: PluginManagedConversationController;
  instances?: readonly PluginManagedConversationInstance[];
  onSelectInstance?(instanceKey: string): void;
  tasksPanel?: HostNode;
  outcomesPanel?: HostNode;
  onStatus?(status: PluginManagedConversationSnapshot): void;
}

export interface PluginHumanInteractionResponseInput {
  workspaceId: string;
  interactionId: string;
  expectedResourceVersion: string;
  response:
    | { kind: "permission"; optionId: string; cancelled?: false }
    | { kind: "permission"; optionId?: never; cancelled: true }
    | {
        kind: "clarification";
        answers: readonly PluginManagedConversationClarificationAnswer[];
      };
}

export interface PluginHostInteractionsApi {
  /** Issues a short-lived receipt for an authenticated human response. */
  issueResponseReceipt(input: PluginHumanInteractionResponseInput): Promise<{
    id: string;
    interactionId: string;
    resourceVersion: string;
    expiresAt: string;
  }>;
}

export interface PluginWorkspaceTaskSurfaceProps {
  taskId: string;
}

export interface PluginWorkspaceTaskUsageProps extends PluginWorkspaceTaskSurfaceProps {
  sessionId?: string | null;
}

export type PluginOpenMessageResult = { status: "accepted" | "unavailable" };

export interface PluginTaskPanelConversationCapability {
  openMessage(messageId: string): PluginOpenMessageResult;
  history: PluginConversationApi;
}

export interface PluginTaskPanelContext {
  taskId: string;
  /**
   * Workspace of `taskId`, not the workspace that is active in global
   * navigation. Use it for the task's workspace settings.
   */
  workspaceId: string;
  sessionId: string | null;
  sessionKind: PluginSessionKind;
  presentation: "desktop" | "mobile";
}

export interface PluginTaskPanelProps extends PluginTaskPanelContext {
  panelId: string;
  conversation: PluginTaskPanelConversationCapability;
}

export interface TaskPanelRegistration {
  id: string;
  title: string;
  titleKey?: string;
  icon?: PluginIcon;
  Component: Component<PluginTaskPanelProps>;
  mobileEnabled?: boolean;
  visible?(context: PluginTaskPanelContext): boolean;
}

export interface PluginTaskMenuContext {
  workspaceId: string;
  taskId: string;
  taskTitle: string;
  workflowStepId: string | null;
  presentation: "desktop" | "mobile";
}

/**
 * One child of a task menu action that declares `items`. Unlike the parent
 * action, an item is never registered on its own: it exists only inside its
 * parent's submenu, so it has no `group`, no `visible`, and its own nesting is
 * not supported (one level deep).
 */
export interface TaskMenuSubItemRegistration {
  /** Unique within the parent action; contributes to the menu entry's React key. */
  id: string;
  label: string;
  icon?: PluginIcon;
  disabled?: boolean;
  run(context: PluginTaskMenuContext): void | Promise<void>;
}

export interface TaskMenuActionRegistration {
  id: string;
  label: string;
  icon?: PluginIcon;
  group: "edit" | "primary";
  visible?(context: PluginTaskMenuContext): boolean;
  /**
   * Declaring this turns the action into a submenu: the host renders `label`
   * as an unselectable submenu trigger and calls `items(context)` to get its
   * children, in the returned order. It must be synchronous and cheap: the
   * host cannot await a menu item, and it builds a card's or row's entries on
   * every render — a card's dropdown and context variants are built from one
   * evaluation, whether or not a menu is open — so an implementation that
   * scans or sorts should memoize on the state it reads.
   *
   * `run` then serves as the fallback for a host that predates submenus (it
   * ignores this field and renders the flat item) and for a build where
   * `items` yields nothing usable: an empty list, or a throw (caught,
   * logged, and treated as empty). Either way the action stays reachable
   * instead of becoming a trigger with no children.
   */
  items?(context: PluginTaskMenuContext): readonly TaskMenuSubItemRegistration[];
  /** A rejection is caught and logged; the menu closes either way. */
  run(context: PluginTaskMenuContext): void | Promise<void>;
}

export interface PluginTaskFilterOption {
  value: string;
  label: string;
  color?: string;
}

export interface TaskFilterRegistration {
  id: string;
  label: string;
  getOptions(): PluginTaskFilterOption[];
  matches(context: { taskId: string }, selected: string[]): boolean;
}

export interface TaskListFacetValue {
  value: string;
  label: string;
  color?: string;
}

export interface TaskListFacetContext {
  taskId: string;
  workspaceId?: string;
}

/** A synchronous, page-local facet contribution for the host task list. */
export interface TaskListFacetRegistration {
  id: string;
  label: string;
  getValues(context: TaskListFacetContext): readonly TaskListFacetValue[];
  subscribe?(listener: () => void): () => void;
}

export interface ChangesViewFile {
  /** Opaque identity for this render call. Return it unchanged in fileIds. */
  readonly id: string;
  readonly path: string;
  readonly status: string;
}

/** Visible working files for one repository and staging section. */
export interface ChangesViewInput {
  readonly repositoryName: string;
  readonly section: "staged" | "unstaged";
  readonly files: readonly ChangesViewFile[];
}

export interface ChangesViewGroup {
  readonly id: string;
  readonly label: string;
  readonly fileIds: readonly string[];
}

/** Ordered, nonempty groups must include each input file ID exactly once. */
export type ChangesViewResult =
  | { readonly kind: "native" }
  | { readonly kind: "groups"; readonly groups: readonly ChangesViewGroup[] };

/** A pure, synchronous layout for core.changes.workingFiles. */
export interface ChangesViewRegistration {
  readonly version: 1;
  /** Plugin-local lowercase letters and digits, with optional hyphen separators. */
  readonly id: string;
  readonly label: string;
  readonly render: (input: ChangesViewInput) => ChangesViewResult;
}

export type PluginStorageScope = "instance" | "workspace" | "task" | "session" | "repository";

export interface PluginStorageEntry {
  key: string;
  value: unknown;
  updatedAt: string;
}

export interface PluginUserStateChange {
  scope: PluginStorageScope;
  scopeId: string;
  key: string;
  updatedAt: string;
  deleted?: boolean;
}

export interface PluginStorageApi {
  get(
    scope: PluginStorageScope,
    scopeId: string,
    key: string,
    options?: { signal?: AbortSignal },
  ): Promise<PluginStorageEntry | undefined>;
  set(
    scope: PluginStorageScope,
    scopeId: string,
    key: string,
    value: unknown,
    options?: { signal?: AbortSignal; writerId?: string; ifUnmodifiedSince?: string },
  ): Promise<{ updatedAt: string }>;
  delete(
    scope: PluginStorageScope,
    scopeId: string,
    key: string,
    options?: { signal?: AbortSignal; writerId?: string },
  ): Promise<void>;
  list(
    scope: PluginStorageScope,
    scopeId: string,
    options?: { signal?: AbortSignal },
  ): Promise<PluginStorageEntry[]>;
  subscribe(
    filter: { scope?: PluginStorageScope; scopeId?: string; key?: string; writerId?: string },
    listener: (change: PluginUserStateChange) => void,
  ): () => void;
}

export type PluginSettingsRowProps = {
  label: unknown;
  description?: unknown;
  descriptionId?: string;
  control: unknown;
  controlId?: string;
  touchTarget?: "switch";
};

/** Structural mouse event for a host-owned plugin shortcut link. */
export type PluginShortcutLinkEvent = {
  button: number;
  metaKey: boolean;
  altKey: boolean;
  ctrlKey: boolean;
  shiftKey: boolean;
  defaultPrevented: boolean;
  preventDefault(): void;
};

export type PluginShortcutLink = {
  href: string;
  onClick(event: PluginShortcutLinkEvent): void;
};

export type PluginShortcutEditorMount = {
  /** Stable for each binding across renders. */
  ref: (node: HTMLDivElement | null) => void;
};

export type PluginStatusName = "registered" | "active" | "error" | "disabled" | "uninstalled";

/**
 * Context supplied to a plugin's `plugin-personal-settings` contribution on
 * its owner's standard detail page. `shortcutLink` returns the href and reveal
 * action for a declared shortcut editor, or null when the binding is not
 * declared.
 */
export type PluginPersonalSettingsSlotProps = {
  /** Admin only. Attach ref to an empty div to place the host's schema form here. */
  installationForm?: {
    ref: (node: HTMLDivElement | null) => void;
    dirty: boolean;
    savedRevision: number;
  };
  pluginId: string;
  status: PluginStatusName;
  isAdministrator: boolean;
  /** Scoped link and reveal action for a declared shortcut binding. */
  shortcutLink(bindingId: string): PluginShortcutLink | null;
  /**
   * Places the host's recorder for one declared binding inside this
   * contribution. Attach `ref` to an empty div beside your own visible label.
   * Returns null for a binding the manifest does not declare. Kandev owns the
   * recorder, its conflict warnings and the Save action. Bindings that are not
   * placed stay in the separate shortcuts card.
   */
  shortcutEditor?(bindingId: string): PluginShortcutEditorMount | null;
};

// ---------------------------------------------------------------------------
// host.ui prop types (start)
//
// A stable subset of what the real host components accept. Every declared prop
// must be accepted by the component in apps/web/lib/plugins/host-api.ts;
// apps/web/lib/plugins/host-ui-props.test.tsx checks that at compile time.
// Components that stay `unknown` in PluginUIShape are not described here.
// Keep these as type aliases so plugin casts such as
// `host.ui.Button as ComponentType<...>` keep compiling.
// ---------------------------------------------------------------------------

/**
 * Anything the host React can render. `any` because this package has no React
 * types: `host.jsx` returns `unknown`, which must stay usable as a child.
 */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type PluginUINode = any;

/** Ref to the DOM element a host component renders. */
export type PluginUIRef =
  | {
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      bivarianceHack(instance: any): void;
    }["bivarianceHack"]
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  | { current: any };

/** Optional methods keep React events typed on a plain `Element` compatible. */
export interface PluginUIElement extends EventTarget {
  id: string;
  tagName: string;
  value?: string | number;
  type?: string;
  disabled?: boolean;
  checked?: boolean;
  files?: FileList | null;
  focus?(options?: FocusOptions): void;
  blur?(): void;
}

export interface PluginUIEvent {
  currentTarget: EventTarget & PluginUIElement;
  target: EventTarget;
  nativeEvent: Event;
  bubbles: boolean;
  cancelable: boolean;
  defaultPrevented: boolean;
  eventPhase: number;
  isTrusted: boolean;
  timeStamp: number;
  type: string;
  preventDefault(): void;
  isDefaultPrevented(): boolean;
  stopPropagation(): void;
  isPropagationStopped(): boolean;
  persist(): void;
}

export interface PluginUIMouseEvent extends PluginUIEvent {
  button: number;
  buttons: number;
  clientX: number;
  clientY: number;
  detail: number;
  altKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
  movementX: number;
  movementY: number;
  pageX: number;
  pageY: number;
  relatedTarget: EventTarget | null;
  screenX: number;
  screenY: number;
  view: { document: Document };
  getModifierState(key: string): boolean;
}

export interface PluginUIKeyboardEvent extends PluginUIEvent {
  key: string;
  code: string;
  charCode: number;
  keyCode: number;
  location: number;
  repeat: boolean;
  which: number;
  altKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
  getModifierState(key: string): boolean;
}

export interface PluginUIFocusEvent extends PluginUIEvent {
  relatedTarget: EventTarget | null;
}

/** Change event from a form field; currentTarget carries its string value. */
export interface PluginUIChangeEvent extends PluginUIEvent {
  target: EventTarget &
    PluginUIElement & { value: string; checked?: boolean; files?: FileList | null };
  currentTarget: EventTarget &
    PluginUIElement & {
      value: string;
      checked?: boolean;
      files?: FileList | null;
    };
}

/** Input event from a form field. React types its native target as a plain EventTarget. */
export interface PluginUIInputEvent extends PluginUIEvent {
  target: EventTarget;
  currentTarget: EventTarget & PluginUIElement & { value: string };
}

/** Cancelable event from an overlay: call preventDefault to keep the default from running. */
export type PluginUIDismissEvent = Event;

/** Radix outside-interaction events carry the native event in detail. */
export type PluginUIOutsideEvent = CustomEvent<{
  originalEvent: PointerEvent | FocusEvent;
}>;

export type PluginUIEventHandler<Event> = {
  bivarianceHack(event: Event): void;
}["bivarianceHack"];

/** Any `data-*` attribute. */
export type PluginUIDataAttributes = Record<
  `data-${string}`,
  string | number | boolean | undefined
>;

/** Values match React's AriaAttributes without importing React types. */
export type PluginUIAriaBooleanish = boolean | "true" | "false";
export type PluginUIAriaAttributes = {
  "aria-activedescendant"?: string;
  "aria-atomic"?: PluginUIAriaBooleanish;
  "aria-autocomplete"?: "none" | "inline" | "list" | "both";
  "aria-braillelabel"?: string;
  "aria-brailleroledescription"?: string;
  "aria-busy"?: PluginUIAriaBooleanish;
  "aria-checked"?: boolean | "false" | "mixed" | "true";
  "aria-colcount"?: number;
  "aria-colindex"?: number;
  "aria-colindextext"?: string;
  "aria-colspan"?: number;
  "aria-controls"?: string;
  "aria-current"?: boolean | "false" | "true" | "page" | "step" | "location" | "date" | "time";
  "aria-describedby"?: string;
  "aria-description"?: string;
  "aria-details"?: string;
  "aria-disabled"?: PluginUIAriaBooleanish;
  "aria-dropeffect"?: "none" | "copy" | "execute" | "link" | "move" | "popup";
  "aria-errormessage"?: string;
  "aria-expanded"?: PluginUIAriaBooleanish;
  "aria-flowto"?: string;
  "aria-grabbed"?: PluginUIAriaBooleanish;
  "aria-haspopup"?: boolean | "false" | "true" | "menu" | "listbox" | "tree" | "grid" | "dialog";
  "aria-hidden"?: PluginUIAriaBooleanish;
  "aria-invalid"?: boolean | "false" | "true" | "grammar" | "spelling";
  "aria-keyshortcuts"?: string;
  "aria-label"?: string;
  "aria-labelledby"?: string;
  "aria-level"?: number;
  "aria-live"?: "off" | "assertive" | "polite";
  "aria-modal"?: PluginUIAriaBooleanish;
  "aria-multiline"?: PluginUIAriaBooleanish;
  "aria-multiselectable"?: PluginUIAriaBooleanish;
  "aria-orientation"?: "horizontal" | "vertical";
  "aria-owns"?: string;
  "aria-placeholder"?: string;
  "aria-posinset"?: number;
  "aria-pressed"?: boolean | "false" | "mixed" | "true";
  "aria-readonly"?: PluginUIAriaBooleanish;
  "aria-relevant"?:
    | "additions"
    | "additions removals"
    | "additions text"
    | "all"
    | "removals"
    | "removals additions"
    | "removals text"
    | "text"
    | "text additions"
    | "text removals";
  "aria-required"?: PluginUIAriaBooleanish;
  "aria-roledescription"?: string;
  "aria-rowcount"?: number;
  "aria-rowindex"?: number;
  "aria-rowindextext"?: string;
  "aria-rowspan"?: number;
  "aria-selected"?: PluginUIAriaBooleanish;
  "aria-setsize"?: number;
  "aria-sort"?: "none" | "ascending" | "descending" | "other";
  "aria-valuemax"?: number;
  "aria-valuemin"?: number;
  "aria-valuenow"?: number;
  "aria-valuetext"?: string;
};

/** Props every DOM-backed host component accepts. */
export type PluginUIBaseProps = PluginUIDataAttributes &
  PluginUIAriaAttributes & {
    key?: string | number | null;
    ref?: PluginUIRef;
    children?: PluginUINode;
    className?: string;
    style?: object;
    id?: string;
    title?: string;
    role?: string;
    tabIndex?: number;
    onClick?: PluginUIEventHandler<PluginUIMouseEvent>;
    onDoubleClick?: PluginUIEventHandler<PluginUIMouseEvent>;
    onMouseEnter?: PluginUIEventHandler<PluginUIMouseEvent>;
    onMouseLeave?: PluginUIEventHandler<PluginUIMouseEvent>;
    onPointerDown?: PluginUIEventHandler<PluginUIMouseEvent>;
    onPointerUp?: PluginUIEventHandler<PluginUIMouseEvent>;
    onKeyDown?: PluginUIEventHandler<PluginUIKeyboardEvent>;
    onKeyUp?: PluginUIEventHandler<PluginUIKeyboardEvent>;
    onFocus?: PluginUIEventHandler<PluginUIFocusEvent>;
    onBlur?: PluginUIEventHandler<PluginUIFocusEvent>;
  };

/** Parts that can render their single child instead of their own element. */
export type PluginUIAsChildProps = PluginUIBaseProps & { asChild?: boolean };

/** Parts that render a native button, such as overlay triggers and close controls. */
export type PluginUITriggerProps = PluginUIAsChildProps & {
  disabled?: boolean;
  type?: "button" | "submit" | "reset";
};

/** Controlled or uncontrolled visibility of an overlay or disclosure. */
export type PluginUIOpenProps = {
  children?: PluginUINode;
  open?: boolean;
  defaultOpen?: boolean;
  onOpenChange?: (open: boolean) => void;
};

/** Placement of floating content relative to its trigger. */
export type PluginUIPlacementProps = {
  side?: "top" | "right" | "bottom" | "left";
  sideOffset?: number;
  align?: "start" | "center" | "end";
  alignOffset?: number;
};

/** Dismiss and focus events shared by overlays. Not every overlay supports every event. */
export type PluginUIDismissableProps = {
  onEscapeKeyDown?: PluginUIEventHandler<KeyboardEvent>;
  onPointerDownOutside?: PluginUIEventHandler<PluginUIOutsideEvent>;
  onInteractOutside?: PluginUIEventHandler<PluginUIOutsideEvent>;
  onCloseAutoFocus?: PluginUIEventHandler<Event>;
  onOpenAutoFocus?: PluginUIEventHandler<Event>;
};

// Button

export type PluginButtonProps = PluginUITriggerProps & {
  /** Default: "default". */
  variant?: "default" | "outline" | "secondary" | "ghost" | "destructive" | "link";
  /** Default: "default". Use an `icon*` size for an icon-only button with `aria-label`. */
  size?: "default" | "xs" | "sm" | "lg" | "icon" | "icon-xs" | "icon-sm" | "icon-lg";
  name?: string;
  value?: string;
  form?: string;
  autoFocus?: boolean;
};

// Select

export type PluginSelectProps = PluginUIOpenProps & {
  value?: string;
  defaultValue?: string;
  onValueChange?: (value: string) => void;
  disabled?: boolean;
  required?: boolean;
  name?: string;
};

export type PluginSelectTriggerProps = PluginUITriggerProps & {
  size?: "sm" | "default";
};

export type PluginSelectValueProps = PluginUIAsChildProps & {
  placeholder?: PluginUINode;
};

export type PluginSelectContentProps = PluginUIAsChildProps &
  PluginUIPlacementProps & {
    /** Default: "item-aligned". Placement props apply to "popper". */
    position?: "item-aligned" | "popper";
  };

export type PluginSelectItemProps = PluginUIAsChildProps & {
  /** Required and nonempty. */
  value: string;
  disabled?: boolean;
  /** Text used for typeahead when children are not plain text. */
  textValue?: string;
  /** Secondary line under the label. */
  description?: PluginUINode;
};

// Dialog

export type PluginDialogProps = PluginUIOpenProps & {
  /** Default: true. */
  modal?: boolean;
};

export type PluginDialogContentProps = PluginUIAsChildProps &
  PluginUIDismissableProps & {
    /** Default: true. */
    showCloseButton?: boolean;
    /** Pressing Enter activates the primary action. Default: true. */
    enterConfirms?: boolean;
    /** Shows host toasts inside a modal dialog. Default: true. */
    toastOutlet?: boolean;
    overlayClassName?: string;
  };

export type PluginDialogFooterProps = PluginUIBaseProps & {
  /** Adds a host "Close" button. Default: false. */
  showCloseButton?: boolean;
};

// Accordion

export type PluginAccordionProps = PluginUIBaseProps &
  (
    | {
        type: "single";
        value?: string;
        defaultValue?: string;
        onValueChange?: (value: string) => void;
        /** Allow closing the open item. Default: false. */
        collapsible?: boolean;
      }
    | {
        type: "multiple";
        value?: string[];
        defaultValue?: string[];
        onValueChange?: (value: string[]) => void;
      }
  ) & {
    disabled?: boolean;
    orientation?: "horizontal" | "vertical";
    dir?: "ltr" | "rtl";
  };

export type PluginAccordionItemProps = PluginUIBaseProps & {
  /** Required and unique within the accordion. */
  value: string;
  disabled?: boolean;
};

// Collapsible

export type PluginCollapsibleProps = PluginUIBaseProps &
  PluginUIOpenProps & {
    disabled?: boolean;
  };

// Tabs

export type PluginTabsProps = PluginUIBaseProps & {
  value?: string;
  defaultValue?: string;
  onValueChange?: (value: string) => void;
  orientation?: "horizontal" | "vertical";
  dir?: "ltr" | "rtl";
  activationMode?: "automatic" | "manual";
};

export type PluginTabsListProps = PluginUIBaseProps & {
  /** Default: "default". */
  variant?: "default" | "line";
  loop?: boolean;
};

export type PluginTabsTriggerProps = PluginUITriggerProps & {
  /** Required and unique within the tabs list. */
  value: string;
};

export type PluginTabsContentProps = PluginUIAsChildProps & {
  /** Required; matches a TabsTrigger value. */
  value: string;
};

// Alert

export type PluginAlertProps = PluginUIBaseProps & {
  /** Default: "default". */
  variant?: "default" | "destructive";
};

// Badge

export type PluginBadgeProps = PluginUIAsChildProps & {
  /** Default: "default". */
  variant?: "default" | "secondary" | "destructive" | "outline" | "ghost" | "link";
};

// Card

export type PluginCardProps = PluginUIBaseProps & {
  /** Default: "default". */
  size?: "default" | "sm";
};

// Empty

export type PluginEmptyMediaProps = PluginUIBaseProps & {
  /** Default: "default". */
  variant?: "default" | "icon";
};

// Label

export type PluginLabelProps = PluginUIBaseProps & {
  htmlFor?: string;
};

// Separator

export type PluginSeparatorProps = PluginUIBaseProps & {
  /** Default: "horizontal". */
  orientation?: "horizontal" | "vertical";
  /** Default: true. */
  decorative?: boolean;
};

// Progress

export type PluginProgressProps = PluginUIBaseProps & {
  /** Current value between 0 and max, or null for indeterminate. */
  value?: number | null;
  /** Default: 100. */
  max?: number;
};

// ScrollArea

export type PluginScrollAreaProps = PluginUIBaseProps & {
  /** Default: "hover". */
  type?: "auto" | "always" | "scroll" | "hover";
  /** Default: "ltr". */
  dir?: "ltr" | "rtl";
  scrollHideDelay?: number;
  /** Props forwarded to the viewport element. */
  viewportProps?: PluginUIBaseProps;
};

// Spinner

/** SVG root does not accept an HTML `title` attribute. */
export type PluginSpinnerProps = Omit<PluginUIBaseProps, "title">;

// Input

export type PluginInputProps = PluginUIBaseProps & {
  /** Default: "text". */
  type?:
    | "button"
    | "checkbox"
    | "color"
    | "date"
    | "datetime-local"
    | "email"
    | "file"
    | "hidden"
    | "image"
    | "month"
    | "number"
    | "password"
    | "radio"
    | "range"
    | "reset"
    | "search"
    | "submit"
    | "tel"
    | "text"
    | "time"
    | "url"
    | "week"
    | (string & {});
  /** Default: "standard". */
  controlSize?: "standard" | "compact" | "none";
  value?: string | number;
  defaultValue?: string | number;
  onChange?: PluginUIEventHandler<PluginUIChangeEvent>;
  onInput?: PluginUIEventHandler<PluginUIInputEvent>;
  placeholder?: string;
  name?: string;
  required?: boolean;
  readOnly?: boolean;
  disabled?: boolean;
  autoFocus?: boolean;
  accept?: string;
  multiple?: boolean;
  pattern?: string;
  minLength?: number;
  maxLength?: number;
  min?: string | number;
  max?: string | number;
  step?: string | number;
  autoComplete?: string;
  inputMode?: "none" | "text" | "tel" | "url" | "email" | "numeric" | "decimal" | "search";
};

// Textarea

export type PluginTextareaProps = PluginUIBaseProps & {
  value?: string | number;
  defaultValue?: string | number;
  onChange?: PluginUIEventHandler<PluginUIChangeEvent>;
  onInput?: PluginUIEventHandler<PluginUIInputEvent>;
  placeholder?: string;
  name?: string;
  required?: boolean;
  readOnly?: boolean;
  disabled?: boolean;
  autoFocus?: boolean;
  maxLength?: number;
  rows?: number;
  cols?: number;
  autoComplete?: string;
  wrap?: "soft" | "hard" | "off";
};

// Checkbox

export type PluginCheckboxProps = PluginUIBaseProps & {
  checked?: boolean | "indeterminate";
  defaultChecked?: boolean | "indeterminate";
  onCheckedChange?: (checked: boolean | "indeterminate") => void;
  disabled?: boolean;
  required?: boolean;
  name?: string;
  form?: string;
  value?: string;
};

// Switch

export type PluginSwitchProps = PluginUIBaseProps & {
  checked?: boolean;
  defaultChecked?: boolean;
  onCheckedChange?: (checked: boolean) => void;
  disabled?: boolean;
  required?: boolean;
  name?: string;
  value?: string;
  /** Default: "default". */
  size?: "sm" | "default";
};

// DropdownMenu

export type PluginDropdownMenuProps = PluginUIOpenProps & {
  dir?: "ltr" | "rtl";
  modal?: boolean;
};

export type PluginDropdownMenuContentProps = PluginUIAsChildProps &
  PluginUIPlacementProps &
  Omit<PluginUIDismissableProps, "onOpenAutoFocus">;

export type PluginDropdownMenuItemProps = PluginUIAsChildProps & {
  inset?: boolean;
  /** Default: "default". */
  variant?: "default" | "destructive";
  disabled?: boolean;
  textValue?: string;
  onSelect?: PluginUIEventHandler<PluginUIDismissEvent>;
};

// Popover

export type PluginPopoverProps = PluginUIOpenProps & {
  modal?: boolean;
};

export type PluginPopoverContentProps = PluginUIAsChildProps &
  PluginUIPlacementProps &
  PluginUIDismissableProps & {
    /** Render inline without a portal. Default: true. */
    portal?: boolean;
  };

// Tooltip

export type PluginTooltipProviderProps = {
  children: PluginUINode;
  delayDuration?: number;
  skipDelayDuration?: number;
  disableHoverableContent?: boolean;
};

export type PluginTooltipProps = PluginUIOpenProps & {
  delayDuration?: number;
  disableHoverableContent?: boolean;
};

export type PluginTooltipContentProps = PluginUIAsChildProps & PluginUIPlacementProps;

// Sheet

export type PluginSheetProps = PluginUIOpenProps & {
  modal?: boolean;
};

export type PluginSheetContentProps = PluginUIAsChildProps &
  PluginUIDismissableProps & {
    /** Default: "right". */
    side?: "top" | "right" | "bottom" | "left";
    /** Default: true. */
    showCloseButton?: boolean;
    /** Default: true. */
    toastOutlet?: boolean;
  };

// Drawer

export type PluginDrawerProps = PluginUIOpenProps & {
  /** Default: "bottom". */
  direction?: "top" | "bottom" | "left" | "right";
  modal?: boolean;
  dismissible?: boolean;
  shouldScaleBackground?: boolean;
  closeThreshold?: number;
};

export type PluginDrawerPortalProps = {
  children?: PluginUINode;
};

export type PluginDrawerContentProps = PluginUIAsChildProps &
  PluginUIDismissableProps & {
    /** Default: true. */
    toastOutlet?: boolean;
  };

// Table

export type PluginTableCellProps = PluginUIBaseProps & {
  colSpan?: number;
  rowSpan?: number;
  scope?: string;
  headers?: string;
};

// Pagination

export type PluginPaginationLinkProps = PluginUIBaseProps & {
  isActive?: boolean;
  href?: string;
  size?: "default" | "xs" | "sm" | "lg" | "icon" | "icon-xs" | "icon-sm" | "icon-lg";
};

// Combobox

export type PluginComboboxOption = {
  value: string;
  label: string;
  description?: string;
  keywords?: string[];
  renderLabel?: () => PluginUINode;
  renderTriggerLabel?: () => PluginUINode;
  renderOptionAction?: () => PluginUINode;
  disabled?: boolean;
  disabledReason?: string;
};

export type PluginComboboxProps = {
  options: PluginComboboxOption[];
  value: string;
  onValueChange: (value: string) => void;
  ariaLabel?: string;
  ariaDescribedBy?: string;
  dropdownLabel?: string;
  drawerTitle?: string;
  placeholder?: string;
  searchPlaceholder?: string;
  emptyMessage?: string;
  disabled?: boolean;
  className?: string;
  triggerClassName?: string;
  showSearch?: boolean;
  testId?: string;
  dropdownTestId?: string;
  popoverSide?: "top" | "right" | "bottom" | "left";
  popoverAlign?: "start" | "center" | "end";
  popoverPortal?: boolean;
  plainTrigger?: boolean;
  filter?: (value: string, search: string, keywords?: string[]) => number;
  headerAction?: PluginUINode;
  loading?: boolean;
  touchTarget?: boolean;
  triggerTooltip?: string;
  showChevron?: boolean;
  triggerId?: string;
  triggerRef?: PluginUIRef;
  onOpenChange?: (open: boolean) => void;
};

// SettingsSection and SettingsCard

export type PluginSettingsSectionProps = {
  icon?: PluginUINode;
  title: string;
  titleTestId?: string;
  titleAccessory?: PluginUINode;
  description?: string;
  action?: PluginUINode;
  children: PluginUINode;
  discoveryTargetId?: string;
  framed?: boolean;
  showHeader?: boolean;
  divided?: boolean;
};

export type PluginSettingsCardProps = PluginUIBaseProps & {
  /** Default: "default". */
  size?: "default" | "sm";
  isDirty?: boolean;
  discoveryTargetId?: string;
};

// Toast

export type PluginToastOptions = {
  id?: string | number;
  description?: PluginUINode;
  duration?: number;
  action?: PluginToastAction | PluginUINode;
  cancel?: PluginToastAction | PluginUINode;
  icon?: PluginUINode;
  closeButton?: boolean;
  dismissible?: boolean;
  className?: string;
  position?:
    | "top-left"
    | "top-right"
    | "bottom-left"
    | "bottom-right"
    | "top-center"
    | "bottom-center"
    | (string & {});
  testId?: string;
  onDismiss?: (toast: PluginUINode) => void;
  onAutoClose?: (toast: PluginUINode) => void;
};

/** Sonner's structured action form. Its other form is a rendered ReactNode. */
export type PluginToastAction = {
  label: PluginUINode;
  onClick: PluginUIEventHandler<PluginUIMouseEvent>;
  actionButtonStyle?: object;
};

export type PluginToastMethod = (
  message: string,
  options?: PluginToastOptions & Record<string, unknown>,
) => string | number;

// host.ui prop types (end)

/** Named host components. Values are runtime-owned and rendered through host.jsx. */
interface PluginUIShape {
  Accordion: Component<PluginAccordionProps>;
  AccordionContent: Component<PluginUIAsChildProps>;
  AccordionItem: Component<PluginAccordionItemProps>;
  AccordionTrigger: Component<PluginUITriggerProps>;
  Alert: Component<PluginAlertProps>;
  AlertDescription: Component<PluginUIBaseProps>;
  AlertTitle: Component<PluginUIBaseProps>;
  Badge: Component<PluginBadgeProps>;
  Button: Component<PluginButtonProps>;
  Action: Component<PluginActionProps>;
  ActionGroup: Component<PluginActionGroupProps>;
  Card: Component<PluginCardProps>;
  CardAction: Component<PluginUIBaseProps>;
  CardContent: Component<PluginUIBaseProps>;
  CardDescription: Component<PluginUIBaseProps>;
  CardFooter: Component<PluginUIBaseProps>;
  CardHeader: Component<PluginUIBaseProps>;
  CardTitle: Component<PluginUIBaseProps>;
  ChartContainer: unknown;
  ChartLegend: unknown;
  ChartLegendContent: unknown;
  ChartStyle: unknown;
  ChartTooltip: unknown;
  ChartTooltipContent: unknown;
  Checkbox: Component<PluginCheckboxProps>;
  Collapsible: Component<PluginCollapsibleProps>;
  CollapsibleContent: Component<PluginUIAsChildProps>;
  CollapsibleTrigger: Component<PluginUITriggerProps>;
  ChangeRequestDetail: unknown;
  ChangeRequestList: unknown;
  ChangeRequestRow: unknown;
  Dialog: Component<PluginDialogProps>;
  DialogClose: Component<PluginUITriggerProps>;
  DialogContent: Component<PluginDialogContentProps>;
  DialogDescription: Component<PluginUIAsChildProps>;
  DialogFooter: Component<PluginDialogFooterProps>;
  DialogHeader: Component<PluginUIBaseProps>;
  DialogTitle: Component<PluginUIAsChildProps>;
  DialogTrigger: Component<PluginUITriggerProps>;
  Drawer: Component<PluginDrawerProps>;
  DrawerClose: Component<PluginUITriggerProps>;
  DrawerContent: Component<PluginDrawerContentProps>;
  DrawerDescription: Component<PluginUIAsChildProps>;
  DrawerFooter: Component<PluginUIBaseProps>;
  DrawerHeader: Component<PluginUIBaseProps>;
  DrawerOverlay: Component<PluginUIAsChildProps>;
  DrawerPortal: Component<PluginDrawerPortalProps>;
  DrawerTitle: Component<PluginUIAsChildProps>;
  DrawerTrigger: Component<PluginUITriggerProps>;
  DropdownMenu: Component<PluginDropdownMenuProps>;
  DropdownMenuContent: Component<PluginDropdownMenuContentProps>;
  DropdownMenuItem: Component<PluginDropdownMenuItemProps>;
  DropdownMenuSeparator: Component<PluginUIBaseProps>;
  DropdownMenuTrigger: Component<PluginUITriggerProps>;
  Empty: Component<PluginUIBaseProps>;
  EmptyContent: Component<PluginUIBaseProps>;
  EmptyDescription: Component<PluginUIBaseProps>;
  EmptyHeader: Component<PluginUIBaseProps>;
  EmptyMedia: Component<PluginEmptyMediaProps>;
  EmptyTitle: Component<PluginUIBaseProps>;
  Input: Component<PluginInputProps>;
  IntegrationCursorPagination: unknown;
  IntegrationChangeRequestStatus: unknown;
  IntegrationIcon: unknown;
  IntegrationListToolbar: unknown;
  IntegrationRepositoryFilter: unknown;
  IntegrationSaveQueryDialog: unknown;
  IntegrationScopeBar: unknown;
  IntegrationStartTaskMenu: unknown;
  Kbd: Component<PluginUIBaseProps>;
  KbdGroup: Component<PluginUIBaseProps>;
  Label: Component<PluginLabelProps>;
  PageTopbar: unknown;
  Pagination: Component<PluginUIBaseProps>;
  PaginationContent: Component<PluginUIBaseProps>;
  PaginationEllipsis: Component<PluginUIBaseProps>;
  PaginationItem: Component<PluginUIBaseProps>;
  PaginationLink: Component<PluginPaginationLinkProps>;
  PaginationNext: Component<PluginPaginationLinkProps>;
  PaginationPrevious: Component<PluginPaginationLinkProps>;
  Popover: Component<PluginPopoverProps>;
  PopoverAnchor: Component<PluginUIAsChildProps>;
  PopoverContent: Component<PluginPopoverContentProps>;
  PopoverDescription: Component<PluginUIBaseProps>;
  PopoverHeader: Component<PluginUIBaseProps>;
  PopoverTitle: Component<PluginUIBaseProps>;
  PopoverTrigger: Component<PluginUITriggerProps>;
  Progress: Component<PluginProgressProps>;
  PromptMentionText: Component<{ text: string; interactive?: boolean }>;
  RichTextEditor: unknown;
  RichTextReadOnly: unknown;
  ScrollArea: Component<PluginScrollAreaProps>;
  Select: Component<PluginSelectProps>;
  SelectContent: Component<PluginSelectContentProps>;
  SelectItem: Component<PluginSelectItemProps>;
  SelectTrigger: Component<PluginSelectTriggerProps>;
  SelectValue: Component<PluginSelectValueProps>;
  Separator: Component<PluginSeparatorProps>;
  Sheet: Component<PluginSheetProps>;
  SheetClose: Component<PluginUITriggerProps>;
  SheetContent: Component<PluginSheetContentProps>;
  SheetDescription: Component<PluginUIAsChildProps>;
  SheetFooter: Component<PluginUIBaseProps>;
  SheetHeader: Component<PluginUIBaseProps>;
  SheetTitle: Component<PluginUIAsChildProps>;
  SheetTrigger: Component<PluginUITriggerProps>;
  Skeleton: Component<PluginUIBaseProps>;
  Spinner: Component<PluginSpinnerProps>;
  Switch: Component<PluginSwitchProps>;
  Table: Component<PluginUIBaseProps>;
  TableBody: Component<PluginUIBaseProps>;
  TableCell: Component<PluginTableCellProps>;
  TableHead: Component<PluginTableCellProps>;
  TableHeader: Component<PluginUIBaseProps>;
  TableRow: Component<PluginUIBaseProps>;
  Tabs: Component<PluginTabsProps>;
  TabsContent: Component<PluginTabsContentProps>;
  TabsList: Component<PluginTabsListProps>;
  TabsTrigger: Component<PluginTabsTriggerProps>;
  TaskCreateDialog: unknown;
  TaskRowIndicator: unknown;
  Textarea: Component<PluginTextareaProps>;
  Tooltip: Component<PluginTooltipProps>;
  TooltipContent: Component<PluginTooltipContentProps>;
  TooltipProvider: Component<PluginTooltipProviderProps>;
  TooltipTrigger: Component<PluginUITriggerProps>;
  Combobox: Component<PluginComboboxProps>;
  IntegrationAuthStatusBanner: unknown;
  IntegrationEnabledControl: unknown;
  SettingsSection: Component<PluginSettingsSectionProps>;
  SettingsRow: Component<PluginSettingsRowProps>;
  SettingsCard: Component<PluginSettingsCardProps>;
  WorkspaceScopedSection: unknown;
  WorkspaceAgentChat: Component<PluginWorkspaceAgentChatProps>;
  WorkspaceTaskStatus: Component<PluginWorkspaceTaskSurfaceProps>;
  WorkspaceTaskUsage: Component<PluginWorkspaceTaskUsageProps>;
}

export type SettingsSaveRevision = string | number;

export type SettingsSaveContributor = {
  id: string;
  order?: number;
  revision: SettingsSaveRevision;
  isDirty: boolean;
  canSave?: boolean;
  invalidReason?: string;
  save: (revision: SettingsSaveRevision) => Promise<void> | void;
  discard: (revision?: SettingsSaveRevision) => Promise<void> | void;
};

/** Localized menu choices. Keep item IDs unique and stable across locale changes. */
export interface PluginActionMenuProps {
  label: string;
  items: readonly {
    id: string;
    label: string;
    disabled?: boolean;
    onSelect: () => void;
  }[];
}

export type PluginUIApi = {
  readonly [Name in keyof PluginUIShape]: PluginUIShape[Name] extends Component<infer Props>
    ? Component<Props>
    : HostComponent;
} & {
  /** Available outside action slots. Feature-detect on older hosts. */
  readonly ActionMenu?: Component<PluginActionMenuProps>;
};

export interface PluginToastApi extends PluginToastMethod {
  success: PluginToastMethod;
  error: PluginToastMethod;
  warning: PluginToastMethod;
  info: PluginToastMethod;
  dismiss(id?: string | number): unknown;
}

export type PluginTranslationValues = Readonly<Record<string, string | number>>;

export type PluginTranslationOptions = {
  defaultValue?: string;
  count?: number;
  values?: PluginTranslationValues;
};

export type PluginTranslationCatalogs = Readonly<Record<string, Readonly<Record<string, string>>>>;

export interface PluginI18nApi {
  readonly locale: string;
  t(key: string, options?: PluginTranslationOptions): string;
  useTranslation(): {
    readonly locale: string;
    t(key: string, options?: PluginTranslationOptions): string;
  };
}

/** Exact backend Host operations advertised for one approved installation. */
export interface PluginHostV2OperationSupport {
  method: string;
  capabilityId: string;
  description: string;
  supported: boolean;
  authorized: boolean;
  unavailableReason: string;
}

/** Workspace-scoped v2 feature discovery returned by the Go pluginsdk. */
export interface PluginHostV2CapabilityContext {
  installationId: string;
  workspaceId: string;
  manifestDigest: string;
  approvalRevision: number;
  approvalState: string;
  operations: readonly PluginHostV2OperationSupport[];
  limits: Readonly<Record<string, number>>;
  supportedProviders: readonly string[];
}

export type PluginHostV2CommandStatus =
  | "APPLIED"
  | "ALREADY_APPLIED"
  | "NO_CHANGE"
  | "CONFLICT"
  | "DENIED"
  | "NOT_FOUND"
  | "INVALID"
  | "UNSUPPORTED"
  | "RATE_LIMITED"
  | "UNAVAILABLE"
  | "PARTIAL"
  | "UNCERTAIN";

/** Durable result metadata returned by an exact backend Host command. */
export interface PluginHostV2CommandReceipt {
  id: string;
  operationId: string;
  status: PluginHostV2CommandStatus;
  targetId: string;
  resourceVersion: string;
  approvalRevision: number;
  createdAt: string;
  updatedAt: string;
}

export interface PluginHostV2CommandResult {
  status: PluginHostV2CommandStatus;
  reason?: string;
  receipt?: PluginHostV2CommandReceipt;
}

/** The exact task patch supported by the first Host v2 command. */
export interface PluginHostV2TaskUpdate {
  requestId: string;
  workspaceId: string;
  taskId: string;
  idempotencyKey: string;
  expectedResourceVersion: string;
  approvalRevision: number;
  manifestDigest: string;
  title?: string;
  description?: string;
  state?: string;
  priority?: string;
}

export interface PluginHostV2TaskCommandContext {
  requestId: string;
  workspaceId: string;
  taskId: string;
  idempotencyKey: string;
  expectedResourceVersion: string;
  approvalRevision: number;
  manifestDigest: string;
}

/** Exact task label replacement projected by a plugin backend to its UI. */
export interface PluginHostV2TaskLabels extends PluginHostV2TaskCommandContext {
  labels: readonly string[];
}

/** Human assignee update. Agent assignment uses a separate native command. */
export interface PluginHostV2TaskAssignment extends PluginHostV2TaskCommandContext {
  assigneeUserId: string;
}

/** Workflow move projected by a plugin backend to its UI. */
export interface PluginHostV2TaskMove extends PluginHostV2TaskCommandContext {
  workflowId?: string;
  workflowStepId: string;
  position: number;
}

/** Native task archive request projected by a plugin backend to its UI. */
export interface PluginHostV2TaskArchive extends PluginHostV2TaskCommandContext {}

export type PluginHostV2TaskCompletionEvidenceKind =
  | "task_revision"
  | "execution"
  | "artifact_revision"
  | "github_pr_head";

export interface PluginHostV2TaskCompletionEvidenceSubject {
  kind: PluginHostV2TaskCompletionEvidenceKind;
  id: string;
  revision?: string;
}

export interface PluginHostV2TaskCompletionEvidence {
  subject: PluginHostV2TaskCompletionEvidenceSubject;
  summary?: string;
  reference?: string;
}

export interface PluginHostV2TaskCompletionCriterion {
  id: string;
  description: string;
  evidenceSubject: PluginHostV2TaskCompletionEvidenceSubject;
  criterionRevision: number;
  verifiedRevision: number;
  evidence?: PluginHostV2TaskCompletionEvidence;
  verifierKind?: string;
  verifierId?: string;
  verifiedAt?: string;
}

export interface PluginHostV2TaskCompletionBlocker {
  criterionId: string;
  reason: string;
}

/** Bounded task-owned completion snapshot projected by a plugin backend. */
export interface PluginHostV2TaskCompletionGateSnapshot {
  taskId: string;
  workspaceId: string;
  revision: number;
  criteria: readonly PluginHostV2TaskCompletionCriterion[];
  blockers: readonly PluginHostV2TaskCompletionBlocker[];
  blocked: boolean;
}

export type PluginHostV2ManagedAgentInputOrigin =
  | "human"
  | "automation"
  | "periodic"
  | "interaction";

export type PluginHostV2ManagedAgentInputState =
  | "accepted"
  | "running"
  | "completed"
  | "failed"
  | "cancelled"
  | "uncertain";

export type PluginHostV2ManagedDispatchStatus = "busy" | "started" | "sent";

/** Host-owned receipt for one durably admitted managed conversation input. */
export interface PluginHostV2ManagedAgentInputReceipt {
  hostInputId: string;
  occurrenceKey: string;
  sequence: number;
  origin: PluginHostV2ManagedAgentInputOrigin;
  payload: string;
  coalesceKey: string;
  conversationRevision: number;
  state: PluginHostV2ManagedAgentInputState;
  createdAt: string;
  updatedAt: string;
  queueEntryId: string;
  executionId: string;
  turnId: string;
  supersededBy: string;
}

/** Exact authorization and idempotency metadata for durable input admission. */
export interface PluginHostV2ManagedAgentInputEnqueue {
  requestId: string;
  idempotencyKey: string;
  workspaceId: string;
  instanceKey: string;
  expectedConversationRevision: number;
  approvalRevision: number;
  manifestDigest: string;
  occurrenceKey: string;
  origin: PluginHostV2ManagedAgentInputOrigin;
  payload: string;
  /** Only periodic input may use a non-empty coalescing key. */
  coalesceKey?: string;
}

export interface PluginHostV2ManagedAgentInputQuery {
  workspaceId: string;
  instanceKey: string;
  hostInputId: string;
  approvalRevision: number;
  manifestDigest: string;
}

export interface PluginHostV2ManagedAgentInputListQuery {
  workspaceId: string;
  instanceKey: string;
  sequenceCursor: number;
  /** The Host enforces the maximum page size. */
  limit: number;
  approvalRevision: number;
  manifestDigest: string;
}

export interface PluginHostV2ManagedAgentInputPage {
  inputs: readonly PluginHostV2ManagedAgentInputReceipt[];
  nextSequenceCursor: number;
  hasMore: boolean;
}

export interface PluginHostV2ManagedAgentInputCancel {
  requestId: string;
  idempotencyKey: string;
  workspaceId: string;
  instanceKey: string;
  hostInputId: string;
  expectedConversationRevision: number;
  /** Required after start; empty only when the input is still accepted. */
  expectedExecutionId: string;
  approvalRevision: number;
  manifestDigest: string;
}

/** Immediate dispatch never queues; a busy session is reported as "busy". */
export interface PluginHostV2ManagedConversationDispatch {
  requestId: string;
  idempotencyKey: string;
  workspaceId: string;
  instanceKey: string;
  expectedConversationRevision: number;
  approvalRevision: number;
  manifestDigest: string;
  occurrenceKey: string;
  origin: PluginHostV2ManagedAgentInputOrigin;
  payload: string;
  coalesceKey?: string;
}

export interface PluginHostApi {
  pluginId: string;
  React: HostReact;
  jsx: ElementFactory;
  ui: PluginUIApi;
  conversation: PluginConversationApi;
  /** Optional on older runtimes; check before using scoped live reads. */
  dataV1?: PluginDataV1;
  /** Optional on older runtimes; check before using this host read facade. */
  queries?: PluginHostQueriesApi;
  /** Optional on older runtimes; check before requesting human response receipts. */
  interactions?: PluginHostInteractionsApi;
  i18n: PluginI18nApi;
  context: PluginContextApi;
  api: {
    readonly baseUrl: string;
    fetch(path: string, init?: RequestInit): Promise<Response>;
    /** Per-user supplemental estimates via the cost-estimates HTTP resource. */
    readonly supportsCostEstimates?: boolean;
    invokeAction<T>(
      key: string,
      input?: ActionInput,
      options?: { signal?: AbortSignal },
    ): Promise<T>;
  };
  useResponsiveBreakpoint(): ResponsiveBreakpoint;
  readonly theme: "light" | "dark";
  onThemeChange(listener: (theme: "light" | "dark") => void): () => void;
  navigate(href: string, options?: { replace?: boolean }): void;
  openModal(options: {
    title?: string;
    description?: string;
    content: Component;
    size?: "sm" | "md" | "lg" | "xl";
    presentation?: "dialog" | "drawer";
    dismissible?: boolean;
  }): { close(): void };
  openTaskLinkDialog(options: {
    title: string;
    description: string;
    inputLabel: string;
    placeholder?: string;
    emptyError: string;
    failureMessage: string;
    successMessage: string;
    inputTestId?: string;
    errorTestId?: string;
    submitTestId?: string;
    onSubmit(reference: string, signal: AbortSignal): Promise<void>;
  }): { close(): void };
  openTaskReview(
    options:
      | {
          providerId: string;
          reviewKey: string;
          connectionScope: string;
          repositoryId: string;
          changeRequestNumber: string | number;
          title: string;
          presentation: "desktop";
          sessionId?: string;
        }
      | {
          providerId: string;
          reviewKey: string;
          connectionScope: string;
          repositoryId: string;
          changeRequestNumber: string | number;
          title: string;
          presentation: "mobile";
          sessionId: string;
        },
  ): void;
  toast: PluginToastApi;
  utils: {
    cn(...inputs: unknown[]): string;
    generateUUID(): string;
    formatRelativeTime(value: string | number | Date): string;
    integrationStatusRefreshMs: number;
  };
  useSettingsSaveContributor(contributor: SettingsSaveContributor): void;
  /**
   * Publishes this plugin integration's enabled state for one workspace.
   * Drives the host sidebar's "Enabled" badge (per workspace) reactively;
   * persist the durable value yourself (e.g. `host.storage`) — this call
   * only updates live UI state.
   */
  setIntegrationEnabled(integrationId: string, workspaceId: string, enabled: boolean): void;
  storage: PluginStorageApi;
}

export type IntegrationSettingsActionSurface = "detail" | "index";

export interface IntegrationSettingsActionProps {
  workspaceId?: string;
  /** Identifies the native integration surface that mounted the action. */
  surface: IntegrationSettingsActionSurface;
}

/** Host-selected, read-only file bytes. The host grants access before mounting. */
export interface FileViewerProps {
  file: { name: string; sizeBytes: number; generation: string };
  readBytes(signal: AbortSignal): Promise<ArrayBuffer>;
}
export interface RangeFileViewerProps {
  file: FileViewerProps["file"];
  /** Read at most 256 KiB from this generation. Await each read before starting another. */
  readRange(offset: number, length: number, signal: AbortSignal): Promise<ArrayBuffer>;
}
export interface RangeFileViewerRegistration {
  id: string;
  readMode: "range";
  Component: Component<RangeFileViewerProps>;
}
export interface FileViewerRegistration {
  readMode?: never;
  id: string;
  Component: Component<FileViewerProps>;
}

export interface PluginRegistry {
  /** Register a viewer declared in ui.file_viewers. */
  registerFileViewer(registration: FileViewerRegistration | RangeFileViewerRegistration): void;
  registerTranslations(catalogs: PluginTranslationCatalogs): void;
  registerRoute(path: string, component: Component, options?: PluginRouteOptions): void;
  registerNavItem(item: {
    id: string;
    label: string;
    path: string;
    icon?: PluginIcon;
    section?: PluginNavSection;
    /**
     * Optional integration registration id owned by this plugin. Applies only
     * to an `"integrations"` item, and lets Kandev follow the registration's
     * per-workspace enabled state when the user hides disabled integrations.
     */
    integrationId?: string;
  }): void;
  registerSettingsRoute(path: string, component: Component): void;
  registerComponent<Props = { slotProps?: unknown }>(
    slot: string,
    component: Component<Props>,
  ): void;
  registerWsHandler(action: string, handler: (payload: unknown) => void): void;
  registerKeybinding(id: string, handler: (event: KeyboardEvent) => void): void;
  registerIntegrationSettings(settings: {
    id: string;
    label: string;
    description: string;
    icon?: PluginIcon;
    Component: Component<{ workspaceId?: string }>;
    /** Optional action rendered in the detail section header and index card.
     * Receives the routed workspace and the native surface that mounted it. */
    action?: Component<IntegrationSettingsActionProps>;
  }): void;
  registerRepositoryProvider(provider: RepositoryProviderRegistration): void;
  registerTaskAction(action: {
    id: string;
    label: string;
    icon?: PluginIcon;
    placement: "link";
    group?: string;
    visible?(context: TaskContext): boolean;
    singleTaskOnly?: boolean;
    run(context: TaskContext): Promise<void>;
  }): void;
  registerReviewProvider(provider: {
    id: string;
    label: string;
    icon?: PluginIcon;
    changeRequestNoun: string;
    order: number;
    getSnapshot(taskId: string): readonly ReviewSummary[];
    subscribe(taskId: string, listener: () => void): () => void;
    refresh(taskId: string, signal: AbortSignal): Promise<void>;
    getAssociationSnapshot?(workspaceId: string): readonly ReviewTaskAssociation[];
    subscribeAssociations?(workspaceId: string, listener: () => void): () => void;
    refreshAssociations?(workspaceId: string, signal: AbortSignal): Promise<void>;
    unlink?(context: {
      workspaceId: string;
      taskId: string;
      reviewKey: string;
      connectionScope: string;
      repositoryId: string;
      changeRequestNumber: string | number;
      signal: AbortSignal;
    }): Promise<void>;
    ReviewPanel: Component<{
      panelId: string;
      presentation: "desktop" | "mobile";
      workspaceId: string;
      taskId: string;
      sessionId?: string;
      reviewKey: string;
      connectionScope: string;
      repositoryId: string;
      changeRequestNumber: string | number;
    }>;
    Selector?: Component;
    EmptyState?: Component;
  }): void;
  registerTaskPanel(registration: TaskPanelRegistration): void;
  registerTaskMenuAction(registration: TaskMenuActionRegistration): void;
  registerTaskFilter(registration: TaskFilterRegistration): void;
  registerTaskListFacet(registration: TaskListFacetRegistration): void;
  registerChangesView?(registration: ChangesViewRegistration): void;
}

export type PluginHost = PluginHostApi;

export interface KandevPlugin {
  initialize(registry: PluginRegistry, host: PluginHostApi): void | Promise<void>;
  destroy?(): void;
}
