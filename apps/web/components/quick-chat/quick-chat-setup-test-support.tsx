import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
} from "react";
import { vi } from "vitest";
import type { FileAttachment } from "@/components/task/chat/file-attachment";
import type { TaskFormInputsHandle } from "@/components/task-create-dialog-types";
import type { TaskWorkspaceSelection } from "@/components/task-create-dialog-types";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
import { QuickChatSetup } from "./quick-chat-setup";

export const WORKSPACE_ID = "workspace-1";
export const LOCAL_EXECUTOR_ID = "exec-local";
export const LOCAL_PROFILE_ID = "profile-local";
export const WORKTREE_EXECUTOR_ID = "exec-worktree";
export const WORKTREE_PROFILE_ID = "profile-worktree";
export const LOCAL_DOCKER_EXECUTOR_ID = "exec-local-docker";
export const SSH_EXECUTOR_ID = "exec-ssh";
export const SSH_PROFILE_ID = "profile-ssh";
export const LOCAL_EXECUTOR_TYPE = "local";
export const AGENT_A_ID = "agent-a";
export const AGENT_B_ID = "agent-b";
export const SEND_TEST_ID = "quick-chat-send";
export const DESCRIPTION_TEST_ID = "task-description-input";
// i18n-exempt: Synthetic prompt fixture used only by Quick Chat tests.
export const PROMPT_MESSAGE = "Review this code";
// i18n-exempt: Test-only label for the Quick Chat configuration-mode harness.
const CONFIGURATION_CHAT_LABEL = "Configuration chat";

type MockExecutorProfile = {
  id: string;
  name: string;
  executor_id: string;
  executor_type: string;
  executor_name: string;
};

type MockExecutor = {
  id: string;
  type: string;
  name: string;
  status: string;
  profiles: MockExecutorProfile[];
};

function createDefaultExecutors(): MockExecutor[] {
  return [
    {
      id: LOCAL_EXECUTOR_ID,
      type: LOCAL_EXECUTOR_TYPE,
      name: "Local",
      status: "active",
      profiles: [
        {
          id: LOCAL_PROFILE_ID,
          name: "Local",
          executor_id: LOCAL_EXECUTOR_ID,
          executor_type: LOCAL_EXECUTOR_TYPE,
          executor_name: "Local",
        },
      ],
    },
    {
      id: WORKTREE_EXECUTOR_ID,
      type: "worktree",
      name: "Worktree",
      status: "active",
      profiles: [
        {
          id: WORKTREE_PROFILE_ID,
          name: "Worktree",
          executor_id: WORKTREE_EXECUTOR_ID,
          executor_type: "worktree",
          executor_name: "Worktree",
        },
      ],
    },
    {
      id: LOCAL_DOCKER_EXECUTOR_ID,
      type: "local_docker",
      name: "Local Docker",
      status: "active",
      profiles: [],
    },
  ];
}

export const quickChatSetupMockState = {
  defaultAgentId: AGENT_A_ID,
  defaultConfigAgentId: AGENT_B_ID,
  chatSubmitKey: "enter" as "enter" | "cmd_enter",
  touchDrawer: false,
  executorsLoaded: true,
  executors: createDefaultExecutors() as MockExecutor[],
  workspaceDefaultExecutorId: null as string | null,
  disabledProfileIds: [] as string[],
  sourceSelections: [] as TaskWorkspaceSelection[],
  sourceRepositories: [] as Array<{ id: string; local_path?: string; default_branch?: string }>,
  agentProfiles: [{ id: AGENT_A_ID }, { id: AGENT_B_ID }] as Array<{
    id: string;
    enabled?: boolean;
  }>,
  quickChatLastUsedByWorkspace: {} as Record<string, unknown>,
};
export const AGENT_SELECTOR_TEST_ID = "agent-profile-selector";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      executors: {
        items: quickChatSetupMockState.executors,
      },
      settingsData: { executorsLoaded: quickChatSetupMockState.executorsLoaded },
      features: { dynamicAgentRouting: true },
      userSettings: {
        chatSubmitKey: quickChatSetupMockState.chatSubmitKey,
        quickChatLastUsedByWorkspace: quickChatSetupMockState.quickChatLastUsedByWorkspace,
      },
      agentProfiles: { items: quickChatSetupMockState.agentProfiles },
      workspaces: {
        items: [
          {
            id: WORKSPACE_ID,
            default_agent_profile_id: quickChatSetupMockState.defaultAgentId,
            default_config_agent_profile_id: quickChatSetupMockState.defaultConfigAgentId,
            default_executor_id: quickChatSetupMockState.workspaceDefaultExecutorId,
          },
        ],
      },
    }),
}));

