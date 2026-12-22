import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Repository } from "@/lib/types/http";
import { useBindingEditor, type BindingEditorTarget } from "./use-binding-editor";

const SESSION_ID = "session-1";
const WORKSPACE_ID = "workspace-1";
const REPOSITORY_ID = "repository-1";
const ORIGINAL_KEY = "API_TOKEN";
const ORIGINAL_SECRET_ID = "secret-old";
const NEW_KEY = "NEW_TOKEN";
const CREATED_SECRET_ID = "secret-created";
const PREVIEW_SECRET_ID = "__task_environment_preview_secret__";

const mocks = vi.hoisted(() => ({
  getRepository: vi.fn(),
  updateRepository: vi.fn(),
  getWebSocketClient: vi.fn(),
  preview: vi.fn(),
  upsertRepository: vi.fn(),
  markEnvironmentApplyPending: vi.fn(),
}));

vi.mock("@/app/actions/workspaces", () => ({
  getRepositoryAction: mocks.getRepository,
  updateRepositoryAction: mocks.updateRepository,
}));

vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: mocks.getWebSocketClient }));
vi.mock("@/lib/ws/task-environment", () => ({
  requestTaskEnvironmentPreview: mocks.preview,
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      upsertRepository: mocks.upsertRepository,
      markEnvironmentApplyPending: mocks.markEnvironmentApplyPending,
      taskSessions: { items: { "session-1": { task_environment_id: "environment-1" } } },
      sessionAgentctl: {
        itemsBySessionId: { "session-1": { status: "ready", agentExecutionId: "execution-1" } },
      },
    }),
}));

const original = { key: ORIGINAL_KEY, secret_id: ORIGINAL_SECRET_ID };
const repository = (bindings = [original]) =>
  ({ id: REPOSITORY_ID, updated_at: "v1", secret_bindings: bindings }) as unknown as Repository;
const target: BindingEditorTarget = {
  repositoryId: REPOSITORY_ID,
  repositoryName: "api",
  bindings: [original],
  binding: original,
};
const emptyPreview = { conflicts: [], sources: [] };

function renderEditor(
  options: {
    onSaved?: () => void;
    target?: BindingEditorTarget;
    canCreateSecret?: boolean;
    initialDraft?: {
      key: string;
      secretId: string;
      createdSecretId?: string;
    };
  } = {},
) {
  const onSaved = options.onSaved ?? vi.fn();
  const hook = renderHook(() =>
    useBindingEditor({
      sessionId: SESSION_ID,
      workspaceId: WORKSPACE_ID,
      target: options.target ?? target,
      canCreateSecret: options.canCreateSecret ?? false,
      initialDraft: options.initialDraft,
      onSaved,
    }),
  );
  return { ...hook, onSaved };
}

beforeEach(() => {
  vi.clearAllMocks();
  mocks.getRepository.mockResolvedValue(repository());
  mocks.updateRepository.mockImplementation(async (_id, update) =>
    repository(update.secret_bindings),
  );
  mocks.getWebSocketClient.mockReturnValue({});
  mocks.preview.mockResolvedValue(emptyPreview);
});

describe("useBindingEditor retry", () => {
  it("blocks saves when preview fails and saves only after retry succeeds", async () => {
    const { result, onSaved } = renderEditor();
    mocks.preview.mockRejectedValueOnce(new Error("unavailable"));
    act(() => result.current.edit({ secretId: "secret-next" }));

    await act(async () => result.current.save());

    expect(result.current.previewUnavailable).toBe(true);
    expect(mocks.updateRepository).not.toHaveBeenCalled();
    expect(onSaved).not.toHaveBeenCalled();

    await act(async () => result.current.retryPreview(vi.fn()));

    expect(mocks.preview).toHaveBeenCalledTimes(2);
    expect(mocks.updateRepository).toHaveBeenCalledTimes(1);
    expect(onSaved).toHaveBeenCalledTimes(1);
    expect(mocks.markEnvironmentApplyPending).toHaveBeenCalledWith("session-1", {
      taskEnvironmentId: "environment-1",
      agentExecutionId: "execution-1",
    });
  });

  it("retries a failed removal preview with the same removal operation", async () => {
    const { result, onSaved } = renderEditor();
    mocks.preview.mockRejectedValueOnce(new Error("unavailable"));

    await act(async () => result.current.remove());
    expect(mocks.updateRepository).not.toHaveBeenCalled();
    expect(mocks.preview).toHaveBeenLastCalledWith({}, SESSION_ID, {
      repository_id: REPOSITORY_ID,
      secret_bindings: [],
    });

    await act(async () => result.current.retryPreview(vi.fn()));

    expect(mocks.preview).toHaveBeenLastCalledWith({}, SESSION_ID, {
      repository_id: REPOSITORY_ID,
      secret_bindings: [],
    });
    expect(mocks.updateRepository).toHaveBeenLastCalledWith(
      REPOSITORY_ID,
      expect.objectContaining({ secret_bindings: [] }),
    );
    expect(onSaved).toHaveBeenCalledTimes(1);
  });

  it("uses the edited binding draft instead of an obsolete removal retry", async () => {
    const { result, onSaved } = renderEditor();
    mocks.preview.mockRejectedValueOnce(new Error("unavailable"));

    await act(async () => result.current.remove());
    act(() => result.current.edit({ key: "NEXT_TOKEN" }));
    await act(async () => result.current.retryPreview(vi.fn()));

    const expectedBindings = [{ key: "NEXT_TOKEN", secret_id: ORIGINAL_SECRET_ID }];
    expect(mocks.preview).toHaveBeenLastCalledWith({}, SESSION_ID, {
      repository_id: REPOSITORY_ID,
      secret_bindings: expectedBindings,
    });
    expect(mocks.updateRepository).toHaveBeenLastCalledWith(
      REPOSITORY_ID,
      expect.objectContaining({ secret_bindings: expectedBindings }),
    );
    expect(onSaved).toHaveBeenCalledTimes(1);
  });
});

