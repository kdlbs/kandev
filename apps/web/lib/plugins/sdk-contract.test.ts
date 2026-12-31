import { describe, expect, it } from "vitest";
import type { MouseEventHandler, PointerEventHandler, RefObject } from "react";
import type {
  ChatTopBarSlotProps as PublicChatTopBarSlotProps,
  ChatSubmitDecorationSlotProps as PublicChatSubmitDecorationSlotProps,
  HostReact as PublicHostReact,
  MainTopBarSlotProps as PublicMainTopBarSlotProps,
  PluginComposerSlotProps as PublicPluginComposerSlotProps,
  PluginTaskCreatedIdentity as PublicPluginTaskCreatedIdentity,
  PluginConversationApi as PublicPluginConversationApi,
  PluginConversationError as PublicPluginConversationError,
  PluginConversationMessage as PublicPluginConversationMessage,
  PluginConversationTurn as PublicPluginConversationTurn,
  PluginDataActivity as PublicPluginDataActivity,
  PluginDataOpenStep as PublicPluginDataOpenStep,
  PluginDataOpenTask as PublicPluginDataOpenTask,
  PluginDataOpenTasks as PublicPluginDataOpenTasks,
  PluginDataOpenTasksResource as PublicPluginDataOpenTasksResource,
  PluginDataPage as PublicPluginDataPage,
  PluginDataResource as PublicPluginDataResource,
  PluginDataResult as PublicPluginDataResult,
  PluginDataSession as PublicPluginDataSession,
  PluginDataSnapshot as PublicPluginDataSnapshot,
  PluginDataState as PublicPluginDataState,
  PluginDataStatus as PublicPluginDataStatus,
  PluginDataTask as PublicPluginDataTask,
  PluginDataV1 as PublicPluginDataV1,
  PluginHostApi as PublicPluginHostApi,
  PluginActionElement as PublicPluginActionElement,
  PluginActionGroupProps as PublicPluginActionGroupProps,
  PluginActionProps as PublicPluginActionProps,
  PluginNavSection as PublicPluginNavSection,
  PluginPersonalSettingsSlotProps as PublicPluginPersonalSettingsSlotProps,
  PluginRegistry as PublicPluginRegistry,
  PluginSessionMessagesQuery as PublicPluginSessionMessagesQuery,
  PluginSettingsRowProps as PublicPluginSettingsRowProps,
  PluginSessionMessagesState as PublicPluginSessionMessagesState,
  PluginSessionTurnsState as PublicPluginSessionTurnsState,
  PluginTaskPanelContext as PublicPluginTaskPanelContext,
  PluginTaskPanelProps as PublicPluginTaskPanelProps,
  PluginTaskCreatedHandler as PublicPluginTaskCreatedHandler,
  PluginUIApi as PublicPluginUIApi,
  RegisterPluginTaskCreatedHandler as PublicRegisterPluginTaskCreatedHandler,
  RepositoryProviderRegistration as PublicRepositoryProviderRegistration,
  ReviewSummary as PublicReviewSummary,
  ReviewTaskAssociation as PublicReviewTaskAssociation,
  TaskMenuActionRegistration as PublicTaskMenuActionRegistration,
  TaskMenuSubItemRegistration as PublicTaskMenuSubItemRegistration,
  TaskPanelRegistration as PublicTaskPanelRegistration,
} from "@kdlbs/plugin-sdk";
import type {
  ChatTopBarSlotProps as HostChatTopBarSlotProps,
  ChatSubmitDecorationSlotProps as HostChatSubmitDecorationSlotProps,
  MainTopBarSlotProps as HostMainTopBarSlotProps,
  PluginConversationApi,
  PluginConversationError,
  PluginConversationMessage,
  PluginConversationTurn,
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
  PluginHostApi,
  PluginActionElement,
  PluginActionGroupProps,
  PluginActionProps,
  PluginNavSection,
  PluginPersonalSettingsSlotProps,
  PluginRegistry,
  PluginSettingsRowProps,
  NavItem,
  PluginSessionMessagesQuery,
  PluginSessionMessagesState,
  PluginSessionTurnsState,
  PluginTaskPanelContext,
  PluginTaskPanelProps,
  PluginComposerSlotProps,
  PluginTaskCreatedIdentity,
  PluginTaskCreatedHandler,
  RegisterPluginTaskCreatedHandler,
  RepositoryProviderRegistration,
  ReviewItemSummary,
  ReviewTaskAssociation,
  TaskMenuActionRegistration,
  TaskMenuSubItemRegistration,
  TaskPanelRegistration,
} from "./types";

