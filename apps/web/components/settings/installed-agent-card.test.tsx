import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { makeLocalStorageMock } from "@/hooks/local-storage-mock.test-helpers";
import type { Agent, AgentDiscovery, HostSetup, LoginCommand } from "@/lib/types/http";
import { InstalledAgentCard } from "./installed-agent-card";
import { AgentProfileAddLine } from "./installed-agent-card-actions";

const menuMock = vi.hoisted(() => ({
  onCloseAutoFocus: undefined as ((event: Event) => void) | undefined,
}));

const STORAGE_KEY = "kandev:agents:collapsedBlocks:v1";
const EXPAND_CLAUDE_LABEL = "Expand Claude Code profiles";
const THREE_PROFILES = "3 profiles";

const localStorageMock = makeLocalStorageMock();
vi.stubGlobal("localStorage", localStorageMock);
Object.defineProperty(window, "localStorage", { value: localStorageMock, configurable: true });

// Chrome around the collapse behavior: dialogs, runtime-update control, and
// identity chrome are all irrelevant to the body visibility + header count.
vi.mock("@kandev/ui/tooltip", () => ({
  Tooltip: ({ children }: { children?: import("react").ReactNode }) => <>{children}</>,
  TooltipTrigger: ({ children }: { children?: import("react").ReactNode }) => <>{children}</>,
  TooltipContent: () => null,
}));

vi.mock("@/components/agent-logo", () => ({
  AgentLogo: () => <span data-testid="agent-logo" />,
}));
vi.mock("@/components/settings/record-badges", () => ({
  NotInstalledBadge: () => null,
}));
vi.mock("@/components/settings/agent-login-dialog", () => ({
  AgentLoginDialog: () => null,
}));
vi.mock("@/components/settings/agent-runtime-update-control", () => ({
  AgentRuntimeUpdateControl: () => null,
}));
vi.mock("@/components/settings/host-shell-dialog", () => ({
  HostShellDialog: () => null,
}));
vi.mock("@/components/routing/app-link", () => ({
  default: ({ children, ...props }: { children?: ReactNode }) => <a {...props}>{children}</a>,
}));
vi.mock("@kandev/ui/dropdown-menu", () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DropdownMenuContent: ({
    children,
    onCloseAutoFocus,
  }: {
    children?: ReactNode;
    onCloseAutoFocus?: (event: Event) => void;
  }) => {
    menuMock.onCloseAutoFocus = onCloseAutoFocus;
    return <div>{children}</div>;
  },
  DropdownMenuItem: ({
    children,
    onSelect,
    disabled,
    "data-testid": testId,
  }: {
    children?: ReactNode;
    onSelect?: () => void;
    disabled?: boolean;
    "data-testid"?: string;
  }) => (
    <button
      type="button"
      disabled={disabled}
      data-testid={testId}
      onClick={() => {
        onSelect?.();
        menuMock.onCloseAutoFocus?.({ preventDefault: () => undefined } as Event);
      }}
    >
      {children}
    </button>
  ),
}));

const DISPLAY_NAME = "Claude Code";

function makeDiscovery(name: string): AgentDiscovery {
  return {
    name,
    supports_mcp: false,
    mcp_config_path: null,
    installation_paths: [],
    available: true,
    matched_path: null,
  };
}

function makeSavedAgent(name: string, profileCount: number): Agent {
  return {
    id: `agent-${name}`,
    name,
    supports_mcp: false,
    mcp_config_path: null,
    profiles: Array.from({ length: profileCount }, (_, i) => ({
      id: `p-${name}-${i}`,
      name: `Profile ${i + 1}`,
    })),
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  } as Agent;
}

function renderCard(profileCount: number) {
  const agent = makeDiscovery("claude");
  return render(
    <InstalledAgentCard
      agent={agent}
      savedAgent={makeSavedAgent("claude", profileCount)}
      displayName={DISPLAY_NAME}
    >
      <div data-testid="profiles-body">profiles</div>
    </InstalledAgentCard>,
  );
}