vi.mock("@/hooks/use-compact-task-chrome", () => ({
  useTouchDrawer: () => quickChatSetupMockState.touchDrawer,
}));

vi.mock("@/components/task-create-dialog-options", () => ({
  useAgentProfileOptions: () =>
    quickChatSetupMockState.agentProfiles.map((profile) => ({
      value: profile.id,
      label: profile.id,
      renderLabel: () => profile.id,
    })),
  useExecutorProfileOptions: (
    profiles: Array<{ id: string; name?: string; executor_type?: string; executor_name?: string }>,
  ) =>
    profiles.map((profile) => {
      const disabled = quickChatSetupMockState.disabledProfileIds.includes(profile.id);
      return {
        value: profile.id,
        label: profile.name ?? profile.id,
        executorType: profile.executor_type,
        disabled,
        ...(disabled ? { disabledReason: "This profile is unavailable." } : {}),
        renderLabel: () => profile.name ?? profile.id,
      };
    }),
  useExecutorHint: () => null,
}));

vi.mock("@/components/task-create-dialog-selectors", () => ({
  TaskFormInputs: ({
    initialDescription,
    initialAttachments,
    descriptionValueRef,
    onDescriptionValueChange,
    onAttachmentsChange,
    onKeyDown,
    toolbarActions,
    toolbarLeadingActions,
    toolbarAttachmentActions,
    contextLeadingContent,
  }: {
    initialDescription: string;
    initialAttachments?: FileAttachment[];
    descriptionValueRef: React.RefObject<TaskFormInputsHandle | null>;
    onDescriptionValueChange?: (message: string) => void;
    onAttachmentsChange?: (attachments: FileAttachment[]) => void;
    onKeyDown?: (event: React.KeyboardEvent<HTMLTextAreaElement>) => void;
    toolbarActions?: ReactNode;
    toolbarLeadingActions?: ReactNode;
    toolbarAttachmentActions?: ReactNode;
    contextLeadingContent?: ReactNode;
  }) => {
    const [attachments] = useState(initialAttachments ?? []);
    const inputRef = useRef<HTMLTextAreaElement>(null);
    useEffect(() => onAttachmentsChange?.(attachments), [attachments, onAttachmentsChange]);
    descriptionValueRef.current = {
      getValue: () => inputRef.current?.value ?? initialDescription,
      setValue: (value) => {
        if (inputRef.current) inputRef.current.value = value;
        onDescriptionValueChange?.(value);
      },
      getAttachments: () => attachments,
    };
    return (
      <div data-testid="mock-opening-composer">
        <textarea
          ref={inputRef}
          data-testid={DESCRIPTION_TEST_ID}
          defaultValue={initialDescription}
          onChange={(event) => onDescriptionValueChange?.(event.target.value)}
          onKeyDown={onKeyDown}
        />
        {contextLeadingContent}
        {toolbarLeadingActions}
        {toolbarAttachmentActions}
        {toolbarActions}
      </div>
    );
  },
}));

