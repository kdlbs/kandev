import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";

import type { Agent, AgentProfile } from "@/lib/types/http";

const mocks = vi.hoisted(() => ({
  deleteAgentProfileAction: vi.fn(),
  duplicateAgentProfileAction: vi.fn(),
  toast: vi.fn(),
  routerPush: vi.fn(),
  responsive: { isFullDesktop: false, isFinePointer: false },
}));

function profile(id: string, name: string): AgentProfile {
  return { id, name, agentDisplayName: "Claude Code" } as AgentProfile;
}

const ALPHA_PROFILE_NAME = "Alpha";
const PROFILE_ROW_TEST_ID = "agent-profile-row";
const PROFILE_ROW_SELECTOR = `[data-testid="${PROFILE_ROW_TEST_ID}"]`;
const PROFILE_ACTIONS_MENU_SELECTOR = '[data-testid="profile-actions-menu-p-1"]';
const DELETE_ACTION_SELECTOR = '[data-testid="delete-profile-p-1"]';
const DUP_ACTION_SELECTOR = '[data-testid="duplicate-profile-p-1"]';

const AGENT = {
  id: "agent-1",
  name: "claude",
  profiles: [profile("p-1", ALPHA_PROFILE_NAME), profile("p-2", "Beta")],
} as unknown as Agent;

const EMPTY_AGENT = { ...AGENT, profiles: [] } as unknown as Agent;

// A minimal store: the component must read it at write time, so the test needs
// real read-after-write semantics rather than a frozen snapshot.
let storeState: {
  settingsAgents: { items: Agent[] };
  agentProfiles: { items: Array<{ id: string }> };
  features?: { codexAppServer: boolean };
  // The row's actions are gated on org.config.manage, which useIsAdmin reads
  // off the auth slice. Auth disabled is the default install and resolves to
  // an administrator, matching the backend's synthetic identity.
  auth: { mode: string | undefined; user: { role: string } | undefined };
};

function setSettingsAgents(items: Agent[]) {
  storeState.settingsAgents.items = items;
}
function setAgentProfiles(items: Array<{ id: string }>) {
  storeState.agentProfiles.items = items;
}

const selectors = {
  setSettingsAgents,
  setAgentProfiles,
};

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (s: unknown) => unknown) => selector({ ...storeState, ...selectors }),
  useAppStoreApi: () => ({
    getState: () => ({ ...storeState, bumpAgentProfilesVersion: vi.fn() }),
    setState: vi.fn(),
  }),
}));

vi.mock("@/app/actions/agents", () => ({
  deleteAgentProfileAction: mocks.deleteAgentProfileAction,
  duplicateAgentProfileAction: mocks.duplicateAgentProfileAction,
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: mocks.toast }),
}));

vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ push: mocks.routerPush }),
  usePathname: () => "/settings/agents",
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => mocks.responsive,
}));

vi.mock("@/components/routing/app-link", () => ({
  default: ({ children, ...props }: { children?: ReactNode }) => <a {...props}>{children}</a>,
}));

// Radix's dropdown does not open under jsdom clicks, so keep menu items inline
// and reachable while exercising the real local confirmation shell.
vi.mock("@kandev/ui/dropdown-menu", async () => {
  const { createContext, useContext } = await import("react");
  const CloseContext = createContext<((event: { preventDefault: () => void }) => void) | null>(
    null,
  );
  return {
    DropdownMenu: ({
      children,
      onOpenChange,
    }: {
      children?: ReactNode;
      onOpenChange?: (open: boolean) => void;
    }) => <div onClick={() => onOpenChange?.(false)}>{children}</div>,
    DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
    DropdownMenuContent: ({
      children,
      onCloseAutoFocus,
    }: {
      children?: ReactNode;
      onCloseAutoFocus?: (event: { preventDefault: () => void }) => void;
    }) => (
      <CloseContext.Provider
        value={(event) => {
          onCloseAutoFocus?.(event);
        }}
      >
        <div>{children}</div>
      </CloseContext.Provider>
    ),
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
    }) => {
      const close = useContext(CloseContext);
      return (
        <button
          type="button"
          disabled={disabled}
          data-testid={testId ?? "delete-item"}
          onClick={() => {
            onSelect?.();
            close?.({ preventDefault: () => {} });
          }}
        >
          {children}
        </button>
      );
    },
  };
});

