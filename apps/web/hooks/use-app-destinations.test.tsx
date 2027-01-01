import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, expectTypeOf, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  state: {
    workspaces: {
      activeId: "ws-1" as string | null,
      items: [{ id: "ws-1" }, { id: "ws-2" }] as Array<{ id: string; created_at?: string }>,
    },
    features: { office: false },
    userSettings: { startupPage: "task_overview" },
  },
  hideDisabled: vi.fn(() => false),
  githubStatus: vi.fn(() => ({
    status: {
      authenticated: true,
      username: "test",
      auth_method: "pat",
      token_configured: true,
      required_scopes: [],
    },
    loading: false,
  })),
  gitlabAvailable: vi.fn(() => false),
  jiraAuthed: vi.fn(() => false),
  linearAuthed: vi.fn(() => false),
}));

const enabled = vi.hoisted(() => ({
  github: vi.fn(() => ({ enabled: true, setEnabled: vi.fn(), loaded: true })),
  gitlab: vi.fn(() => ({ enabled: true, setEnabled: vi.fn(), loaded: true })),
  jira: vi.fn(() => ({ enabled: true, setEnabled: vi.fn(), loaded: true })),
  linear: vi.fn(() => ({ enabled: true, setEnabled: vi.fn(), loaded: true })),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof mocks.state) => unknown) => selector(mocks.state),
}));

vi.mock("@/hooks/domains/github/use-github-status", () => ({
  useGitHubStatus: mocks.githubStatus,
}));
vi.mock("@/hooks/domains/gitlab/use-task-mr", () => ({
  useGitLabAvailable: mocks.gitlabAvailable,
}));
vi.mock("@/hooks/domains/jira/use-jira-availability", () => ({
  useJiraAuthed: mocks.jiraAuthed,
}));
vi.mock("@/hooks/domains/linear/use-linear-availability", () => ({
  useLinearAuthed: mocks.linearAuthed,
}));
vi.mock("@/hooks/domains/github/use-github-enabled", () => ({
  useGitHubEnabled: enabled.github,
}));
vi.mock("@/hooks/domains/gitlab/use-gitlab-enabled", () => ({
  useGitLabEnabled: enabled.gitlab,
}));
vi.mock("@/hooks/domains/jira/use-jira-enabled", () => ({
  useJiraEnabled: enabled.jira,
}));
vi.mock("@/hooks/domains/linear/use-linear-enabled", () => ({
  useLinearEnabled: enabled.linear,
}));
vi.mock("@/hooks/domains/integrations/use-hide-disabled-integrations-in-nav", () => ({
  useHideDisabledIntegrationsInNav: () => ({
    hideDisabled: mocks.hideDisabled(),
    setHideDisabled: vi.fn(),
  }),
}));

vi.mock("@/lib/routing/client-router", () => ({
  usePathname: () => "/",
}));

import { pluginRegistry } from "@/lib/plugins/registry";
import { useAppDestinations, useStaticDestinations } from "./use-app-destinations";

const PLUGIN_ID = "nav-plugin";
const OTHER_PLUGIN_ID = "other-plugin";
const INTEGRATION_ID = "nav-integration";
const OTHER_INTEGRATION_ID = "other-integration";
const LINKED_ITEM_ID = `plugin:${PLUGIN_ID}:tracker`;

function registerIntegration(pluginId: string, id: string) {
  pluginRegistry.forPlugin(pluginId).registerIntegrationSettings({
    id,
    label: id,
    description: "Fixture integration",
    Component: () => null,
  });
}

function registerLinkedNavItem(
  overrides: {
    id?: string;
    integrationId?: string;
    section?: "main" | "integrations";
  } = {},
) {
  pluginRegistry.forPlugin(PLUGIN_ID).registerNavItem({
    id: overrides.id ?? "tracker",
    label: "Tracker",
    path: "/plugins/tracker",
    section: overrides.section ?? "integrations",
    ...(overrides.integrationId ? { integrationId: overrides.integrationId } : {}),
  });
}

function ids(destinations: { id: string }[]): string[] {
  return destinations.map((destination) => destination.id);
}