vi.mock("./quick-chat-agent-picker", () => ({
  QuickChatAgentPicker: ({
    triggerId,
    value,
    onValueChange,
    placeholder,
  }: {
    triggerId?: string;
    value: string;
    onValueChange: (value: string) => void;
    placeholder: string;
  }) => (
    <button
      type="button"
      id={triggerId}
      data-testid={AGENT_SELECTOR_TEST_ID}
      className="border-input"
      onClick={() => onValueChange(AGENT_B_ID)}
    >
      {value || placeholder}
    </button>
  ),
}));

vi.mock("@/components/task-create-dialog-workspace-repo-chips", () => ({
  WorkspaceRepoChips: () => null,
}));

vi.mock("@/components/task-create-dialog-mixed-repository-chips", () => ({
  MixedRepositoryChips: () => null,
}));

function buildMockQuickChatSources(args: { workspaceId: string; draft: QuickChatSetupDraft }) {
  const selections = args.draft.repositoriesExplicit
    ? args.draft.workspaceSources
    : quickChatSetupMockState.sourceSelections;
  const repositories = quickChatSetupMockState.sourceRepositories;
  const repositoryCount = selections.filter((selection) => selection.kind !== "folder").length;
  const folderCount = selections.filter((selection) => selection.kind === "folder").length;
  const firstRepo = selections.find((selection) => selection.kind === "local");
  return {
    selections,
    rows: [],
    remoteRows: [],
    repositories,
    discoveredRepositories: [],
    repositorySets: { sets: [], onApply: () => undefined, rows: [], repositories: [] },
    remoteOriginFormState: {
      repositorySelections: selections,
      repositories: [],
      remoteRepos: [],
      remoteProviderReadiness: {},
      useRemote: false,
      updateRepository: () => undefined,
    },
    repositoryCount,
    folderCount,
    sourceCount: selections.length,
    sourcePickerProps: {
      fs: {
        noRepository: selections.length === 0,
        repositorySelections: selections,
        repositories: firstRepo ? [firstRepo] : [],
        currentLocalBranch: "",
        currentLocalBranchLoading: false,
      },
      repositories,
      workspaceId: args.workspaceId,
      isLocalExecutor: false,
      onRowRepositoryChange: () => undefined,
      onRowBranchChange: () => undefined,
    },
    selectionInvalid: false,
    rememberedInvalid: false,
    validationMessage: undefined,
    setCurrentLocalBranch: () => undefined,
    setCurrentLocalBranchLoading: () => undefined,
  };
}

function buildMockSourceData(args: { workspaceId: string; draft: QuickChatSetupDraft }) {
  const sources = buildMockQuickChatSources(args);
  return {
    selection: {
      selections: sources.selections,
      rows: sources.rows,
      remoteRows: sources.remoteRows,
      setCurrentLocalBranch: sources.setCurrentLocalBranch,
      setCurrentLocalBranchLoading: sources.setCurrentLocalBranchLoading,
    },
    rememberedFolderValidation: { checking: false, invalidFolderKeys: [] },
    queries: {
      repositories: sources.repositories,
      discovery: { repositories: [], hasSnapshot: false, isRefreshing: false },
    },
    repositoriesLoading: false,
    picker: {
      sourcePickerProps: sources.sourcePickerProps,
      repositorySets: sources.repositorySets,
      remoteOriginFormState: sources.remoteOriginFormState,
    },
  };
}

vi.mock("./use-quick-chat-sources", () => ({
  useQuickChatSources: (args: { workspaceId: string; draft: QuickChatSetupDraft }) =>
    buildMockQuickChatSources(args),
  useQuickChatSourcesData: (args: { workspaceId: string; draft: QuickChatSetupDraft }) =>
    buildMockSourceData(args),
  finalizeQuickChatSources: (
    _data: unknown,
    args: { workspaceId: string; draft: QuickChatSetupDraft },
  ) => buildMockQuickChatSources(args),
}));

vi.mock("@/hooks/domains/workspace/use-repositories", () => ({
  useRepositories: () => ({ repositories: [], isLoading: false }),
}));