import { AgentProfilesSubList, ProfileRow } from "./agent-profiles-section";

function renderWithTooltipProvider(ui: ReactNode) {
  return render(<TooltipProvider>{ui}</TooltipProvider>);
}

function renderRows() {
  return renderWithTooltipProvider(
    <>
      {AGENT.profiles.map((p) => (
        <ProfileRow key={p.id} agent={AGENT} profile={p} />
      ))}
    </>,
  );
}
describe("ProfileRow fallback summary", () => {
  const PROFILE_BADGES_SELECTOR = '[data-slot="badge"]';
  const MODEL_NAME = "start-model";
  beforeEach(() => {
    storeState = {
      settingsAgents: { items: [] },
      agentProfiles: { items: [] },
      auth: { mode: undefined, user: undefined },
    };
    mocks.responsive.isFullDesktop = false;
    mocks.responsive.isFinePointer = false;
  });
  afterEach(() => cleanup());

  function summaryText() {
    return screen.getByTestId("agent-profile-summary").textContent;
  }

  it("shows the opaque fallback as one quiet summary line with no pill badges", () => {
    const fallbackModel = "  provider/model:with spaces  ";
    const fallbackProfile = {
      ...profile("p-fallback", "Fallback"),
      model: MODEL_NAME,
      fallbackModel,
      autoFallback: false,
    } as AgentProfile;

    renderWithTooltipProvider(<ProfileRow agent={AGENT} profile={fallbackProfile} />);

    expect(summaryText()).toBe(`${MODEL_NAME}, fallback: ${fallbackModel}`);
    expect(
      screen.getByTestId(PROFILE_ROW_TEST_ID).querySelectorAll(PROFILE_BADGES_SELECTOR),
    ).toHaveLength(0);
  });
  it("shows the no-configured-fallback label", () => {
    const strictProfile = {
      ...profile("p-strict", "Strict"),
      model: MODEL_NAME,
      fallbackModel: "",
      autoFallback: false,
    } as AgentProfile;

    renderWithTooltipProvider(<ProfileRow agent={AGENT} profile={strictProfile} />);

    expect(summaryText()).toBe(`${MODEL_NAME}, fallback: none`);
  });
  it("shows exact when exact-model selection keeps a saved explicit fallback", () => {
    const exactProfile = {
      ...profile("p-exact", "Exact"),
      model: MODEL_NAME,
      fallbackModel: "saved-explicit-model",
      autoFallback: false,
      requireExactModel: true,
    } as AgentProfile;

    renderWithTooltipProvider(<ProfileRow agent={AGENT} profile={exactProfile} />);

    expect(summaryText()).toBe(`${MODEL_NAME}, fallback: exact`);
  });
  it("shows exact when exact-model selection keeps automatic fallback enabled", () => {
    const exactProfile = {
      ...profile("p-exact-auto", "Exact automatic"),
      model: MODEL_NAME,
      fallbackModel: "",
      autoFallback: true,
      requireExactModel: true,
    } as AgentProfile;

    renderWithTooltipProvider(<ProfileRow agent={AGENT} profile={exactProfile} />);

    expect(summaryText()).toBe(`${MODEL_NAME}, fallback: exact`);
  });
  it("shows next when automatic fallback takes precedence", () => {
    const automaticProfile = {
      ...profile("p-automatic", "Automatic"),
      model: MODEL_NAME,
      fallbackModel: "saved-explicit-model",
      autoFallback: true,
    } as AgentProfile;

    renderWithTooltipProvider(<ProfileRow agent={AGENT} profile={automaticProfile} />);

    expect(summaryText()).toBe(`${MODEL_NAME}, fallback: next`);
  });
});

async function confirmDeleteFor(name: string) {
  const row = screen.getByLabelText(name).closest(PROFILE_ROW_SELECTOR);
  if (!row) throw new Error(`no row for ${name}`);
  const profileId = AGENT.profiles.find((p) => p.name === name)?.id;
  if (!profileId) throw new Error(`no profile id for ${name}`);
  fireEvent.click(row.querySelector(`[data-testid="delete-profile-${profileId}"]`)!);
  fireEvent.click(await screen.findByTestId("agent-profile-delete-confirm"));
}

