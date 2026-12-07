import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { LLMProxyRoute, LLMProxySecretHandle } from "@/lib/api/domains/llm-proxy-api";
import { LLMProxyHandlesGroup, useLLMProxyHandleUi } from "./llm-proxy-handles-group";

const mocks = vi.hoisted(() => ({
  auth: {
    mode: "enabled",
    authenticated: true,
    userId: "user-1",
    role: "admin",
  },
  scopes: ["workspace.read", "session.prompt", "secret.manage"] as string[],
  handles: [] as LLMProxySecretHandle[],
  handleState: {
    loaded: true,
    loading: false,
    error: null as string | null,
    creating: false,
    revokingId: null as string | null,
  },
  handlesOptions: null as { enabled: boolean } | null,
  routes: [] as LLMProxyRoute[],
  catalogState: {
    state: "ready",
    loading: false,
    loaded: true,
    error: null as string | null,
  },
  catalogOptions: null as { enabled: boolean } | null,
  create: vi.fn(),
  revoke: vi.fn(),
  refresh: vi.fn(),
  retry: vi.fn(),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      auth: {
        mode: mocks.auth.mode,
        authenticated: mocks.auth.authenticated,
        user: mocks.auth.userId ? { id: mocks.auth.userId, role: mocks.auth.role } : null,
      },
      workspaces: {
        items: [
          {
            id: "ws-1",
            name: "Workspace",
            owner_id: "owner-1",
            scopes: mocks.scopes,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          },
        ],
      },
    }),
}));

vi.mock("@/hooks/domains/settings/use-llm-proxy-handles", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@/hooks/domains/settings/use-llm-proxy-handles")>();
  return {
    ...actual,
    useLLMProxyHandles: (options: { enabled: boolean }) => {
      mocks.handlesOptions = options;
      return {
        ...mocks.handleState,
        handles: mocks.handles,
        create: mocks.create,
        revoke: mocks.revoke,
        refresh: mocks.refresh,
      };
    },
  };
});

vi.mock("@/hooks/domains/settings/use-llm-proxy-catalog", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@/hooks/domains/settings/use-llm-proxy-catalog")>();
  return {
    ...actual,
    useLLMProxyCatalog: (options: { enabled?: boolean }) => {
      mocks.catalogOptions = { enabled: options.enabled ?? true };
      return {
        ...mocks.catalogState,
        catalog: {
          routes: mocks.routes,
          adapters: [],
          limits: { max_agents: 16, max_routes_per_agent: 16, max_config_bytes: 8192 },
        },
        retry: mocks.retry,
      };
    },
  };
});

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: true }),
}));

const ROUTE_ID = "/anthropic";
const ADD_TEST_ID = "llm-proxy-handle-add";
const ALL_SCOPES = ["workspace.read", "session.prompt", "secret.manage"];
const PROMPT_SCOPES = ALL_SCOPES.slice(0, 2);
const VIEWER_SCOPES = ALL_SCOPES.slice(0, 1);

const HANDLE: LLMProxySecretHandle = {
  id: "handle-1",
  workspace_id: "ws-1",
  name: "Team key",
  route_id: ROUTE_ID,
  auth_kind: "x_api_key",
  created_at: "2026-12-06T00:00:00Z",
  updated_at: "2026-12-06T00:00:00Z",
};

const ROUTE: LLMProxyRoute = {
  route_id: ROUTE_ID,
  allowed_auth_kinds: ["x_api_key", "authorization_bearer"],
  default_auth_kind: "x_api_key",
};

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((resolveValue, rejectValue) => {
    resolve = resolveValue;
    reject = rejectValue;
  });
  return { promise, resolve, reject };
}

function setAdmin(role = "admin", scopes = ALL_SCOPES) {
  mocks.auth = { mode: "enabled", authenticated: true, userId: "user-1", role };
  mocks.scopes = scopes;
}