type MissingPublicHostKeys = Exclude<keyof PublicPluginHostApi, keyof PluginHostApi>;
type MissingPublicRegistryKeys = Exclude<keyof PublicPluginRegistry, keyof PluginRegistry>;
type MissingHostRegistryKeys = Exclude<keyof PluginRegistry, keyof PublicPluginRegistry>;
type RuntimeSatisfiesPublicHost = PluginHostApi extends PublicPluginHostApi ? true : false;
type RuntimeSatisfiesPublicRegistry = PluginRegistry extends PublicPluginRegistry ? true : false;
type SameType<Left, Right> = Left extends Right ? (Right extends Left ? true : false) : false;
type HasUseLayoutEffect = "useLayoutEffect" extends keyof PublicHostReact ? true : false;
type HasPromptMentionText = "PromptMentionText" extends keyof PublicPluginUIApi ? true : false;
type HasConversationApi = "conversation" extends keyof PublicPluginHostApi ? true : false;
type HasTaskMenuItems = "items" extends keyof PublicTaskMenuActionRegistration ? true : false;
type HasTaskPanelWorkspaceId = "workspaceId" extends keyof PublicPluginTaskPanelContext
  ? true
  : false;
type TaskPanelWorkspaceIdIsString = PublicPluginTaskPanelProps["workspaceId"] extends string
  ? true
  : false;
type HasActionClassName = "className" extends keyof PublicPluginActionProps ? true : false;
type ActionIsCallable = PublicPluginUIApi["Action"] extends (
  props: PublicPluginActionProps,
) => unknown
  ? true
  : false;
type FeatureDetectablePluginUI = Pick<PublicPluginUIApi, "Button"> &
  Partial<Pick<PublicPluginUIApi, "Action">>;

const reactActionClick: MouseEventHandler<HTMLButtonElement> = (event) =>
  event.currentTarget.click();
const reactActionPointerDown: PointerEventHandler<HTMLButtonElement> = (event) =>
  event.currentTarget.setPointerCapture(event.pointerId);
const reactActionRef: RefObject<HTMLButtonElement | null> = { current: null };
const pluginActionConsumerProps: PublicPluginActionProps = {
  label: "Localized action name",
  onClick: reactActionClick,
  onPointerDown: reactActionPointerDown,
  ref: reactActionRef,
};

const registerTaskCreatedHandler: PublicRegisterPluginTaskCreatedHandler = (handler) => {
  void handler;
  return () => {};
};
const taskCreatedPluginConsumerProps: PublicPluginComposerSlotProps = {
  surface: "task-create",
  presentation: "desktop",
  taskId: null,
  activeSessionId: null,
  sessionIds: [],
  disabled: false,
  submittable: true,
  composer: {
    insertText: () => ({ status: "inserted" }),
    focus: () => ({ status: "focused" }),
    submit: async () => ({ status: "submitted" }),
    insertLineBreak: () => ({ status: "inserted" }),
    undo: () => ({ status: "undone" }),
    clear: () => ({ status: "cleared" }),
  },
  registerTaskCreatedHandler,
};

const legacyHostUIConsumer: FeatureDetectablePluginUI = { Button: () => null };
const actionCapableHostUIConsumer: FeatureDetectablePluginUI = {
  Button: () => null,
  Action: (props) => props.label,
};

function hasStandardAction(ui: FeatureDetectablePluginUI): boolean {
  return typeof ui.Action === "function";
}