const toggle = () => screen.getByTestId("collapse-agent-claude");
const toggleAriaLabel = () => toggle().getAttribute("aria-label");
const toggleAriaExpanded = () => toggle().getAttribute("aria-expanded");
const body = () => screen.queryByTestId("profiles-body");
const headerCount = () => screen.queryByTestId("profile-count-claude");

/** Radix Presence unmounts closed content after the exit animation; in a DOM
 *  test environment either the element is detached or it carries `hidden`.
 *  Both mean the body is not visible to the user. */
function expectBodyNotVisible() {
  const el = body();
  expect(el === null || el.hidden).toBe(true);
}

describe("InstalledAgentCard collapse", () => {
  beforeEach(() => {
    localStorageMock.clear();
  });
  afterEach(() => {
    cleanup();
  });

  it("renders the profiles body expanded by default and stores nothing", () => {
    renderCard(3);
    expect(body()).not.toBeNull();
    expect(body()!.hidden).toBe(false);
    expect(window.localStorage.getItem(STORAGE_KEY)).toBeNull();
    expect(toggleAriaExpanded()).toBe("true");
    expect(toggleAriaLabel()).toBe("Collapse Claude Code profiles");
  });

  it("collapses the body, shows the count in the header, and persists", async () => {
    renderCard(3);
    fireEvent.click(toggle());

    await waitFor(() => expectBodyNotVisible());
    expect(headerCount()?.textContent).toContain(THREE_PROFILES);
    expect(window.localStorage.getItem(STORAGE_KEY)).toBe(JSON.stringify({ claude: true }));
    expect(toggleAriaExpanded()).toBe("false");
    expect(toggleAriaLabel()).toBe(EXPAND_CLAUDE_LABEL);
  });

  it("mounts collapsed when a collapsed entry is stored and shows the count", async () => {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ claude: true }));
    renderCard(3);

    await waitFor(() => expectBodyNotVisible());
    expect(headerCount()?.textContent).toContain(THREE_PROFILES);
    expect(toggleAriaExpanded()).toBe("false");
  });

  it("expanding restores the body and keeps the profile count visible", async () => {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ claude: true }));
    renderCard(3);

    await waitFor(() => expectBodyNotVisible());
    fireEvent.click(toggle());

    await waitFor(() => expect(body()?.hidden).toBe(false));
    expect(headerCount()?.textContent).toContain(THREE_PROFILES);
    expect(toggleAriaExpanded()).toBe("true");
  });

  it("keeps other agents' collapse entries from affecting this card", () => {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ codex: true }));
    renderCard(3);
    expect(body()).not.toBeNull();
    expect(body()!.hidden).toBe(false);
  });

  it("shows No profiles yet in the header for a collapsed zero-profile agent", async () => {
    renderCard(0);
    fireEvent.click(toggle());

    await waitFor(() => expectBodyNotVisible());
    expect(headerCount()?.textContent).toContain("No profiles yet");
  });

  it("places the count left of the collapse button while collapsed", async () => {
    renderCard(3);
    fireEvent.click(toggle());

    await waitFor(() => expectBodyNotVisible());
    const count = headerCount();
    expect(count).not.toBeNull();
    expect(
      count!.compareDocumentPosition(toggle()) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("applies the toggle in memory and never throws when persisting the collapse fails", () => {
    renderCard(3);
    const original = localStorageMock.setItem;
    localStorageMock.setItem = () => {
      throw new Error("quota exceeded");
    };
    try {
      expect(() => fireEvent.click(toggle())).not.toThrow();
      // The write failed, but the collapse still applies for the session.
      expectBodyNotVisible();
      expect(toggleAriaExpanded()).toBe("false");
      expect(window.localStorage.getItem(STORAGE_KEY)).toBeNull();
    } finally {
      localStorageMock.setItem = original;
    }
  });

  it("lets a collapsed card expand when persisting the change fails", async () => {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify({ claude: true }));
    renderCard(3);

    await waitFor(() => expectBodyNotVisible());
    const original = localStorageMock.setItem;
    localStorageMock.setItem = () => {
      throw new Error("quota exceeded");
    };
    try {
      expect(() => fireEvent.click(toggle())).not.toThrow();
      await waitFor(() => expect(body()?.hidden).toBe(false));
      expect(headerCount()?.textContent).toContain(THREE_PROFILES);
      expect(toggleAriaExpanded()).toBe("true");
    } finally {
      localStorageMock.setItem = original;
    }
  });
});