beforeEach(() => {
  setAdmin();
  mocks.handles = [];
  mocks.handleState = {
    loaded: true,
    loading: false,
    error: null,
    creating: false,
    revokingId: null,
  };
  mocks.handlesOptions = null;
  mocks.routes = [ROUTE];
  mocks.catalogState = { state: "ready", loading: false, loaded: true, error: null };
  mocks.catalogOptions = null;
  mocks.create.mockReset();
  mocks.create.mockResolvedValue(HANDLE);
  mocks.revoke.mockReset();
  mocks.revoke.mockResolvedValue(undefined);
  mocks.refresh.mockReset();
  mocks.retry.mockReset();
});

afterEach(cleanup);

function renderGroup() {
  return render(<LLMProxyHandlesGroup workspaceId="ws-1" />);
}

describe("LLMProxyHandlesGroup permissions", () => {
  it("shows the multi-user explanation and makes no requests when auth is disabled", () => {
    mocks.auth = { mode: "disabled", authenticated: true, userId: "", role: "" };
    renderGroup();

    expect(screen.getByText(/LLM proxy handles require multi-user authentication/)).toBeTruthy();
    expect(screen.queryByTestId(ADD_TEST_ID)).toBeNull();
    expect(mocks.handlesOptions?.enabled).toBe(false);
    expect(mocks.catalogOptions?.enabled).toBe(false);
  });

  it("shows the viewer explanation without rows or actions", () => {
    setAdmin("viewer", VIEWER_SCOPES);
    mocks.handles = [HANDLE];
    renderGroup();

    expect(screen.getByText(/workspace read and session prompt access/)).toBeTruthy();
    expect(screen.queryByTestId(`llm-proxy-handle-row-${HANDLE.id}`)).toBeNull();
    expect(screen.queryByTestId(ADD_TEST_ID)).toBeNull();
  });

  it("shows a read-only member list without add or revoke actions", () => {
    setAdmin("collaborator", PROMPT_SCOPES);
    mocks.handles = [HANDLE];
    renderGroup();

    expect(screen.getByTestId(`llm-proxy-handle-row-${HANDLE.id}`)).toBeTruthy();
    expect(screen.getByText("Team key")).toBeTruthy();
    expect(screen.getByText(ROUTE_ID)).toBeTruthy();
    expect(screen.getByText("API key")).toBeTruthy();
    expect(screen.queryByTestId(ADD_TEST_ID)).toBeNull();
    expect(screen.queryByTestId(`llm-proxy-handle-revoke-${HANDLE.id}`)).toBeNull();
    expect(mocks.catalogOptions?.enabled).toBe(false);
  });

  it("gives a live admin with secret.manage the add and revoke actions", () => {
    mocks.handles = [HANDLE];
    renderGroup();

    expect((screen.getByTestId(ADD_TEST_ID) as HTMLButtonElement).disabled).toBe(false);
    expect(screen.getByTestId(`llm-proxy-handle-revoke-${HANDLE.id}`)).toBeTruthy();
    expect(mocks.catalogOptions?.enabled).toBe(true);
  });
});

describe("LLMProxyHandlesGroup create form", () => {
  it("clears the value before submit and preserves the other fields on failure", async () => {
    const pending = deferred<LLMProxySecretHandle>();
    mocks.create.mockReturnValueOnce(pending.promise);
    renderGroup();

    fireEvent.click(screen.getByTestId(ADD_TEST_ID));
    const form = await screen.findByTestId("llm-proxy-handle-form");
    const name = screen.getByLabelText("Display name") as HTMLInputElement;
    const value = screen.getByLabelText("Secret value") as HTMLInputElement;
    fireEvent.change(name, { target: { value: "  Team key  " } });
    fireEvent.change(value, { target: { value: "  secret value  " } });

    fireEvent.click(screen.getByTestId("llm-proxy-handle-create"));

    expect(mocks.create).toHaveBeenCalledWith({
      name: "Team key",
      route_id: ROUTE_ID,
      auth_kind: "x_api_key",
      value: "  secret value  ",
    });
    expect(value.value).toBe("");
    expect(name.value).toBe("  Team key  ");

    await act(async () => {
      pending.reject(new Error("private server details"));
    });
    await screen.findByText(/Enter the secret value again to retry/);
    expect(name.value).toBe("  Team key  ");
    expect(value.value).toBe("");
    expect(form.textContent).not.toContain("private server details");
  });
});