describe("ProfileRow deletion", () => {
  beforeEach(() => {
    mocks.responsive.isFullDesktop = false;
    mocks.responsive.isFinePointer = false;
    storeState = {
      settingsAgents: { items: [{ ...AGENT, profiles: [...AGENT.profiles] }] },
      agentProfiles: { items: [{ id: "p-1" }, { id: "p-2" }] },
      auth: { mode: undefined, user: undefined },
    };
    vi.clearAllMocks();
  });
  afterEach(() => cleanup());

  it("removes only the deleted selector option and preserves orphan options and source order", async () => {
    storeState.agentProfiles.items = [{ id: "p-2" }, { id: "office" }, { id: "p-1" }];
    mocks.deleteAgentProfileAction.mockResolvedValue({ status: "ok" });
    renderRows();
    await confirmDeleteFor("Alpha");
    await waitFor(() =>
      expect(storeState.agentProfiles.items.map((item) => item.id)).toEqual(["p-2", "office"]),
    );
  });

  it("keeps the flattened profile options in step with the agent list", async () => {
    mocks.deleteAgentProfileAction.mockResolvedValue({ status: "ok" });
    renderRows();

    confirmDeleteFor("Alpha");

    await waitFor(() => {
      expect(storeState.settingsAgents.items[0].profiles.map((p) => p.id)).toEqual(["p-2"]);
    });
    // Skipping this slice left the deleted profile selectable in every picker
    // until a reload, because its only refetch is a one-shot.
    expect(storeState.agentProfiles.items.map((p) => p.id)).toEqual(["p-2"]);
  });

  it("does not resurrect a profile when two deletions overlap", async () => {
    // Both rows capture their state before either write lands: the first
    // deletion resolves only after the second has been requested.
    const gate: Array<() => void> = [];
    mocks.deleteAgentProfileAction.mockImplementation(
      () => new Promise((resolve) => gate.push(() => resolve({ status: "ok" }))),
    );

    renderRows();
    await confirmDeleteFor("Alpha");
    await confirmDeleteFor("Beta");
    await waitFor(() => expect(gate).toHaveLength(2));

    gate[0]();
    await waitFor(() => {
      expect(storeState.settingsAgents.items[0].profiles.map((p) => p.id)).toEqual(["p-2"]);
    });
    gate[1]();

    await waitFor(() => {
      expect(storeState.settingsAgents.items[0].profiles).toEqual([]);
    });
    expect(storeState.agentProfiles.items).toEqual([]);
  });

  it("keeps simple confirmation inline on coarse pointers and lets cancel be a no-op", async () => {
    mocks.deleteAgentProfileAction.mockResolvedValue({ status: "ok" });
    renderRows();

    const row = screen.getByLabelText(ALPHA_PROFILE_NAME).closest(PROFILE_ROW_SELECTOR);
    if (!row) throw new Error(`no row for ${ALPHA_PROFILE_NAME}`);
    fireEvent.click(row.querySelector(DELETE_ACTION_SELECTOR)!);

    const inlineConfirmation = await screen.findByTestId(
      "agent-profile-delete-inline-confirmation",
    );
    expect(
      row.querySelector('[data-testid="agent-profile-delete-inline-confirmation"]'),
    ).not.toBeNull();
    expect(screen.queryByRole("alertdialog")).toBeNull();

    fireEvent.click(within(inlineConfirmation).getByRole("button", { name: "Cancel" }));

    expect(mocks.deleteAgentProfileAction).not.toHaveBeenCalled();
    expect(
      row.querySelector('[data-testid="agent-profile-delete-inline-confirmation"]'),
    ).toBeNull();
    await waitFor(() =>
      expect(document.activeElement).toBe(row.querySelector(PROFILE_ACTIONS_MENU_SELECTOR)),
    );
  });

  it("restores focus to the row action after deletion fails", async () => {
    mocks.deleteAgentProfileAction.mockResolvedValue({ status: "error", message: "Delete failed" });
    renderRows();

    const row = screen.getByLabelText(ALPHA_PROFILE_NAME).closest(PROFILE_ROW_SELECTOR);
    if (!row) throw new Error(`no row for ${ALPHA_PROFILE_NAME}`);
    if (!row.querySelector(PROFILE_ACTIONS_MENU_SELECTOR)) {
      throw new Error("no profile actions trigger");
    }
    fireEvent.click(row.querySelector(DELETE_ACTION_SELECTOR)!);
    fireEvent.click(await screen.findByTestId("agent-profile-delete-confirm"));

    await waitFor(() => expect(mocks.deleteAgentProfileAction).toHaveBeenCalledWith("p-1"));
    await waitFor(() =>
      expect(document.activeElement).toBe(row.querySelector(PROFILE_ACTIONS_MENU_SELECTOR)),
    );
  });
});