// @covers AC-AGENTS-RUNTIME-IDENTITY-001.3, AC-AGENTS-RUNTIME-IDENTITY-001.7
describe("InstalledAgentCard runtime details", () => {
  afterEach(() => {
    cleanup();
  });

  it("reveals the detected version from the agent row while profiles are collapsed", () => {
    render(
      <InstalledAgentCard
        agent={{ ...makeDiscovery("claude"), cli_version: "2.1.220" }}
        savedAgent={undefined}
        displayName={DISPLAY_NAME}
      >
        <div />
      </InstalledAgentCard>,
    );

    fireEvent.click(toggle());
    expect(screen.queryByTestId("cli-version-claude")).toBeNull();
    fireEvent.click(screen.getByTestId("agent-runtime-info-claude"));

    expect(screen.getByRole("dialog", { name: "Claude Code runtime details" })).toBeTruthy();
    expect(screen.getByTestId("cli-version-claude").textContent).toBe("2.1.220");
    expect(toggleAriaExpanded()).toBe("false");
  });

  it("shows an unknown-version reason when detection failed", () => {
    render(
      <InstalledAgentCard
        agent={{ ...makeDiscovery("claude"), cli_version_error: "command timed out after 5s" }}
        savedAgent={undefined}
        displayName={DISPLAY_NAME}
      >
        <div />
      </InstalledAgentCard>,
    );

    fireEvent.click(screen.getByTestId("agent-runtime-info-claude"));
    expect(screen.getByTestId("cli-version-claude").textContent).toBe(
      "Unknown version (command timed out after 5s)",
    );
  });

  it("renders no version line for an agent type without a host CLI", () => {
    render(
      <InstalledAgentCard
        agent={makeDiscovery("gemini")}
        savedAgent={undefined}
        displayName="Gemini"
      >
        <div />
      </InstalledAgentCard>,
    );

    fireEvent.click(screen.getByTestId("agent-runtime-info-gemini"));
    expect(screen.getByTestId("session-runtime-gemini").textContent).toContain("Unknown runtime");
    expect(screen.queryByTestId("cli-version-gemini")).toBeNull();
    expect(screen.queryByTestId("agent-diagnostics-gemini")).toBeNull();
  });
});

describe("AgentProfileAddLine setup links", () => {
  afterEach(() => {
    cleanup();
  });

  it("uses the base setup route when no agent record exists", () => {
    render(
      <AgentProfileAddLine
        agentName="mock-agent"
        configured={false}
        hasAgentRecord={false}
        agentHref="/settings/agents/mock-agent"
        disabled={false}
      />,
    );

    expect(screen.getByTestId("setup-profile-mock-agent").getAttribute("href")).toBe(
      "/settings/agents/mock-agent",
    );
  });

  it("uses create mode when a saved agent has no profiles", () => {
    render(
      <AgentProfileAddLine
        agentName="mock-agent"
        configured={false}
        hasAgentRecord
        agentHref="/settings/agents/mock-agent"
        disabled={false}
      />,
    );

    expect(screen.getByTestId("setup-profile-mock-agent").getAttribute("href")).toBe(
      "/settings/agents/mock-agent?mode=create",
    );
  });

  it("shows New profile in create mode once profiles exist", () => {
    render(
      <AgentProfileAddLine
        agentName="mock-agent"
        configured
        hasAgentRecord
        agentHref="/settings/agents/mock-agent"
        disabled={false}
      />,
    );

    expect(screen.getByTestId("new-profile-mock-agent").getAttribute("href")).toBe(
      "/settings/agents/mock-agent?mode=create",
    );
  });

  it("shows a disabled setup action when native Codex is feature-gated off", () => {
    render(
      <AgentProfileAddLine
        agentName="codex-app-server"
        configured={false}
        hasAgentRecord
        agentHref="/settings/agents/codex-app-server"
        disabled
      />,
    );

    expect(
      (screen.getByTestId("profile-unavailable-codex-app-server") as HTMLButtonElement).disabled,
    ).toBe(true);
    expect(screen.queryByTestId("setup-profile-codex-app-server")).toBeNull();
  });
});