// A registration that predates submenus must keep compiling unchanged, and the
// submenu shape must be expressible: that pair is the whole compatibility story
// of the optional `items` field.
const flatOnlyTaskMenuAction: PublicTaskMenuActionRegistration = {
  id: "legacy",
  label: "Legacy",
  group: "primary",
  run: () => {},
};
const submenuTaskMenuAction: PublicTaskMenuActionRegistration = {
  id: "submenu",
  label: "Submenu",
  group: "primary",
  items: () => [{ id: "child", label: "Child", run: () => {} }],
  run: () => {},
};

const legacyTaskPanelRegistration: PublicTaskPanelRegistration = {
  id: "legacy",
  title: "Legacy",
  Component: () => null,
};

const legacyNavItem: Parameters<PublicPluginRegistry["registerNavItem"]>[0] = {
  id: "legacy",
  label: "Legacy",
  path: "/legacy",
};
const linkedNavItem: Parameters<PublicPluginRegistry["registerNavItem"]>[0] = {
  ...legacyNavItem,
  section: "integrations",
  integrationId: "legacy-integration",
};

function publicHostContract(value: PluginHostApi): PublicPluginHostApi {
  return value;
}

function publicRegistryContract(value: PluginRegistry): PublicPluginRegistry {
  return value;
}
describe("public plugin SDK", () => {
  it("is satisfied by the host runtime contracts", () => {
    const hostHasEveryPublicKey: MissingPublicHostKeys extends never ? true : false = true;
    const registryHasEveryPublicKey: MissingPublicRegistryKeys extends never ? true : false = true;
    const publicHasEveryRegistryKey: MissingHostRegistryKeys extends never ? true : false = true;
    const runtimeSatisfiesPublicHost: RuntimeSatisfiesPublicHost = true;
    const runtimeSatisfiesPublicRegistry: RuntimeSatisfiesPublicRegistry = true;
    const repositoryProviderIsCanonical: SameType<
      RepositoryProviderRegistration,
      PublicRepositoryProviderRegistration
    > = true;
    const reviewSummaryIsCanonical: SameType<ReviewItemSummary, PublicReviewSummary> = true;
    const associationIsCanonical: SameType<ReviewTaskAssociation, PublicReviewTaskAssociation> =
      true;
    // Named-import equality, not just structural: a plugin author writes
    // `import type { PluginNavSection } from "@kdlbs/plugin-sdk"` verbatim, and
    // TS's structural typing can't otherwise tell an inline union from a named export.
    const navSectionIsCanonical: SameType<PluginNavSection, PublicPluginNavSection> = true;
    const mainTopBarSlotPropsAreCanonical: SameType<
      HostMainTopBarSlotProps,
      PublicMainTopBarSlotProps
    > = true;
    const chatTopBarSlotPropsAreCanonical: SameType<
      HostChatTopBarSlotProps,
      PublicChatTopBarSlotProps
    > = true;
    const chatSubmitDecorationSlotPropsAreCanonical: SameType<
      HostChatSubmitDecorationSlotProps,
      PublicChatSubmitDecorationSlotProps
    > = true;
    const conversationMessageIsCanonical: SameType<
      PluginConversationMessage,
      PublicPluginConversationMessage
    > = true;
    const conversationTurnIsCanonical: SameType<
      PluginConversationTurn,
      PublicPluginConversationTurn
    > = true;
    const conversationErrorIsCanonical: SameType<
      PluginConversationError,
      PublicPluginConversationError
    > = true;
    const messagesQueryIsCanonical: SameType<
      PluginSessionMessagesQuery,
      PublicPluginSessionMessagesQuery
    > = true;
    const messagesStateIsCanonical: SameType<
      PluginSessionMessagesState,
      PublicPluginSessionMessagesState
    > = true;
    const turnsStateIsCanonical: SameType<PluginSessionTurnsState, PublicPluginSessionTurnsState> =
      true;
    const conversationApiIsCanonical: SameType<PluginConversationApi, PublicPluginConversationApi> =
      true;
    const taskPanelContextIsCanonical: SameType<
      PluginTaskPanelContext,
      PublicPluginTaskPanelContext
    > = true;
    const taskPanelPropsAreCanonical: SameType<PluginTaskPanelProps, PublicPluginTaskPanelProps> =
      true;
    const taskPanelRegistrationIsCanonical: SameType<
      TaskPanelRegistration,
      PublicTaskPanelRegistration
    > = true;
    const publicTaskPanelHasWorkspaceId: HasTaskPanelWorkspaceId = true;
    const taskPanelWorkspaceIdIsString: TaskPanelWorkspaceIdIsString = true;
    const publicReactHasLayoutEffect: HasUseLayoutEffect = true;
    const publicUiHasPromptMentionText: HasPromptMentionText = true;
    const publicHostHasConversation: HasConversationApi = true;
    expect(hostHasEveryPublicKey).toBe(true);
    expect(registryHasEveryPublicKey).toBe(true);
    expect(publicHasEveryRegistryKey).toBe(true);
    expect(runtimeSatisfiesPublicHost).toBe(true);
    expect(runtimeSatisfiesPublicRegistry).toBe(true);
    expect(repositoryProviderIsCanonical).toBe(true);
    expect(reviewSummaryIsCanonical).toBe(true);
    expect(associationIsCanonical).toBe(true);
    expect(navSectionIsCanonical).toBe(true);
    expect(mainTopBarSlotPropsAreCanonical).toBe(true);
    expect(chatTopBarSlotPropsAreCanonical).toBe(true);
    expect(chatSubmitDecorationSlotPropsAreCanonical).toBe(true);
    expect(conversationMessageIsCanonical).toBe(true);
    expect(conversationTurnIsCanonical).toBe(true);
    expect(conversationErrorIsCanonical).toBe(true);
    expect(messagesQueryIsCanonical).toBe(true);
    expect(messagesStateIsCanonical).toBe(true);
    expect(turnsStateIsCanonical).toBe(true);
    expect(conversationApiIsCanonical).toBe(true);
    expect(taskPanelContextIsCanonical).toBe(true);
    expect(taskPanelPropsAreCanonical).toBe(true);
    expect(taskPanelRegistrationIsCanonical).toBe(true);
    expect(publicTaskPanelHasWorkspaceId).toBe(true);
    expect(taskPanelWorkspaceIdIsString).toBe(true);
    expect(publicReactHasLayoutEffect).toBe(true);
    expect(publicUiHasPromptMentionText).toBe(true);
    expect(publicHostHasConversation).toBe(true);
    expect(legacyTaskPanelRegistration.title).toBe("Legacy");
    expect(publicHostContract).toBeTypeOf("function");
    expect(publicRegistryContract).toBeTypeOf("function");
  });
});