type HandleUiOptions = Parameters<typeof useLLMProxyHandleUi>[0];

function handleUiState(): HandleUiOptions["handlesState"] {
  return {
    handles: [HANDLE],
    create: mocks.create,
    revoke: mocks.revoke,
    revokingId: null,
  } as unknown as HandleUiOptions["handlesState"];
}

function renderHandleUi(contextKey = "ws-1:user-1") {
  return renderHook(
    ({ key }: { key: string }) =>
      useLLMProxyHandleUi({
        handlesState: handleUiState(),
        canRead: true,
        canCreate: true,
        contextKey: key,
      }),
    { initialProps: { key: contextKey } },
  );
}

describe("useLLMProxyHandleUi context changes", () => {
  it("does not let an in-flight revoke block a revoke in the new context", async () => {
    const pending = deferred<void>();
    mocks.revoke.mockReturnValueOnce(pending.promise);
    const other = { ...HANDLE, id: "handle-2", name: "Other key" };
    const { result, rerender } = renderHandleUi();
    act(() => result.current.openRevoke(HANDLE, document.createElement("button")));

    let first: Promise<void> | undefined;
    act(() => {
      first = result.current.confirmRevoke();
    });
    await waitFor(() => expect(mocks.revoke).toHaveBeenCalledWith(HANDLE.id));

    rerender({ key: "ws-2:user-1" });
    act(() => result.current.openRevoke(other, document.createElement("button")));
    await act(async () => {
      await result.current.confirmRevoke();
    });

    expect(mocks.revoke).toHaveBeenCalledWith(other.id);
    expect(mocks.revoke).toHaveBeenCalledTimes(2);
    await act(async () => {
      pending.resolve();
      await first;
    });
  });

  it("does not close a form opened after the creating context changed", async () => {
    const pending = deferred<LLMProxySecretHandle>();
    mocks.create.mockReturnValueOnce(pending.promise);
    const { result, rerender } = renderHandleUi();

    let first: Promise<unknown> | undefined;
    act(() => {
      first = result.current.createHandle({
        name: "First key",
        route_id: ROUTE_ID,
        auth_kind: "x_api_key",
        value: "first-value",
      });
    });
    expect(result.current.formOpen).toBe(false);

    rerender({ key: "ws-2:user-1" });
    act(() => result.current.setFormOpen(true));
    await act(async () => {
      pending.resolve(HANDLE);
      await first;
    });

    expect(result.current.formOpen).toBe(true);
  });
});

describe("LLMProxyHandlesGroup revoke", () => {
  it("confirms once, names the handle, and revokes on confirmation", async () => {
    mocks.handles = [HANDLE];
    renderGroup();

    fireEvent.click(screen.getByTestId(`llm-proxy-handle-revoke-${HANDLE.id}`));
    const confirmation = await screen.findByTestId("llm-proxy-handle-revoke-confirmation");
    expect(confirmation.textContent).toContain("Team key");
    expect(confirmation.textContent).toContain("Future proxy requests");
    const confirm = screen.getByTestId("llm-proxy-handle-revoke-confirm");
    fireEvent.click(confirm);
    fireEvent.click(confirm);

    await waitFor(() => expect(mocks.revoke).toHaveBeenCalledTimes(1));
    expect(mocks.revoke).toHaveBeenCalledWith(HANDLE.id);
    await waitFor(() =>
      expect(screen.queryByTestId("llm-proxy-handle-revoke-confirmation")).toBeNull(),
    );
  });
});
