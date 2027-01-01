import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { LLMProxyCatalog, LLMProxyRoute } from "@/lib/api/domains/llm-proxy-api";
import { listRemoteCredentials } from "@/lib/api/domains/settings-api";
import { listAgentConfigBundles } from "@/lib/api/domains/agent-config-api";
import { LLMProxyAgentRow } from "./llm-proxy-agent-row";
import { LLMProxyEditorFields, type EditorFieldsProps } from "./llm-proxy-binding-editor-fields";
import { LLM_PROXY_MODE_A1_STATIC, type LLMProxyBindingDraft } from "./llm-proxy-binding-draft";
import { RemoteCredentialsCard } from "./remote-credentials-card";

vi.mock("@/lib/api/domains/settings-api", () => ({
  listRemoteCredentials: vi.fn(),
}));

vi.mock("@/lib/api/domains/agent-config-api", () => ({
  listAgentConfigBundles: vi.fn(),
}));

const OPENAI_ROUTE_ID = "/openai";
const OPENCODE_ANTHROPIC_ROUTE_ID = "/opencode/anthropic";
const OPENCODE_OPENAI_ROUTE_ID = "/opencode/openai";
const API_KEY_AUTH_KIND = "api_key";
const OPENAI_SECRET_ID = "sec-openai";

const TEST_CATALOG: LLMProxyCatalog = {
  adapters: [
    {
      agent_id: "codex-acp",
      display_name: "Codex",
      qualified: true,
      route_groups: [[OPENAI_ROUTE_ID]],
    },
    {
      agent_id: "opencode-acp",
      display_name: "OpenCode",
      qualified: true,
      route_groups: [[OPENCODE_ANTHROPIC_ROUTE_ID], [OPENCODE_OPENAI_ROUTE_ID]],
    },
  ],
  routes: [
    {
      route_id: OPENAI_ROUTE_ID,
      default_auth_kind: API_KEY_AUTH_KIND,
      allowed_auth_kinds: [API_KEY_AUTH_KIND],
    },
    {
      route_id: OPENCODE_ANTHROPIC_ROUTE_ID,
      default_auth_kind: API_KEY_AUTH_KIND,
      allowed_auth_kinds: [API_KEY_AUTH_KIND],
    },
    {
      route_id: OPENCODE_OPENAI_ROUTE_ID,
      default_auth_kind: API_KEY_AUTH_KIND,
      allowed_auth_kinds: [API_KEY_AUTH_KIND],
    },
  ],
  limits: {
    max_agents: 16,
    max_routes_per_agent: 8,
    max_config_bytes: 65536,
  },
};

const CODEX_BINDING: LLMProxyBindingDraft = {
  mode: LLM_PROXY_MODE_A1_STATIC,
  credentials: [
    {
      routeId: OPENAI_ROUTE_ID,
      authKind: API_KEY_AUTH_KIND,
      source: "secret",
      secretId: OPENAI_SECRET_ID,
      handleId: "",
      workspaceId: "",
    },
  ],
};

