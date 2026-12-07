import { describe, expect, it } from "vitest";
import type { LLMProxyCatalog } from "@/lib/api/domains/llm-proxy-api";
import {
  LLM_PROXY_BINDINGS_CONFIG_KEY,
  createLLMProxyCredential,
  evaluateLLMProxyReferenceStatus,
  hasLegacySelectionsForAgent,
  llmProxyBindingChangedWhileOpen,
  llmProxyBindingsEqual,
  parseLLMProxyBindings,
  serializeLLMProxyBindings,
  validateLLMProxyBinding,
  validateLLMProxyProfileBindings,
  withoutLegacySelectionsForAgent,
  type LLMProxyBindingDraft,
} from "./llm-proxy-binding-draft";
import { initialEditorWorkspace } from "./llm-proxy-binding-editor-helpers";

const OPENAI = "/openai";
const ANTHROPIC = "/anthropic";
const BEARER = "authorization_bearer";
const X_API_KEY = "x_api_key";
const CODEX = "codex-acp";
const OMP = "omp-acp";
const SECRET_1 = "secret-1";
const GATEWAY = "/gateway/team";

const catalog: LLMProxyCatalog = {
  routes: [
    {
      route_id: OPENAI,
      allowed_auth_kinds: [BEARER],
      default_auth_kind: BEARER,
    },
    {
      route_id: ANTHROPIC,
      allowed_auth_kinds: [X_API_KEY, BEARER],
      default_auth_kind: X_API_KEY,
    },
    {
      route_id: GATEWAY,
      allowed_auth_kinds: [BEARER],
      default_auth_kind: BEARER,
    },
  ],
  adapters: [
    {
      agent_id: CODEX,
      display_name: "Codex",
      qualified: true,
      route_groups: [[OPENAI, GATEWAY]],
    },
    {
      agent_id: OMP,
      display_name: "OMP",
      qualified: true,
      route_groups: [[OPENAI, GATEWAY], [ANTHROPIC]],
    },
  ],
  limits: { max_agents: 16, max_routes_per_agent: 16, max_config_bytes: 8192 },
};

function secretCredential(overrides: Partial<LLMProxyBindingDraft["credentials"][number]> = {}) {
  return {
    routeId: OPENAI,
    authKind: BEARER,
    source: "secret" as const,
    secretId: SECRET_1,
    handleId: "",
    workspaceId: "",
    ...overrides,
  };
}

function binding(
  credentials = [secretCredential()],
  mode: LLMProxyBindingDraft["mode"] = "a1_static",
): LLMProxyBindingDraft {
  return { mode, credentials };
}

describe("parseLLMProxyBindings", () => {
  it("distinguishes an absent key, the explicit empty document, and a valid document", () => {
    expect(parseLLMProxyBindings({})).toMatchObject({ status: "absent", bindings: {} });
    expect(parseLLMProxyBindings({ [LLM_PROXY_BINDINGS_CONFIG_KEY]: "{}" })).toMatchObject({
      status: "empty",
      bindings: {},
    });

    const parsed = parseLLMProxyBindings({
      [LLM_PROXY_BINDINGS_CONFIG_KEY]: JSON.stringify({
        [CODEX]: {
          credentials: [
            {
              route_id: OPENAI,
              secret_id: SECRET_1,
            },
          ],
        },
      }),
    });
    expect(parsed.status).toBe("valid");
    expect(parsed.bindings[CODEX]).toEqual({
      mode: "a1_static",
      credentials: [secretCredential({ authKind: "" })],
    });
  });

  it("retains a malformed document instead of silently dropping it", () => {
    for (const raw of [
      "not json",
      '{"codex-acp":{"credentials":[]}}',
      '{"codex-acp":{"credentials":[{"route_id":"/openai"}]}}',
      '{"codex-acp":{"credentials":[{"route_id":"/openai","secret_id":"s","extra":true}]}}',
      '{"codex-acp":{"credentials":[{"route_id":"/openai","secret_id":"s"},{"route_id":"/openai","secret_id":"t"}]}}',
    ]) {
      const parsed = parseLLMProxyBindings({ [LLM_PROXY_BINDINGS_CONFIG_KEY]: raw });
      expect(parsed.status).toBe("invalid");
      expect(parsed.raw).toBe(raw);
    }
  });

  it("rejects mixed sources and a handle outside A2", () => {
    const handle = {
      route_id: OPENAI,
      auth_kind: BEARER,
      handle_id: "handle-1",
      workspace_id: "ws-1",
    };
    const mixed = JSON.stringify({
      [CODEX]: {
        mode: "a2",
        credentials: [handle, { route_id: ANTHROPIC, secret_id: "s" }],
      },
    });
    const handleA1 = JSON.stringify({
      [CODEX]: { mode: "a1_static", credentials: [handle] },
    });
    expect(parseLLMProxyBindings({ [LLM_PROXY_BINDINGS_CONFIG_KEY]: mixed }).status).toBe(
      "invalid",
    );
    expect(parseLLMProxyBindings({ [LLM_PROXY_BINDINGS_CONFIG_KEY]: handleA1 }).status).toBe(
      "invalid",
    );
  });
});