describe("InstalledAgentCard host setup actions", () => {
  afterEach(() => {
    cleanup();
  });

  it("shows one Sign in button and no setup strip for an agent that needs sign-in", () => {
    const hostSetup: HostSetup = {
      state: "sign_in_required",
      reason_code: "not_signed_in",
      scope: "kandev_server",
      runtime_revision: "runtime-1",
    };
    render(
      <InstalledAgentCard
        agent={makeDiscovery("claude-acp")}
        savedAgent={undefined}
        displayName="Claude Code"
        hostSetup={hostSetup}
        loginCommand={{ cmd: ["claude"] } as LoginCommand}
        canManage
        onCheckHostSetup={vi.fn(async () => {})}
      >
        <div />
      </InstalledAgentCard>,
    );

    expect(screen.getByTestId("host-setup-sign-in-claude-acp").textContent).toBe("Sign in");
    expect(screen.queryByTestId("host-setup-status-claude-acp")).toBeNull();
    expect(screen.queryByTestId("auth-icon-claude-acp")).toBeNull();
  });

  it("drops the MCP and Configured badges from the header", () => {
    render(
      <InstalledAgentCard
        agent={{ ...makeDiscovery("claude"), supports_mcp: true }}
        savedAgent={makeSavedAgent("claude", 2)}
        displayName={DISPLAY_NAME}
      >
        <div />
      </InstalledAgentCard>,
    );

    const header = screen.getByTestId("agent-card-header-claude");
    expect(header.textContent).not.toContain("MCP");
    expect(header.textContent).not.toContain("Configured");
    expect(screen.getByTestId("profile-count-claude").textContent).toBe("2 profiles");
  });

  it("names the unverified reason and offers no sign-in control for an unverified Claude", () => {
    const hostSetup: HostSetup = {
      state: "unverified",
      reason_code: "probe_pending",
      scope: "kandev_server",
      runtime_revision: "runtime-1",
      checked_at: "2026-11-01T00:00:00.000Z",
    };
    render(
      <InstalledAgentCard
        agent={makeDiscovery("claude-acp")}
        savedAgent={undefined}
        displayName="Claude Code"
        capabilityStatus="auth_required"
        hostSetup={hostSetup}
        loginCommand={{ cmd: ["claude"] } as LoginCommand}
        canManage={false}
        onCheckHostSetup={vi.fn(async () => {})}
      >
        <div />
      </InstalledAgentCard>,
    );

    expect(screen.queryByTestId("auth-icon-claude-acp")).toBeNull();
    expect(screen.queryByTestId("host-setup-status-claude-acp")).toBeNull();
    expect(screen.queryByTestId("host-setup-sign-in-claude-acp")).toBeNull();
    expect(screen.getByTestId("agent-readiness-reason").textContent).toBe(
      "Unable to verify sign-in",
    );
  });

  it.each([
    ["failed", null],
    ["checking", true],
  ] as const)("offers no second retry while a check is %s", (status, disabled) => {
    render(
      <InstalledAgentCard
        agent={makeDiscovery("claude-acp")}
        savedAgent={undefined}
        displayName="Claude Code"
        hostSetup={{ state: "sign_in_required" } as HostSetup}
        setupCheck={{ status }}
        canManage
        onCheckHostSetup={vi.fn(async () => {})}
      >
        <div />
      </InstalledAgentCard>,
    );

    const inline = screen.queryByTestId("agent-check-sign-in-claude-acp");
    expect(inline && (inline as HTMLButtonElement).disabled).toBe(disabled);
    expect(screen.queryAllByTestId("host-setup-check-claude-acp")).toHaveLength(
      status === "failed" ? 1 : 0,
    );
  });
});