beforeEach(() => {
  vi.mocked(listAgentConfigBundles).mockResolvedValue({ bundles: [] });
  vi.mocked(listRemoteCredentials).mockResolvedValue({
    auth_specs: [
      {
        id: "codex-acp",
        display_name: "Codex",
        methods: [
          {
            method_id: "agent:codex-acp:env:OPENAI_API_KEY",
            type: "env",
            env_var: "OPENAI_API_KEY",
          },
        ],
      },
      {
        id: "gh_cli",
        display_name: "GitHub CLI",
        methods: [
          {
            method_id: "tool:gh_cli:env:GH_TOKEN",
            type: "env",
            env_var: "GH_TOKEN",
          },
        ],
      },
    ],
  });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("RemoteCredentialsCard LLM proxy status and non-proxy tools", () => {
  it("shows Configured in the agent header when only an LLM proxy binding is set", async () => {
    render(
      <RemoteCredentialsCard
        isRemote={true}
        executorType="ssh"
        authMode="managed"
        selectedIds={[]}
        onChange={() => {}}
        configBundleIds={[]}
        onConfigBundleChange={() => {}}
        agentEnvVars={{}}
        onAgentEnvVarChange={() => {}}
        secrets={[]}
        gitIdentityMode="override"
        onGitIdentityModeChange={() => {}}
        gitUserName=""
        gitUserEmail=""
        onGitUserNameChange={() => {}}
        onGitUserEmailChange={() => {}}
        localGitIdentity={{ userName: "", userEmail: "", detected: false }}
        llmProxy={{
          bindings: { "codex-acp": CODEX_BINDING },
          baselineBindings: { "codex-acp": CODEX_BINDING },
          catalog: TEST_CATALOG,
          catalogState: "ready",
          selectedIds: [],
          agentEnvVars: {},
          onChange: () => {},
          onRemove: () => {},
          onClearAll: () => {},
          onReplaceLegacySelections: () => {},
        }}
      />,
    );

    const codexTrigger = (await screen.findByText("Codex")).closest("button");
    expect(codexTrigger).toBeTruthy();
    expect(within(codexTrigger!).getByText("Configured")).toBeTruthy();
    expect(within(codexTrigger!).queryByText("Not Configured")).toBeNull();

    const ghTrigger = screen.getByText("GitHub CLI").closest("button");
    expect(ghTrigger).toBeTruthy();
    expect(within(ghTrigger!).getByText("Not Configured")).toBeTruthy();
    fireEvent.click(ghTrigger!);
    expect(screen.queryByTestId("llm-proxy-row-gh_cli")).toBeNull();
  });
});

describe("LLMProxyAgentRow non-proxy hiding and recovery", () => {
  it("omits the proxy card for tools absent from a ready catalog when unbound", () => {
    const { container } = render(
      <LLMProxyAgentRow
        agentId="gh_cli"
        catalog={TEST_CATALOG}
        catalogState="ready"
        authMode="managed"
        onConfigure={() => {}}
        onRemove={() => {}}
        onRetryCatalog={() => {}}
      />,
    );

    expect(container.firstChild).toBeNull();
  });

  it("keeps the proxy card visible for recovery when an unsupported tool has a saved binding", () => {
    render(
      <LLMProxyAgentRow
        agentId="gh_cli"
        binding={CODEX_BINDING}
        catalog={TEST_CATALOG}
        catalogState="ready"
        authMode="managed"
        onConfigure={() => {}}
        onRemove={() => {}}
        onRetryCatalog={() => {}}
      />,
    );

    expect(screen.getByTestId("llm-proxy-row-gh_cli")).toBeTruthy();
  });
});

function makeEditorProps(overrides: Partial<EditorFieldsProps> = {}): EditorFieldsProps {
  const routes = new Map<string, LLMProxyRoute>(
    TEST_CATALOG.routes.map((route) => [route.route_id, route]),
  );
  return {
    agentName: "Codex",
    adapterQualified: true,
    groups: [[OPENAI_ROUTE_ID]],
    routes,
    rows: [
      {
        groupIndex: 0,
        routeId: OPENAI_ROUTE_ID,
        authKind: API_KEY_AUTH_KIND,
        source: "secret",
        secretId: OPENAI_SECRET_ID,
        handleId: "",
        workspaceId: "",
      },
    ],
    mode: LLM_PROXY_MODE_A1_STATIC,
    source: "secret",
    workspaceId: "__global__",
    workspaces: [],
    authEnabled: false,
    secrets: [
      {
        id: OPENAI_SECRET_ID,
        name: "OpenAI key",
        has_value: true,
        created_at: "",
        updated_at: "",
      },
    ],
    secretsLoading: false,
    secretsError: false,
    handles: [],
    handlesLoading: false,
    handlesLoaded: true,
    handlesError: null,
    onRetryHandles: () => {},
    onModeChange: () => {},
    onSourceChange: () => {},
    onWorkspaceChange: () => {},
    onRouteChange: () => {},
    onAuthKindChange: () => {},
    onSecretChange: () => {},
    onHandleChange: () => {},
    onAddRoute: () => {},
    onRemoveRoute: () => {},
    error: null,
    ...overrides,
  };
}

describe("LLMProxyEditorFields route addition visibility", () => {
  it("hides Add route for a single-slot adapter once its route is present", () => {
    render(<LLMProxyEditorFields {...makeEditorProps()} />);

    expect(screen.queryByRole("button", { name: "Add route" })).toBeNull();
  });

  it("shows Add route for a multi-slot adapter", () => {
    render(
      <LLMProxyEditorFields
        {...makeEditorProps({
          agentName: "OpenCode",
          groups: [[OPENCODE_ANTHROPIC_ROUTE_ID], [OPENCODE_OPENAI_ROUTE_ID]],
          rows: [
            {
              groupIndex: 0,
              routeId: OPENCODE_ANTHROPIC_ROUTE_ID,
              authKind: API_KEY_AUTH_KIND,
              source: "secret",
              secretId: OPENAI_SECRET_ID,
              handleId: "",
              workspaceId: "",
            },
          ],
        })}
      />,
    );

    const addButton = screen.getByRole("button", { name: "Add route" }) as HTMLButtonElement;
    expect(addButton.disabled).toBe(false);
  });
});