describe("serializeLLMProxyBindings", () => {
  it("round-trips an ordinary binding and omits empty optional fields", () => {
    const serialized = serializeLLMProxyBindings({
      [CODEX]: binding([secretCredential({ authKind: "" })]),
    });
    expect(serialized).toBe(
      '{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"secret-1"}]}}',
    );
  });

  it("keeps a workspace id for a personal workspace secret and a handle", () => {
    const serialized = serializeLLMProxyBindings({
      [OMP]: binding(
        [
          secretCredential({ workspaceId: "ws-1" }),
          {
            routeId: ANTHROPIC,
            authKind: X_API_KEY,
            source: "handle",
            secretId: "",
            handleId: "handle-1",
            workspaceId: "ws-1",
          },
        ],
        "a2",
      ),
    });
    expect(JSON.parse(serialized)).toEqual({
      [OMP]: {
        mode: "a2",
        credentials: [
          {
            route_id: OPENAI,
            auth_kind: BEARER,
            secret_id: SECRET_1,
            workspace_id: "ws-1",
          },
          {
            route_id: ANTHROPIC,
            auth_kind: X_API_KEY,
            handle_id: "handle-1",
            workspace_id: "ws-1",
          },
        ],
      },
    });
  });

  it("compares documents by canonical content", () => {
    const first = { [CODEX]: binding() };
    const reordered = {
      [CODEX]: {
        credentials: [{ ...secretCredential() }],
        mode: "a1_static" as const,
      },
    };
    expect(llmProxyBindingsEqual(first, reordered)).toBe(true);
    expect(
      llmProxyBindingsEqual(first, {
        [CODEX]: binding([secretCredential({ secretId: "secret-2" })]),
      }),
    ).toBe(false);
  });
});

describe("llmProxyBindingChangedWhileOpen", () => {
  it("detects an externally removed binding that was open in the editor", () => {
    expect(llmProxyBindingChangedWhileOpen(CODEX, undefined, binding())).toBe(true);
  });

  it("detects an externally added binding that was open without one", () => {
    expect(llmProxyBindingChangedWhileOpen(CODEX, binding(), undefined)).toBe(true);
  });

  it("ignores unchanged and never-opened agents", () => {
    expect(llmProxyBindingChangedWhileOpen(CODEX, binding(), binding())).toBe(false);
    expect(llmProxyBindingChangedWhileOpen(CODEX, undefined, undefined)).toBe(false);
  });

  it("detects an externally replaced binding", () => {
    expect(
      llmProxyBindingChangedWhileOpen(
        CODEX,
        binding([secretCredential({ secretId: "secret-2" })]),
        binding(),
      ),
    ).toBe(true);
  });
});

describe("validateLLMProxyBinding", () => {
  it("accepts a complete route with an allowed kind", () => {
    expect(validateLLMProxyBinding(OMP, binding(), catalog)).toBeNull();
    expect(
      validateLLMProxyBinding(
        OMP,
        binding([
          secretCredential(),
          secretCredential({
            routeId: ANTHROPIC,
            authKind: X_API_KEY,
            secretId: "secret-2",
          }),
        ]),
        catalog,
      ),
    ).toBeNull();
  });

  it("enforces the OpenAI slot guard", () => {
    expect(
      validateLLMProxyBinding(
        CODEX,
        binding([secretCredential(), secretCredential({ routeId: GATEWAY, secretId: "secret-2" })]),
        catalog,
      ),
    ).toBe("duplicate_slot");
  });

  it("rejects unqualified, unsupported, incomplete, and mixed selections", () => {
    expect(validateLLMProxyBinding("unknown", binding(), catalog)).toBe("unsupported_agent");
    expect(
      validateLLMProxyBinding(CODEX, binding([secretCredential({ routeId: ANTHROPIC })]), catalog),
    ).toBe("unsupported_route");
    expect(
      validateLLMProxyBinding(OMP, binding([secretCredential({ authKind: X_API_KEY })]), catalog),
    ).toBe("unsupported_auth_kind");
    expect(
      validateLLMProxyBinding(OMP, binding([secretCredential({ secretId: "" })]), catalog),
    ).toBe("secret_required");
    expect(
      validateLLMProxyBinding(
        OMP,
        binding(
          [
            secretCredential(),
            {
              routeId: ANTHROPIC,
              authKind: X_API_KEY,
              source: "handle",
              secretId: "",
              handleId: "handle-1",
              workspaceId: "ws-1",
            },
          ],
          "a2",
        ),
        catalog,
      ),
    ).toBe("mixed_sources");
    expect(
      validateLLMProxyBinding(
        OMP,
        binding([
          {
            routeId: OPENAI,
            authKind: BEARER,
            source: "handle",
            secretId: "",
            handleId: "handle-1",
            workspaceId: "ws-1",
          },
        ]),
        catalog,
      ),
    ).toBe("handle_requires_a2");
  });
});