describe("plugin data v1 SDK contract", () => {
  it("publishes the same data types as the host and keeps the surface optional", () => {
    type HasDataV1 = "dataV1" extends keyof PublicPluginHostApi ? true : false;
    const publicHostHasDataV1: HasDataV1 = true;
    const hostWithoutDataV1: Pick<PublicPluginHostApi, "dataV1"> = {};
    const dataV1IsCanonical: SameType<PluginDataV1, PublicPluginDataV1> = true;
    const dataResultIsCanonical: SameType<PluginDataResult, PublicPluginDataResult> = true;
    const dataSnapshotIsCanonical: SameType<
      PluginDataSnapshot<PluginDataStatus>,
      PublicPluginDataSnapshot<PublicPluginDataStatus>
    > = true;
    const dataResourceIsCanonical: SameType<
      PluginDataResource<PluginDataStatus>,
      PublicPluginDataResource<PublicPluginDataStatus>
    > = true;
    const dataStateIsCanonical: SameType<PluginDataState, PublicPluginDataState> = true;
    const dataStatusIsCanonical: SameType<PluginDataStatus, PublicPluginDataStatus> = true;
    const dataTaskIsCanonical: SameType<PluginDataTask, PublicPluginDataTask> = true;
    const dataActivityIsCanonical: SameType<PluginDataActivity, PublicPluginDataActivity> = true;
    const dataOpenStepIsCanonical: SameType<PluginDataOpenStep, PublicPluginDataOpenStep> = true;
    const dataOpenTaskIsCanonical: SameType<PluginDataOpenTask, PublicPluginDataOpenTask> = true;
    const dataOpenTasksIsCanonical: SameType<PluginDataOpenTasks, PublicPluginDataOpenTasks> = true;
    const dataOpenTasksResourceIsCanonical: SameType<
      PluginDataOpenTasksResource,
      PublicPluginDataOpenTasksResource
    > = true;
    const dataSessionIsCanonical: SameType<PluginDataSession, PublicPluginDataSession> = true;
    const dataPageIsCanonical: SameType<
      PluginDataPage<PluginDataTask>,
      PublicPluginDataPage<PublicPluginDataTask>
    > = true;

    expect(publicHostHasDataV1).toBe(true);
    expect(hostWithoutDataV1.dataV1).toBeUndefined();
    expect(dataV1IsCanonical).toBe(true);
    expect(dataResultIsCanonical).toBe(true);
    expect(dataSnapshotIsCanonical).toBe(true);
    expect(dataResourceIsCanonical).toBe(true);
    expect(dataStateIsCanonical).toBe(true);
    expect(dataStatusIsCanonical).toBe(true);
    expect(dataTaskIsCanonical).toBe(true);
    expect(dataActivityIsCanonical).toBe(true);
    expect(dataOpenStepIsCanonical).toBe(true);
    expect(dataOpenTaskIsCanonical).toBe(true);
    expect(dataOpenTasksIsCanonical).toBe(true);
    expect(dataOpenTasksResourceIsCanonical).toBe(true);
    expect(dataSessionIsCanonical).toBe(true);
    expect(dataPageIsCanonical).toBe(true);
  });
});

