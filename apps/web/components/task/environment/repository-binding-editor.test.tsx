import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import type { Repository } from "@/lib/types/http";
import { RepositoryBindingEditor } from "./repository-binding-editor";
import type { BindingEditorTarget } from "./use-binding-editor";

const mocks = vi.hoisted(() => ({
  getRepository: vi.fn(),
  updateRepository: vi.fn(),
  preview: vi.fn(),
  getWebSocketClient: vi.fn(),
  listSecretOptions: vi.fn(),
}));

const SESSION_ID = "session-1";
const WORKSPACE_ID = "workspace-1";
const REPOSITORY_ID = "repository-1";
const NEW_KEY = "NEW_TOKEN";
const PREVIEW_SECRET_ID = "__task_environment_preview_secret__";
const ORIGINAL_KEY = "API_TOKEN";
const ORIGINAL_SECRET_ID = "secret-old";
const CREATE_SECRET_TEST_ID = "env-binding-create-secret";
const BINDING_KEY_TEST_ID = "env-binding-key";

vi.mock("@/app/actions/workspaces", () => ({
  getRepositoryAction: mocks.getRepository,
  updateRepositoryAction: mocks.updateRepository,
}));
vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: mocks.getWebSocketClient }));
vi.mock("@/lib/ws/task-environment", () => ({
  requestTaskEnvironmentPreview: mocks.preview,
}));
vi.mock("@/hooks/domains/settings/use-workspace-secret-options", () => ({
  useWorkspaceSecretOptions: mocks.listSecretOptions,
}));
vi.mock("./environment-editor-surface", () => ({ EditorSurface: "div" }));

const repository = {
  id: REPOSITORY_ID,
  updated_at: "v1",
  secret_bindings: [],
} as unknown as Repository;
const target: BindingEditorTarget = {
  repositoryId: repository.id,
  repositoryName: "api",
  bindings: [],
};

function renderBindingEditor(
  onCreateSecret: (draft: { key: string; secretId: string }) => void,
  options: { target?: BindingEditorTarget; canCreateSecret?: boolean } = {},
) {
  render(
    <StateProvider
      initialState={
        {
          taskSessions: {
            items: { [SESSION_ID]: { id: SESSION_ID, task_environment_id: "env-1" } },
          },
        } as never
      }
    >
      <RepositoryBindingEditor
        sessionId={SESSION_ID}
        workspaceId={WORKSPACE_ID}
        target={options.target ?? target}
        activeSessions={0}
        canCreateSecret={options.canCreateSecret ?? true}
        onCreateSecret={onCreateSecret}
        onClose={() => {}}
        onCloseAutoFocus={() => {}}
        onSaved={() => {}}
      />
    </StateProvider>,
  );
}

afterEach(cleanup);

beforeEach(() => {
  vi.clearAllMocks();
  mocks.getRepository.mockResolvedValue(repository);
  mocks.updateRepository.mockResolvedValue(repository);
  mocks.preview.mockResolvedValue({ conflicts: [], sources: [] });
  mocks.getWebSocketClient.mockReturnValue({});
  mocks.listSecretOptions.mockReturnValue({ items: [], loading: false, failed: false });
});