describe("validateLLMProxyBinding limits", () => {
  it("rejects more routes than the catalog allows", () => {
    const credentials = [
      secretCredential(),
      secretCredential({
        routeId: ANTHROPIC,
        authKind: X_API_KEY,
        secretId: "secret-2",
      }),
    ];
    expect(
      validateLLMProxyBinding(OMP, binding(credentials), {
        ...catalog,
        limits: { ...catalog.limits, max_routes_per_agent: 1 },
      }),
    ).toBe("too_many_routes");
  });
});

describe("legacy credential conflicts", () => {
  it("matches the trimmed agent method boundary used by the backend", () => {
    expect(hasLegacySelectionsForAgent(CODEX, [" agent:codex-acp:files:0 "], {})).toBe(true);
    expect(
      hasLegacySelectionsForAgent(CODEX, [], { "agent:codex-acp:env:OPENAI_API_KEY": SECRET_1 }),
    ).toBe(true);
    expect(
      hasLegacySelectionsForAgent(CODEX, ["agent:other:files:0"], {
        gh_cli_env: "agent:codex-acp:env:OPENAI_API_KEY",
      }),
    ).toBe(false);
  });

  it("removes only the target agent's legacy selections", () => {
    expect(
      withoutLegacySelectionsForAgent(
        CODEX,
        ["agent:codex-acp:files:0", "agent:claude-acp:files:0"],
        {
          "agent:codex-acp:env:OPENAI_API_KEY": SECRET_1,
          "agent:claude-acp:env:ANTHROPIC_API_KEY": "secret-2",
        },
      ),
    ).toEqual({
      selectedIds: ["agent:claude-acp:files:0"],
      agentEnvVars: { "agent:claude-acp:env:ANTHROPIC_API_KEY": "secret-2" },
    });
  });

  it("starts a new credential from the route default kind", () => {
    expect(createLLMProxyCredential(catalog.routes[1], "ws-1")).toEqual({
      routeId: ANTHROPIC,
      authKind: X_API_KEY,
      source: "secret",
      secretId: "",
      handleId: "",
      workspaceId: "ws-1",
    });
  });
});

describe("validateLLMProxyProfileBindings", () => {
  const bindingFor = (agentId: string, secretId = SECRET_1) => ({
    [agentId]: binding([secretCredential({ secretId })]),
  });

  it("blocks executor mode and exact legacy conflicts", () => {
    expect(
      validateLLMProxyProfileBindings({
        bindings: bindingFor(CODEX),
        authMode: "executor",
        selectedIds: [],
        agentEnvVars: {},
        catalog,
        isRemote: true,
      }),
    ).toBe("auth_mode_required");
    expect(
      validateLLMProxyProfileBindings({
        bindings: bindingFor(CODEX),
        authMode: "managed",
        selectedIds: [],
        agentEnvVars: { [`agent:${CODEX}:env:OPENAI_API_KEY`]: "" },
        catalog,
        isRemote: true,
      }),
    ).toBe("legacy_conflict");
  });

  it("blocks aggregate limits and unqualified adapters", () => {
    const many = Object.fromEntries(
      Array.from({ length: 17 }, (_, index) => [`agent-${index}`, binding()]),
    );
    expect(
      validateLLMProxyProfileBindings({
        bindings: many,
        authMode: "managed",
        selectedIds: [],
        agentEnvVars: {},
        catalog,
        isRemote: true,
      }),
    ).toBe("too_many_agents");

    const large = Object.fromEntries(
      Array.from({ length: 16 }, (_, index) => [
        `agent-${index}`,
        binding([secretCredential({ secretId: "x".repeat(400) })]),
      ]),
    );
    expect(
      validateLLMProxyProfileBindings({
        bindings: large,
        authMode: "managed",
        selectedIds: [],
        agentEnvVars: {},
        catalog: { ...catalog, limits: { ...catalog.limits, max_config_bytes: 1024 } },
        isRemote: true,
      }),
    ).toBe("too_large");

    const unqualified = {
      ...catalog,
      adapters: catalog.adapters.map((adapter) =>
        adapter.agent_id === CODEX ? { ...adapter, qualified: false } : adapter,
      ),
    };
    expect(
      validateLLMProxyProfileBindings({
        bindings: bindingFor(CODEX),
        authMode: "managed",
        selectedIds: [],
        agentEnvVars: {},
        catalog: unqualified,
        isRemote: true,
      }),
    ).toBe("unqualified_adapter");
  });

  it("blocks confirmed unavailable references", () => {
    expect(
      validateLLMProxyProfileBindings({
        bindings: bindingFor(CODEX),
        authMode: "managed",
        selectedIds: [],
        agentEnvVars: {},
        catalog,
        isRemote: true,
        referenceStatus: { [CODEX]: "unavailable" },
      }),
    ).toBe("reference_unavailable");
  });
});

