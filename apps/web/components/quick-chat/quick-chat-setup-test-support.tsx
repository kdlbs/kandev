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
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
import { QuickChatSetup } from "./quick-chat-setup";

export const WORKSPACE_ID = "workspace-1";
export const LOCAL_EXECUTOR_ID = "exec-local";
export const LOCAL_PROFILE_ID = "profile-local";
export const LOCAL_EXECUTOR_TYPE = "local";
export const AGENT_A_ID = "agent-a";
export const AGENT_B_ID = "agent-b";
export const SEND_TEST_ID = "quick-chat-send";
export const DESCRIPTION_TEST_ID = "task-description-input";
// i18n-exempt: Synthetic prompt fixture used only by Quick Chat tests.
export const PROMPT_MESSAGE = "Review this code";
// i18n-exempt: Test-only label for the Quick Chat configuration-mode harness.
const CONFIGURATION_CHAT_LABEL = "Configuration chat";
export const quickChatSetupMockState = {
  defaultAgentId: AGENT_A_ID,
  defaultConfigAgentId: AGENT_B_ID,
  chatSubmitKey: "enter" as "enter" | "cmd_enter",
  touchDrawer: false,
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
        items: [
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
            id: "exec-worktree",
            type: "worktree",
            name: "Worktree",
            status: "active",
            profiles: [
              {
                id: "profile-worktree",
                name: "Worktree",
                executor_id: "exec-worktree",
                executor_type: "worktree",
                executor_name: "Worktree",
              },
            ],
          },
        ],
      },
      settingsData: { executorsLoaded: true },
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
    profiles: Array<{ id: string; name?: string; executor_type?: string }>,
  ) =>
    profiles.map((profile) => ({
      value: profile.id,
      label: profile.name ?? profile.id,
      executorType: profile.executor_type,
      disabled: false,
      renderLabel: () => profile.name ?? profile.id,
    })),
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
    value,
    onValueChange,
    placeholder,
  }: {
    value: string;
    onValueChange: (value: string) => void;
    placeholder: string;
  }) => (
    <button
      type="button"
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

vi.mock("./use-quick-chat-sources", () => ({
  useQuickChatSources: ({ workspaceId }: { workspaceId: string }) => ({
    selections: [],
    rows: [],
    remoteRows: [],
    repositories: [],
    discoveredRepositories: [],
    repositorySets: { sets: [], onApply: () => undefined, rows: [], repositories: [] },
    remoteOriginFormState: {
      repositorySelections: [],
      repositories: [],
      remoteRepos: [],
      remoteProviderReadiness: {},
      useRemote: false,
      updateRepository: () => undefined,
    },
    repositoryCount: 0,
    folderCount: 0,
    sourceCount: 0,
    sourcePickerProps: {
      fs: {},
      repositories: [],
      workspaceId,
      isLocalExecutor: false,
      onRowRepositoryChange: () => undefined,
      onRowBranchChange: () => undefined,
    },
    selectionInvalid: false,
    rememberedInvalid: false,
    validationMessage: undefined,
    setCurrentLocalBranch: () => undefined,
    setCurrentLocalBranchLoading: () => undefined,
  }),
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
  quickChatSetupMockState.agentProfiles = [{ id: AGENT_A_ID }, { id: AGENT_B_ID }];
  quickChatSetupMockState.quickChatLastUsedByWorkspace = {};
}