describe("plugin nav item SDK contract", () => {
  it("accepts an optional integration link on a nav item", () => {
    const navItemIsCanonical: SameType<
      NavItem,
      Parameters<PublicPluginRegistry["registerNavItem"]>[0]
    > = true;
    const linkedNavItemIsHostNavItem: NavItem = linkedNavItem;
    expect(navItemIsCanonical).toBe(true);
    expect(linkedNavItemIsHostNavItem.integrationId).toBe("legacy-integration");
    expect(legacyNavItem.integrationId).toBeUndefined();
  });
});

describe("task creation completion SDK contract", () => {
  it("publishes generic, matching host and plugin callback types", () => {
    const composerSlotPropsAreCanonical: SameType<
      PluginComposerSlotProps,
      PublicPluginComposerSlotProps
    > = true;
    const createdTaskIdentityIsCanonical: SameType<
      PluginTaskCreatedIdentity,
      PublicPluginTaskCreatedIdentity
    > = true;
    const taskCreatedHandlerIsCanonical: SameType<
      PluginTaskCreatedHandler,
      PublicPluginTaskCreatedHandler
    > = true;
    const taskCreatedRegistrationIsCanonical: SameType<
      RegisterPluginTaskCreatedHandler,
      PublicRegisterPluginTaskCreatedHandler
    > = true;

    expect(composerSlotPropsAreCanonical).toBe(true);
    expect(createdTaskIdentityIsCanonical).toBe(true);
    expect(taskCreatedHandlerIsCanonical).toBe(true);
    expect(taskCreatedRegistrationIsCanonical).toBe(true);
    expect(taskCreatedPluginConsumerProps.registerTaskCreatedHandler).toBe(
      registerTaskCreatedHandler,
    );
  });
});