describe("useBindingEditor conflict review", () => {
  it("requires a fresh review when the preview reports conflicts", async () => {
    const { result, onSaved } = renderEditor();
    mocks.preview.mockResolvedValue({
      conflicts: [{ key: ORIGINAL_KEY, origins: [{ kind: "repository", name: "api" }] }],
      sources: [
        {
          key: ORIGINAL_KEY,
          origin: { kind: "repository", name: "api" },
          disposition: "conflicting",
        },
      ],
    });
    act(() => result.current.edit({ secretId: "secret-next" }));

    await act(async () => result.current.save());
    expect(result.current.conflict).toEqual([{ kind: "repository", name: "api" }]);
    expect(result.current.saveReviewed).toBe(true);
    expect(mocks.updateRepository).not.toHaveBeenCalled();

    await act(async () => result.current.save());

    expect(mocks.preview).toHaveBeenCalledTimes(2);
    expect(mocks.updateRepository).toHaveBeenCalledTimes(1);
    expect(onSaved).toHaveBeenCalledTimes(1);
  });
});

describe("useBindingEditor secret creation", () => {
  it("uses a preview-only reference before binding the created secret ID", async () => {
    const { result, onSaved } = renderEditor({
      target: { ...target, bindings: [], binding: undefined },
      canCreateSecret: true,
    });
    const createSecret = vi.fn();
    act(() => result.current.edit({ key: NEW_KEY }));

    await act(async () => result.current.createSecret(createSecret));

    expect(createSecret).toHaveBeenCalledWith({ key: NEW_KEY, secretId: "" });
    expect(mocks.preview).toHaveBeenLastCalledWith({}, SESSION_ID, {
      repository_id: REPOSITORY_ID,
      secret_bindings: [
        { key: ORIGINAL_KEY, secret_id: ORIGINAL_SECRET_ID },
        { key: NEW_KEY, secret_id: PREVIEW_SECRET_ID },
      ],
    });
    expect(mocks.updateRepository).not.toHaveBeenCalled();

    act(() => result.current.edit({ secretId: CREATED_SECRET_ID }));
    await act(async () => result.current.save());

    const createdBindings = [
      { key: ORIGINAL_KEY, secret_id: ORIGINAL_SECRET_ID },
      { key: NEW_KEY, secret_id: CREATED_SECRET_ID },
    ];
    expect(mocks.preview).toHaveBeenLastCalledWith({}, SESSION_ID, {
      repository_id: REPOSITORY_ID,
      secret_bindings: createdBindings,
    });
    expect(mocks.updateRepository).toHaveBeenCalledWith(
      REPOSITORY_ID,
      expect.objectContaining({ secret_bindings: createdBindings }),
    );
    expect(onSaved).toHaveBeenCalledTimes(1);
  });

  it("keeps a created secret selected for retry after a confirmed binding failure", async () => {
    const { result, onSaved } = renderEditor({
      target: { ...target, bindings: [], binding: undefined },
      initialDraft: {
        key: NEW_KEY,
        secretId: CREATED_SECRET_ID,
        createdSecretId: CREATED_SECRET_ID,
      },
    });
    mocks.updateRepository
      .mockRejectedValueOnce(new Error("offline"))
      .mockImplementationOnce(async (_id, update) => repository(update.secret_bindings));

    await act(async () => result.current.save());

    expect(result.current.partialFailure).toBe(true);
    expect(result.current.createdSecretPending).toBe(true);
    expect(result.current.secretId).toBe(CREATED_SECRET_ID);
    expect(result.current.error).toContain("secret was created");
    expect(onSaved).not.toHaveBeenCalled();

    await act(async () => result.current.save());

    expect(mocks.updateRepository).toHaveBeenCalledTimes(2);
    expect(onSaved).toHaveBeenCalledTimes(1);
  });
});
