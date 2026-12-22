import { expect, it } from "vitest";
import { resolveQuickChatEnvironmentPreference } from "./quick-chat-environment-model";

const DOCKER_EXECUTOR_TYPE = "local_docker";
const DOCKER_EXECUTOR_ID = "docker-exec";
const LOCAL_EXECUTOR_ID = "local-exec";
const WORKTREE_EXECUTOR_ID = "worktree-exec";
const LOCAL_PROFILE_ID = "local-1";
const WORKTREE_PROFILE_ID = "worktree-1";
const DOCKER_PROFILE_ID = "docker-1";
const AMBIGUOUS_FAILURE = "ambiguous-profile";
const profiles = [
  {
    id: LOCAL_PROFILE_ID,
    executor_id: LOCAL_EXECUTOR_ID,
    executor_type: "local",
    name: "Local",
  },
  {
    id: WORKTREE_PROFILE_ID,
    executor_id: WORKTREE_EXECUTOR_ID,
    executor_type: "worktree",
    name: "Worktree",
  },
  {
    id: DOCKER_PROFILE_ID,
    executor_id: DOCKER_EXECUTOR_ID,
    executor_type: DOCKER_EXECUTOR_TYPE,
    name: "Docker",
  },
  {
    id: "docker-2",
    executor_id: DOCKER_EXECUTOR_ID,
    executor_type: DOCKER_EXECUTOR_TYPE,
    name: "Docker dev",
  },
];

it("@covers AC-TASKS-QUICK-CHAT-SETUP-004.8 prefers a compatible remembered Worktree profile for repositories", () => {
  expect(
    resolveQuickChatEnvironmentPreference({
      profiles: [
        ...profiles,
        {
          id: "worktree-custom",
          executor_id: "worktree-custom-exec",
          executor_type: "worktree",
          name: "Isolated review",
        },
      ],
      remembered: { executorId: "worktree-custom-exec", profileId: "worktree-custom" },
      workspaceDefaultExecutorId: DOCKER_EXECUTOR_ID,
      hasRepositories: true,
      chooserVisible: true,
      isUsable: () => true,
    }),
  ).toMatchObject({
    profile: { id: "worktree-custom" },
    source: "remembered",
    rememberedInvalid: false,
    requiresProfile: false,
  });
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-004.8 yields remembered and workspace defaults of other executor types to Worktree", () => {
  expect(
    resolveQuickChatEnvironmentPreference({
      profiles,
      remembered: { executorId: DOCKER_EXECUTOR_ID, profileId: DOCKER_PROFILE_ID },
      workspaceDefaultExecutorId: LOCAL_EXECUTOR_ID,
      hasRepositories: true,
      chooserVisible: true,
      isUsable: () => true,
    }),
  ).toMatchObject({
    profile: { id: WORKTREE_PROFILE_ID },
    source: "fallback",
    rememberedInvalid: false,
    requiresProfile: false,
  });
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 chooses Local for scratch and folder drafts when the chooser is hidden", () => {
  for (const remembered of [
    undefined,
    { executorId: WORKTREE_EXECUTOR_ID, profileId: WORKTREE_PROFILE_ID },
    { executorId: DOCKER_EXECUTOR_ID, profileId: DOCKER_PROFILE_ID },
  ]) {
    expect(
      resolveQuickChatEnvironmentPreference({
        profiles,
        ...(remembered ? { remembered } : {}),
        workspaceDefaultExecutorId: DOCKER_EXECUTOR_ID,
        hasRepositories: false,
        chooserVisible: false,
        isUsable: () => true,
      }),
    ).toMatchObject({
      profile: { id: LOCAL_PROFILE_ID },
      requiresProfile: false,
      failure: undefined,
    });
  }
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 keeps eligible remembered and workspace defaults when the chooser is visible", () => {
  expect(
    resolveQuickChatEnvironmentPreference({
      profiles,
      remembered: { executorId: DOCKER_EXECUTOR_ID, profileId: DOCKER_PROFILE_ID },
      workspaceDefaultExecutorId: LOCAL_EXECUTOR_ID,
      hasRepositories: false,
      chooserVisible: true,
      isUsable: () => true,
    }),
  ).toMatchObject({
    profile: { id: DOCKER_PROFILE_ID },
    source: "remembered",
    rememberedInvalid: false,
  });

  expect(
    resolveQuickChatEnvironmentPreference({
      profiles,
      workspaceDefaultExecutorId: DOCKER_EXECUTOR_ID,
      hasRepositories: false,
      chooserVisible: true,
      isUsable: (profile) => profile.id === DOCKER_PROFILE_ID,
    }),
  ).toMatchObject({
    profile: { id: DOCKER_PROFILE_ID },
    source: "default",
    rememberedInvalid: false,
  });

  expect(
    resolveQuickChatEnvironmentPreference({
      profiles,
      remembered: { executorId: "missing", profileId: "missing-profile" },
      workspaceDefaultExecutorId: LOCAL_EXECUTOR_ID,
      hasRepositories: false,
      chooserVisible: true,
      isUsable: () => true,
    }),
  ).toMatchObject({
    profile: { id: LOCAL_PROFILE_ID },
    source: "default",
    rememberedInvalid: true,
  });
});