describe("RepositoryBindingEditor creation validation", () => {
  it("does not open secret creation when the binding key is empty", () => {
    const onCreateSecret = vi.fn();
    renderBindingEditor(onCreateSecret);

    fireEvent.click(screen.getByTestId(CREATE_SECRET_TEST_ID));

    expect(onCreateSecret).not.toHaveBeenCalled();
    expect(mocks.getRepository).not.toHaveBeenCalled();
  });

  it("opens secret creation only after a fresh binding preview succeeds", async () => {
    const sequence: string[] = [];
    mocks.preview.mockImplementation(async () => {
      sequence.push("preview");
      return { conflicts: [], sources: [] };
    });
    const onCreateSecret = vi.fn(() => sequence.push("open"));
    renderBindingEditor(onCreateSecret);
    fireEvent.change(screen.getByTestId(BINDING_KEY_TEST_ID), {
      target: { value: NEW_KEY },
    });

    fireEvent.click(screen.getByTestId(CREATE_SECRET_TEST_ID));

    await waitFor(() => expect(onCreateSecret).toHaveBeenCalledTimes(1));
    expect(sequence).toEqual(["preview", "open"]);
    expect(mocks.getRepository).toHaveBeenCalledWith(REPOSITORY_ID);
    expect(mocks.preview).toHaveBeenCalledWith({}, SESSION_ID, {
      repository_id: REPOSITORY_ID,
      secret_bindings: [{ key: NEW_KEY, secret_id: PREVIEW_SECRET_ID }],
    });
    expect(mocks.updateRepository).not.toHaveBeenCalled();
  });

  it("rejects invalid keys before reading or previewing the repository", () => {
    const onCreateSecret = vi.fn();
    renderBindingEditor(onCreateSecret);
    fireEvent.change(screen.getByTestId(BINDING_KEY_TEST_ID), {
      target: { value: "bad-key" },
    });

    fireEvent.click(screen.getByTestId(CREATE_SECRET_TEST_ID));

    expect(onCreateSecret).not.toHaveBeenCalled();
    expect(mocks.getRepository).not.toHaveBeenCalled();
    expect(mocks.preview).not.toHaveBeenCalled();
  });

  it("rejects a key occupied in the latest repository state", async () => {
    mocks.getRepository.mockResolvedValue({
      ...repository,
      secret_bindings: [{ key: NEW_KEY, secret_id: "secret-existing" }],
    });
    const onCreateSecret = vi.fn();
    renderBindingEditor(onCreateSecret);
    fireEvent.change(screen.getByTestId(BINDING_KEY_TEST_ID), {
      target: { value: NEW_KEY },
    });

    fireEvent.click(screen.getByTestId(CREATE_SECRET_TEST_ID));

    await waitFor(() => expect(mocks.getRepository).toHaveBeenCalledTimes(1));
    expect(onCreateSecret).not.toHaveBeenCalled();
    expect(mocks.preview).not.toHaveBeenCalled();
  });

  it("rejects a stale original binding before previewing", async () => {
    const originalBinding = { key: ORIGINAL_KEY, secret_id: ORIGINAL_SECRET_ID };
    const staleTarget = {
      ...target,
      bindings: [originalBinding],
      binding: originalBinding,
    };
    mocks.getRepository.mockResolvedValue({
      ...repository,
      secret_bindings: [{ key: ORIGINAL_KEY, secret_id: "secret-new" }],
    });
    const onCreateSecret = vi.fn();
    renderBindingEditor(onCreateSecret, { target: staleTarget });

    fireEvent.click(screen.getByTestId(CREATE_SECRET_TEST_ID));

    await waitFor(() => expect(mocks.getRepository).toHaveBeenCalledTimes(1));
    expect(onCreateSecret).not.toHaveBeenCalled();
    expect(mocks.preview).not.toHaveBeenCalled();
  });
});

describe("RepositoryBindingEditor creation review", () => {
  it("requires a repeated click to acknowledge a conflict before opening creation", async () => {
    mocks.preview.mockResolvedValue({
      conflicts: [{ key: NEW_KEY, origins: [{ kind: "repository", name: "api" }] }],
      sources: [
        {
          key: NEW_KEY,
          origin: { kind: "repository", name: "api" },
          disposition: "conflicting",
        },
      ],
    });
    const onCreateSecret = vi.fn();
    renderBindingEditor(onCreateSecret);
    fireEvent.change(screen.getByTestId(BINDING_KEY_TEST_ID), {
      target: { value: NEW_KEY },
    });

    fireEvent.click(screen.getByTestId(CREATE_SECRET_TEST_ID));
    await waitFor(() => expect(mocks.preview).toHaveBeenCalledTimes(1));
    expect(onCreateSecret).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId(CREATE_SECRET_TEST_ID));
    await waitFor(() => expect(onCreateSecret).toHaveBeenCalledTimes(1));
    expect(mocks.preview).toHaveBeenCalledTimes(2);
    expect(mocks.updateRepository).not.toHaveBeenCalled();
  });

  it("retries a failed creation preview without changing the operation", async () => {
    mocks.preview.mockRejectedValueOnce(new Error("unavailable"));
    const onCreateSecret = vi.fn();
    renderBindingEditor(onCreateSecret);
    fireEvent.change(screen.getByTestId(BINDING_KEY_TEST_ID), {
      target: { value: NEW_KEY },
    });

    fireEvent.click(screen.getByTestId(CREATE_SECRET_TEST_ID));
    const retry = await screen.findByTestId("env-binding-preview-retry");
    fireEvent.click(retry);

    await waitFor(() => expect(onCreateSecret).toHaveBeenCalledTimes(1));
    expect(mocks.preview).toHaveBeenCalledTimes(2);
    expect(mocks.updateRepository).not.toHaveBeenCalled();
  });

  it("blocks concurrent creation attempts while the fresh target is being checked", async () => {
    let resolveRepository!: (value: Repository) => void;
    mocks.getRepository.mockReturnValue(
      new Promise<Repository>((resolve) => {
        resolveRepository = resolve;
      }),
    );
    const onCreateSecret = vi.fn();
    renderBindingEditor(onCreateSecret);
    fireEvent.change(screen.getByTestId(BINDING_KEY_TEST_ID), {
      target: { value: NEW_KEY },
    });

    const createButton = screen.getByTestId(CREATE_SECRET_TEST_ID);
    fireEvent.click(createButton);
    fireEvent.click(createButton);
    expect((createButton as HTMLButtonElement).disabled).toBe(true);
    expect(mocks.getRepository).toHaveBeenCalledTimes(1);

    resolveRepository(repository);
    await waitFor(() => expect(onCreateSecret).toHaveBeenCalledTimes(1));
  });

  it("does not offer secret creation without permission", () => {
    renderBindingEditor(vi.fn(), { canCreateSecret: false });

    expect(screen.queryByTestId(CREATE_SECRET_TEST_ID)).toBeNull();
  });
});