describe("ProfileRow duplicate", () => {
  beforeEach(() => {
    mocks.responsive.isFullDesktop = false;
    storeState = {
      settingsAgents: { items: [{ ...AGENT, profiles: [...AGENT.profiles] }] },
      agentProfiles: { items: [] },
      auth: { mode: undefined, user: undefined },
    };
  });
  afterEach(() => cleanup());

  it("calls the duplicate action with the profile id", async () => {
    mocks.duplicateAgentProfileAction.mockResolvedValue({
      id: "p-3",
      name: "Alpha Copy",
    } as unknown as AgentProfile);
    renderRows();

    const row = screen.getByLabelText(ALPHA_PROFILE_NAME).closest(PROFILE_ROW_SELECTOR);
    if (!row) throw new Error(`no row for ${ALPHA_PROFILE_NAME}`);
    fireEvent.click(row.querySelector(DUP_ACTION_SELECTOR)!);

    await waitFor(() => expect(mocks.duplicateAgentProfileAction).toHaveBeenCalledWith("p-1"));
  });

  it("keeps saved native Codex profiles while disabling duplicate when the feature is off", () => {
    const nativeAgent = { ...AGENT, name: "codex-app-server" } as Agent;
    storeState.features = { codexAppServer: false };
    renderWithTooltipProvider(<ProfileRow agent={nativeAgent} profile={nativeAgent.profiles[0]} />);

    expect((screen.getByTestId("duplicate-profile-p-1") as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByTestId("delete-profile-p-1") as HTMLButtonElement).disabled).toBe(false);
  });
});

describe("ProfileRow responsive actions", () => {
  beforeEach(() => {
    storeState = {
      settingsAgents: { items: [{ ...AGENT, profiles: [...AGENT.profiles] }] },
      agentProfiles: { items: [] },
      auth: { mode: undefined, user: undefined },
    };
    mocks.responsive.isFullDesktop = false;
    mocks.responsive.isFinePointer = false;
    vi.clearAllMocks();
  });
  afterEach(() => cleanup());

  it.each([true, false])(
    "keeps duplicate and delete in the profile actions menu when isFullDesktop=%s",
    (isFullDesktop) => {
      mocks.responsive.isFullDesktop = isFullDesktop;
      renderWithTooltipProvider(<ProfileRow agent={AGENT} profile={AGENT.profiles[0]} />);

      const row = screen.getByLabelText(ALPHA_PROFILE_NAME).closest(PROFILE_ROW_SELECTOR);
      if (!row) throw new Error(`no row for ${ALPHA_PROFILE_NAME}`);
      expect(row.querySelector(PROFILE_ACTIONS_MENU_SELECTOR)).not.toBeNull();
      expect(row.querySelector('[data-testid="profile-actions-inline-p-1"]')).toBeNull();
      expect(row.querySelector(DUP_ACTION_SELECTOR)).not.toBeNull();
      expect(row.querySelector(DELETE_ACTION_SELECTOR)).not.toBeNull();
    },
  );

  it("keeps the saved profile name and summary in one divided row", () => {
    renderWithTooltipProvider(<ProfileRow agent={AGENT} profile={AGENT.profiles[0]} />);

    const row = screen.getByLabelText(ALPHA_PROFILE_NAME).closest(PROFILE_ROW_SELECTOR);
    if (!row) throw new Error(`no row for ${ALPHA_PROFILE_NAME}`);
    expect(row.getAttribute("data-slot")).toBeNull();
    expect(row.querySelector('[data-slot="badge"]')).toBeNull();
    expect(row.querySelector('[data-testid="agent-profile-summary"]')).not.toBeNull();
  });

  it("wires menu duplicate and delete to the shared row behavior", async () => {
    mocks.duplicateAgentProfileAction.mockResolvedValue({
      id: "p-3",
      name: "Alpha Copy",
    } as unknown as AgentProfile);
    mocks.deleteAgentProfileAction.mockResolvedValue({ status: "ok" });
    renderWithTooltipProvider(<ProfileRow agent={AGENT} profile={AGENT.profiles[0]} />);

    const row = screen.getByLabelText(ALPHA_PROFILE_NAME).closest(PROFILE_ROW_SELECTOR);
    if (!row) throw new Error(`no row for ${ALPHA_PROFILE_NAME}`);
    fireEvent.click(row.querySelector(DUP_ACTION_SELECTOR)!);
    fireEvent.click(row.querySelector(DELETE_ACTION_SELECTOR)!);
    fireEvent.click(await screen.findByTestId("agent-profile-delete-confirm"));

    await waitFor(() => expect(mocks.duplicateAgentProfileAction).toHaveBeenCalledWith("p-1"));
    await waitFor(() => expect(mocks.deleteAgentProfileAction).toHaveBeenCalledWith("p-1"));
  });

  it("anchors simple confirmation to the row action on fine pointers", async () => {
    mocks.responsive.isFullDesktop = true;
    mocks.responsive.isFinePointer = true;
    renderWithTooltipProvider(<ProfileRow agent={AGENT} profile={AGENT.profiles[0]} />);

    const row = screen.getByLabelText(ALPHA_PROFILE_NAME).closest(PROFILE_ROW_SELECTOR);
    if (!row) throw new Error(`no row for ${ALPHA_PROFILE_NAME}`);
    fireEvent.click(row.querySelector(DELETE_ACTION_SELECTOR)!);

    expect(await screen.findByTestId("agent-profile-delete-confirm-popover")).toBeTruthy();
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });
});