// The registrations this feature adds to the public SDK. A plugin author
// imports these names verbatim, and the host's runtime-facing types must stay
// identical to them, including the optional `items` field.
describe("task menu submenu SDK contract", () => {
  it("is canonical in both directions", () => {
    const taskMenuActionRegistrationIsCanonical: SameType<
      TaskMenuActionRegistration,
      PublicTaskMenuActionRegistration
    > = true;
    const taskMenuSubItemRegistrationIsCanonical: SameType<
      TaskMenuSubItemRegistration,
      PublicTaskMenuSubItemRegistration
    > = true;
    const publicTaskMenuActionHasItems: HasTaskMenuItems = true;
    expect(taskMenuActionRegistrationIsCanonical).toBe(true);
    expect(taskMenuSubItemRegistrationIsCanonical).toBe(true);
    expect(publicTaskMenuActionHasItems).toBe(true);
    // A registration that predates submenus still compiles unchanged, and the
    // submenu shape is expressible: that pair is the compatibility story of the
    // optional `items` field.
    expect(flatOnlyTaskMenuAction.run).toBeTypeOf("function");
    expect(submenuTaskMenuAction.items).toBeTypeOf("function");
  });
});

describe("plugin settings SDK contract", () => {
  it("publishes the host SettingsRow and personal-settings slot contracts", () => {
    const rowPropsAreCanonical: SameType<PluginSettingsRowProps, PublicPluginSettingsRowProps> =
      true;
    const personalPropsAreCanonical: SameType<
      PluginPersonalSettingsSlotProps,
      PublicPluginPersonalSettingsSlotProps
    > = true;
    const rowConsumerProps: PublicPluginSettingsRowProps = {
      label: "Setting",
      description: "Explanation",
      control: null,
      controlId: "setting-control",
      touchTarget: "switch",
    };
    const personalConsumerProps: PublicPluginPersonalSettingsSlotProps = {
      pluginId: "example",
      status: "active",
      isAdministrator: false,
      shortcutLink: (bindingId) => ({
        href: `/settings/plugins/example#${bindingId}`,
        onClick: () => {},
      }),
    };

    expect(rowPropsAreCanonical).toBe(true);
    expect(personalPropsAreCanonical).toBe(true);
    const adminProps: PublicPluginPersonalSettingsSlotProps = {
      ...personalConsumerProps,
      isAdministrator: true,
      installationForm: { ref: () => {}, dirty: false, savedRevision: 0 },
      shortcutEditor: (bindingId) => (bindingId === "toggle" ? { ref: () => {} } : null),
    };
    expect(adminProps.shortcutEditor?.("other")).toBeNull();
    expect(adminProps.installationForm?.dirty).toBe(false);
    expect(rowConsumerProps.controlId).toBe("setting-control");
    expect(personalConsumerProps.shortcutLink("toggle")?.href).toContain("toggle");
  });
});

describe("plugin Action SDK contract", () => {
  it("matches the host runtime and accepts standard React event handlers and refs", () => {
    const actionPropsAreCanonical: SameType<PluginActionProps, PublicPluginActionProps> = true;
    const actionGroupPropsAreCanonical: SameType<
      PluginActionGroupProps,
      PublicPluginActionGroupProps
    > = true;
    const actionElementIsCanonical: SameType<PluginActionElement, PublicPluginActionElement> = true;
    const actionHasNoStyleOverride: HasActionClassName = false;
    const actionIsAvailable: ActionIsCallable = true;
    expect(actionPropsAreCanonical).toBe(true);
    expect(actionGroupPropsAreCanonical).toBe(true);
    expect(actionElementIsCanonical).toBe(true);
    expect(actionHasNoStyleOverride).toBe(false);
    expect(actionIsAvailable).toBe(true);
    expect(pluginActionConsumerProps.onPointerDown).toBe(reactActionPointerDown);
  });

  it("supports runtime feature detection for hosts before Action was added", () => {
    const legacy: Pick<PublicPluginUIApi, "Button" | "ActionMenu"> = legacyHostUIConsumer;
    expect(legacy.ActionMenu).toBeUndefined();
    expect(hasStandardAction(legacyHostUIConsumer)).toBe(false);
    expect(hasStandardAction(actionCapableHostUIConsumer)).toBe(true);
  });
});