beforeEach(() => {
  mocks.state.workspaces.activeId = "ws-1";
  mocks.state.workspaces.items = [{ id: "ws-1" }, { id: "ws-2" }];
  mocks.state.userSettings.startupPage = "task_overview";
  mocks.hideDisabled.mockReturnValue(false);
  mocks.githubStatus.mockReturnValue({
    status: {
      authenticated: true,
      username: "test",
      auth_method: "pat",
      token_configured: true,
      required_scopes: [],
    },
    loading: false,
  });
  mocks.gitlabAvailable.mockReturnValue(false);
  mocks.jiraAuthed.mockReturnValue(false);
  mocks.linearAuthed.mockReturnValue(false);
});

afterEach(() => {
  act(() => {
    pluginRegistry.unregisterPlugin(PLUGIN_ID);
    pluginRegistry.unregisterPlugin(OTHER_PLUGIN_ID);
  });
  vi.clearAllMocks();
});

describe("useStaticDestinations", () => {
  it("updates Home when the saved startup choice changes", () => {
    const { result, rerender } = renderHook(() => useStaticDestinations("palette"));
    expect(result.current.find((destination) => destination.id === "home")?.href).toBe(
      "/?home=overview",
    );
    mocks.state.userSettings.startupPage = "threads";
    rerender();
    expect(result.current.find((destination) => destination.id === "home")?.href).toBe(
      "/threads?workspace=ws-1",
    );
  });
  beforeEach(() => vi.clearAllMocks());

  it("rejects availability-gated sections at compile time", () => {
    type StaticSection = NonNullable<Parameters<typeof useStaticDestinations>[1]>;

    expectTypeOf<"insights">().toExtend<StaticSection>();
    expectTypeOf<"integrations">().not.toExtend<StaticSection>();
  });

  it("requires an explicit section on every surface but the palette", () => {
    // Omitting the section resolves gated sections too, against an empty
    // availability map — harmless for the palette (its gated entry opts out),
    // but on any other surface it would silently drop every unconfigured
    // integration.
    expectTypeOf(useStaticDestinations).toBeCallableWith("palette");
    const offPalette = () => {
      // @ts-expect-error - a non-palette surface must name its sections
      useStaticDestinations("sidebar");
    };

    expect(offPalette).toBeTypeOf("function");
  });

  /**
   * The regression this guards: every per-integration auth probe runs its own
   * 90s `setInterval` per consumer, so a surface that renders no gated
   * destination must not subscribe to availability just to draw a static link.
   */
  it("does not subscribe to integration availability", () => {
    renderHook(() => useStaticDestinations("sidebar", "insights"));

    expect(mocks.githubStatus).not.toHaveBeenCalled();
    expect(mocks.jiraAuthed).not.toHaveBeenCalled();
    expect(mocks.linearAuthed).not.toHaveBeenCalled();
  });

  it("still resolves the ungated destinations it is asked for", () => {
    const { result } = renderHook(() => useStaticDestinations("sidebar", "insights"));

    expect(result.current.map((destination) => destination.id)).toEqual(["stats"]);
  });

  it("resolves the palette without availability, including the opted-out GitHub entry", () => {
    const { result } = renderHook(() => useStaticDestinations("palette"));

    expect(mocks.githubStatus).not.toHaveBeenCalled();
    expect(result.current.map((destination) => destination.palette?.id)).toContain("nav-github");
  });
});