it("leaves a multi-profile workspace default unresolved for manual choice when the chooser is visible", () => {
  expect(
    resolveQuickChatEnvironmentPreference({
      profiles,
      workspaceDefaultExecutorId: DOCKER_EXECUTOR_ID,
      hasRepositories: false,
      chooserVisible: true,
      isUsable: () => true,
    }),
  ).toMatchObject({
    profile: undefined,
    source: "default",
    requiresProfile: true,
    failure: AMBIGUOUS_FAILURE,
  });
});

it("prefers the unique system-named host profile then the sole eligible profile", () => {
  const customLocal = [
    { id: "custom-a", executor_id: LOCAL_EXECUTOR_ID, executor_type: "local", name: "Desktop" },
    { id: "custom-b", executor_id: LOCAL_EXECUTOR_ID, executor_type: "local", name: "Notebook" },
  ];
  expect(
    resolveQuickChatEnvironmentPreference({
      profiles: customLocal,
      hasRepositories: false,
      chooserVisible: false,
      isUsable: () => true,
    }),
  ).toMatchObject({
    profile: undefined,
    requiresProfile: true,
    failure: AMBIGUOUS_FAILURE,
  });

  expect(
    resolveQuickChatEnvironmentPreference({
      profiles: [...customLocal, profiles[0]],
      hasRepositories: false,
      chooserVisible: false,
      isUsable: () => true,
    }),
  ).toMatchObject({ profile: { id: LOCAL_PROFILE_ID }, source: "fallback" });

  expect(
    resolveQuickChatEnvironmentPreference({
      profiles: [customLocal[0]],
      hasRepositories: false,
      chooserVisible: false,
      isUsable: () => true,
    }),
  ).toMatchObject({ profile: { id: "custom-a" }, source: "fallback" });
});

it("@covers AC-TASKS-QUICK-CHAT-SETUP-003.10 reports missing, unavailable, and ambiguous required host profiles", () => {
  expect(
    resolveQuickChatEnvironmentPreference({
      profiles: [
        {
          id: LOCAL_PROFILE_ID,
          executor_id: LOCAL_EXECUTOR_ID,
          executor_type: "local",
        },
      ],
      hasRepositories: true,
      chooserVisible: false,
      isUsable: () => true,
    }),
  ).toMatchObject({
    profile: undefined,
    requiresProfile: true,
    failure: "missing-profile",
  });

  expect(
    resolveQuickChatEnvironmentPreference({
      profiles: [profiles[0], profiles[1]],
      hasRepositories: true,
      chooserVisible: false,
      isUsable: (profile) => profile.executor_type !== "worktree",
    }),
  ).toMatchObject({
    profile: undefined,
    requiresProfile: true,
    failure: "unavailable",
  });

  expect(
    resolveQuickChatEnvironmentPreference({
      profiles: [
        profiles[0],
        { ...profiles[1], id: "worktree-a", name: "Review A" },
        { ...profiles[1], id: "worktree-b", name: "Review B" },
      ],
      hasRepositories: true,
      chooserVisible: false,
      isUsable: () => true,
    }),
  ).toMatchObject({
    profile: undefined,
    requiresProfile: true,
    failure: AMBIGUOUS_FAILURE,
  });
});

it("keeps same-executor multi-profile ambiguity unresolved when the chooser is hidden", () => {
  expect(
    resolveQuickChatEnvironmentPreference({
      profiles: [
        profiles[0],
        { ...profiles[1], id: "worktree-a", name: "Alder Day" },
        { ...profiles[1], id: "worktree-b", name: "Alder Night" },
      ],
      workspaceDefaultExecutorId: WORKTREE_EXECUTOR_ID,
      hasRepositories: true,
      chooserVisible: false,
      isUsable: () => true,
    }),
  ).toMatchObject({
    profile: undefined,
    requiresProfile: true,
    failure: AMBIGUOUS_FAILURE,
  });
});

it("reports an unavailable remembered setup only when its pair cannot resolve", () => {
  expect(
    resolveQuickChatEnvironmentPreference({
      profiles,
      remembered: { executorId: "missing", profileId: "missing-profile" },
      workspaceDefaultExecutorId: LOCAL_EXECUTOR_ID,
      hasRepositories: false,
      chooserVisible: false,
      isUsable: () => true,
    }),
  ).toMatchObject({
    profile: { id: LOCAL_PROFILE_ID },
    source: "default",
    rememberedInvalid: true,
  });
});