vi.mock("@/hooks/domains/features/use-feature", () => ({ useFeature: () => true }));
vi.mock("@/hooks/domains/system/use-executor-policy", () => ({
  useExecutorAvailabilityQuery: () => ({ data: { effective: {} } }),
}));
vi.mock("@/hooks/domains/settings/use-remote-auth-specs", () => ({
  useRemoteAuthSpecs: () => ({ loaded: true, specs: [] }),
}));

vi.mock("@kandev/ui/tooltip", () => ({
  Tooltip: ({ children }: { children: ReactNode }) => <>{children}</>,
  TooltipContent: ({ children }: { children: ReactNode }) => <>{children}</>,
  TooltipTrigger: ({ children }: { children: ReactNode }) => <>{children}</>,
}));

vi.mock("./configuration-chat-toggle", () => ({
  ConfigurationChatToggle: ({
    checked,
    onCheckedChange,
  }: {
    checked: boolean;
    onCheckedChange: (checked: boolean) => void;
  }) => (
    <button
      role="switch"
      aria-checked={checked}
      aria-label={CONFIGURATION_CHAT_LABEL}
      onClick={() => onCheckedChange(!checked)}
    >
      {CONFIGURATION_CHAT_LABEL}
    </button>
  ),
}));

export const initialDraft: QuickChatSetupDraft = {
  message: "",
  attachments: [],
  agentProfileId: AGENT_A_ID,
  agentProfileExplicit: false,
  repositoriesExplicit: false,
  destinationExplicit: false,
  destination: undefined,
  repositories: [],
  workspaceSources: [],
};

export const props = {
  workspaceId: WORKSPACE_ID,
  kind: "chat" as const,
  canCreateConfigurationChat: true,
  defaultConfigProfileId: AGENT_B_ID,
  pendingAgentId: null,
  configurationStarting: false,
  configurationError: null,
  quickChatError: null,
  pendingCreation: null,
  checkingCreation: false,
  onCheckCreation: vi.fn().mockResolvedValue(undefined),
  onRetryCreation: vi.fn().mockResolvedValue(false),
  onDeleteCreation: vi.fn().mockResolvedValue(undefined),
  draft: initialDraft,
  onDraftChange: vi.fn(),
  onStartQuickChat: vi.fn().mockResolvedValue(true),
  onStartConfigChat: vi.fn().mockResolvedValue(true),
  onKindChange: vi.fn(),
  onDiscardDraft: vi.fn(),
  onRegisterDiscard: vi.fn(() => () => {}),
};

export function QuickChatSetupHarness({
  overrides = {},
}: {
  overrides?: Partial<ComponentProps<typeof QuickChatSetup>>;
}) {
  const [draft, setDraft] = useState(overrides.draft ?? initialDraft);
  const handleDraftChange = useCallback((patch: Partial<QuickChatSetupDraft>) => {
    props.onDraftChange(patch);
    setDraft((current) => ({ ...current, ...patch }));
  }, []);
  return (
    <QuickChatSetup {...props} {...overrides} draft={draft} onDraftChange={handleDraftChange} />
  );
}

export function resetQuickChatSetupState() {
  quickChatSetupMockState.defaultAgentId = AGENT_A_ID;
  quickChatSetupMockState.defaultConfigAgentId = AGENT_B_ID;
  quickChatSetupMockState.chatSubmitKey = "enter";
  quickChatSetupMockState.touchDrawer = false;
  quickChatSetupMockState.executorsLoaded = true;
  quickChatSetupMockState.executors = createDefaultExecutors();
  quickChatSetupMockState.workspaceDefaultExecutorId = null;
  quickChatSetupMockState.disabledProfileIds = [];
  quickChatSetupMockState.sourceSelections = [];
  quickChatSetupMockState.sourceRepositories = [];
  quickChatSetupMockState.agentProfiles = [{ id: AGENT_A_ID }, { id: AGENT_B_ID }];
  quickChatSetupMockState.quickChatLastUsedByWorkspace = {};
}