describe("useAppDestinations", () => {
  describe("plugin integration links", () => {
    it("hides a linked integration in the disabled active workspace when hiding is enabled", () => {
      registerIntegration(PLUGIN_ID, INTEGRATION_ID);
      registerLinkedNavItem({ integrationId: INTEGRATION_ID });
      mocks.hideDisabled.mockReturnValue(true);

      const sidebar = renderHook(() => useAppDestinations("sidebar", "integrations"));
      const mobile = renderHook(() => useAppDestinations("mobileMenu", "integrations"));

      // No publication for ws-1 yet: the plugin has not reported state, so the
      // item stays eligible instead of disappearing during startup.
      expect(ids(sidebar.result.current)).toContain(LINKED_ITEM_ID);
      expect(ids(mobile.result.current)).toContain(LINKED_ITEM_ID);

      act(() => {
        pluginRegistry.setIntegrationEnabled(PLUGIN_ID, INTEGRATION_ID, "ws-1", true);
        pluginRegistry.setIntegrationEnabled(PLUGIN_ID, INTEGRATION_ID, "ws-2", false);
      });

      // The enabled active workspace keeps it on both surfaces.
      expect(ids(sidebar.result.current)).toContain(LINKED_ITEM_ID);
      expect(ids(mobile.result.current)).toContain(LINKED_ITEM_ID);

      mocks.state.workspaces.activeId = "ws-2";
      sidebar.rerender();
      mobile.rerender();

      expect(ids(sidebar.result.current)).not.toContain(LINKED_ITEM_ID);
      expect(ids(mobile.result.current)).not.toContain(LINKED_ITEM_ID);
    });

    it("keeps unlinked, unknown-linked, and foreign-linked items eligible", () => {
      registerIntegration(PLUGIN_ID, INTEGRATION_ID);
      registerIntegration(OTHER_PLUGIN_ID, OTHER_INTEGRATION_ID);
      registerLinkedNavItem({ id: "tracker", integrationId: INTEGRATION_ID });
      registerLinkedNavItem({ id: "unlinked" });
      registerLinkedNavItem({ id: "unknown", integrationId: "missing-integration" });
      registerLinkedNavItem({ id: "foreign", integrationId: OTHER_INTEGRATION_ID });
      registerLinkedNavItem({
        id: "main-linked",
        integrationId: INTEGRATION_ID,
        section: "main",
      });
      mocks.hideDisabled.mockReturnValue(true);

      act(() => {
        pluginRegistry.setIntegrationEnabled(PLUGIN_ID, INTEGRATION_ID, "ws-1", false);
      });

      const { result } = renderHook(() => useAppDestinations("sidebar", "integrations"));

      expect(ids(result.current)).toEqual([
        "github",
        `plugin:${PLUGIN_ID}:unlinked`,
        `plugin:${PLUGIN_ID}:unknown`,
        `plugin:${PLUGIN_ID}:foreign`,
      ]);
    });

    it("updates the link on preference and publication changes without remounting", () => {
      registerIntegration(PLUGIN_ID, INTEGRATION_ID);
      registerLinkedNavItem({ integrationId: INTEGRATION_ID });
      mocks.hideDisabled.mockReturnValue(true);

      act(() => {
        pluginRegistry.setIntegrationEnabled(PLUGIN_ID, INTEGRATION_ID, "ws-1", false);
      });

      const { result, rerender } = renderHook(() => useAppDestinations("sidebar", "integrations"));
      expect(ids(result.current)).not.toContain(LINKED_ITEM_ID);

      mocks.hideDisabled.mockReturnValue(false);
      rerender();
      expect(ids(result.current)).toContain(LINKED_ITEM_ID);

      mocks.hideDisabled.mockReturnValue(true);
      rerender();
      expect(ids(result.current)).not.toContain(LINKED_ITEM_ID);

      act(() => {
        pluginRegistry.setIntegrationEnabled(PLUGIN_ID, INTEGRATION_ID, "ws-1", true);
      });
      expect(ids(result.current)).toContain(LINKED_ITEM_ID);
    });

    it("does not scope publications to a stale active workspace", () => {
      registerIntegration(PLUGIN_ID, INTEGRATION_ID);
      registerLinkedNavItem({ integrationId: INTEGRATION_ID });
      mocks.hideDisabled.mockReturnValue(true);
      mocks.state.workspaces.items = [{ id: "ws-2" }];
      mocks.state.workspaces.activeId = "deleted-workspace";

      act(() => {
        pluginRegistry.setIntegrationEnabled(PLUGIN_ID, INTEGRATION_ID, "ws-2", false);
      });

      const { result } = renderHook(() => useAppDestinations("sidebar", "integrations"));

      expect(ids(result.current)).toContain(LINKED_ITEM_ID);
    });
  });

  it("only accepts availability-gated sections at compile time", () => {
    type GatedSection = Parameters<typeof useAppDestinations>[1];

    expectTypeOf<"integrations">().toExtend<GatedSection>();
    expectTypeOf<"insights">().not.toExtend<GatedSection>();
  });

  it("subscribes to availability so gated sections can be filtered", () => {
    const { result } = renderHook(() => useAppDestinations("sidebar", "integrations"));

    expect(mocks.githubStatus).toHaveBeenCalled();
    // Only GitHub is configured in the mocked availability map.
    expect(result.current.map((destination) => destination.id)).toEqual(["github"]);
  });
});