describe("AgentProfilesSubList layout", () => {
  beforeEach(() => cleanup());
  afterEach(() => cleanup());

  it("renders profile rows without the count or create action", () => {
    renderWithTooltipProvider(
      <AgentProfilesSubList
        savedAgent={AGENT}
        agentName="claude"
        canManage={false}
        onReorder={() => {}}
      />,
    );

    expect(screen.queryByText("2 profiles", { exact: true })).toBeNull();
    expect(screen.getAllByTestId(PROFILE_ROW_TEST_ID)).toHaveLength(2);
    expect(screen.queryByTestId("new-profile-claude")).toBeNull();
  });

  it("renders the add action as the quiet last line after the profiles", () => {
    renderWithTooltipProvider(
      <AgentProfilesSubList
        savedAgent={AGENT}
        agentName="claude"
        canManage={false}
        onReorder={() => {}}
        addAction={<a data-testid="add-profile-line">New profile</a>}
      />,
    );

    const rows = screen.getAllByTestId(PROFILE_ROW_TEST_ID);
    const addLine = screen.getByTestId("add-profile-line");
    expect(rows).toHaveLength(2);
    expect(
      rows[1].compareDocumentPosition(addLine) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(screen.getByTestId("add-profile-line").closest("button")).toBeNull();
  });

  it("renders the add action when no profiles exist yet", () => {
    renderWithTooltipProvider(
      <AgentProfilesSubList
        savedAgent={EMPTY_AGENT}
        agentName="claude"
        canManage={false}
        onReorder={() => {}}
        addAction={<a data-testid="add-profile-line">Setup Profile</a>}
      />,
    );

    expect(screen.queryAllByTestId(PROFILE_ROW_TEST_ID)).toHaveLength(0);
    expect(screen.getByTestId("add-profile-line")).toBeTruthy();
  });

  it("omits the profile body when no agent record exists", () => {
    renderWithTooltipProvider(
      <AgentProfilesSubList
        savedAgent={undefined}
        agentName="claude"
        canManage={false}
        onReorder={() => {}}
      />,
    );

    expect(screen.queryByTestId("agent-profiles-claude")).toBeNull();
  });

  it("omits the profile body when the saved agent has no profiles", () => {
    renderWithTooltipProvider(
      <AgentProfilesSubList
        savedAgent={EMPTY_AGENT}
        agentName="claude"
        canManage={false}
        onReorder={() => {}}
      />,
    );

    expect(screen.queryByTestId("agent-profiles-claude")).toBeNull();
  });
});