describe("initialEditorWorkspace", () => {
  it("restores a saved Global reference instead of the active workspace", () => {
    expect(initialEditorWorkspace(binding(), "ws-active", [{ id: "ws-active" }])).toBe(
      "__global__",
    );
  });

  it("restores a saved workspace reference and defaults a new draft", () => {
    expect(
      initialEditorWorkspace(
        binding([secretCredential({ workspaceId: "ws-saved" })]),
        "ws-active",
        [{ id: "ws-active" }],
      ),
    ).toBe("ws-saved");
    expect(initialEditorWorkspace(undefined, "ws-active", [{ id: "ws-active" }])).toBe("ws-active");
  });
});

describe("validateLLMProxyProfileBindings unchanged baselines", () => {
  it("skips catalog checks only for an unchanged saved binding", () => {
    const saved = { [CODEX]: binding([secretCredential()]) };
    expect(
      validateLLMProxyProfileBindings({
        bindings: saved,
        baseline: saved,
        authMode: "managed",
        selectedIds: [],
        agentEnvVars: {},
        catalog: null,
        isRemote: true,
      }),
    ).toBeNull();
    expect(
      validateLLMProxyProfileBindings({
        bindings: saved,
        baseline: {},
        authMode: "managed",
        selectedIds: [],
        agentEnvVars: {},
        catalog: null,
        isRemote: true,
      }),
    ).toBe("unsupported_agent");
  });
});

describe("validateLLMProxyProfileBindings conflicts", () => {
  it("blocks an unresolved observed conflict", () => {
    expect(
      validateLLMProxyProfileBindings({
        bindings: { [CODEX]: binding([secretCredential()]) },
        authMode: "managed",
        selectedIds: [],
        agentEnvVars: {},
        catalog,
        isRemote: true,
        conflict: true,
      }),
    ).toBe("conflict");
    expect(
      validateLLMProxyProfileBindings({
        bindings: {},
        authMode: "managed",
        selectedIds: [],
        agentEnvVars: {},
        catalog,
        isRemote: true,
        conflict: true,
      }),
    ).toBe("conflict");
  });
});

describe("evaluateLLMProxyReferenceStatus", () => {
  const handleCredential = {
    route_id: OPENAI,
    auth_kind: BEARER,
    handle_id: "handle-1",
    workspace_id: "ws-1",
  };

  it("marks confirmed missing secrets and revoked handles unavailable", () => {
    const statuses = evaluateLLMProxyReferenceStatus(
      {
        [CODEX]: binding([secretCredential({ secretId: "missing" })]),
        [OMP]: {
          mode: "a2",
          credentials: [
            {
              routeId: OPENAI,
              authKind: BEARER,
              source: "handle",
              secretId: "",
              handleId: "handle-1",
              workspaceId: "ws-1",
            },
          ],
        },
      },
      {
        globalSecretIds: new Set([SECRET_1]),
        workspaceSecretIds: {},
        handlesByWorkspace: { "ws-1": [] },
      },
    );
    expect(statuses[CODEX]).toBe("unavailable");
    expect(statuses[OMP]).toBe("unavailable");
    expect(handleCredential.handle_id).toBe("handle-1");
  });

  it("recognizes current authorized references", () => {
    const statuses = evaluateLLMProxyReferenceStatus(
      { [CODEX]: binding() },
      {
        globalSecretIds: new Set([SECRET_1]),
        workspaceSecretIds: {},
        handlesByWorkspace: {},
      },
    );
    expect(statuses[CODEX]).toBe("available");
  });
});
