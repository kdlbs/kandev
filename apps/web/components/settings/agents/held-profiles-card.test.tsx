import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import type { Agent, AgentProfile } from "@/lib/types/http";
import { HeldProfilesCard, accountBlockHoldState, heldProfileEntries } from "./held-profiles-card";

const api = vi.hoisted(() => ({
  listAgents: vi.fn(),
  release: vi.fn(),
  fetchAuthState: vi.fn(),
}));
const canManageState = vi.hoisted(() => ({ value: true }));
const toast = vi.hoisted(() => vi.fn());

const HELD_PROFILE_ID = "profile-held" as AgentProfile["id"];
const CLEAR_PROFILE_ID = "profile-clear" as AgentProfile["id"];
const UNKNOWN_PROFILE_ID = "profile-unknown" as AgentProfile["id"];
const CONFIRM_RELEASE_LABEL = "Confirm release";

function profile(id: AgentProfile["id"], name: string, held?: boolean): AgentProfile {
  return {
    id,
    agentId: "agent-claude",
    agentDisplayName: "Claude",
    name,
    model: "sonnet",
    allowIndexing: false,
    autoApprove: false,
    cliFlags: [],
    cliPassthrough: false,
    ...(held === undefined ? {} : { accountBlockHeld: held }),
    createdAt: "",
    updatedAt: "",
  };
}

function makeAgents(held: boolean, includeUnknown = true): Agent[] {
  return [
    {
      id: "agent-claude",
      name: "claude-acp",
      supports_mcp: false,
      created_at: "",
      updated_at: "",
      profiles: [
        profile(HELD_PROFILE_ID, "Work account", held),
        profile(CLEAR_PROFILE_ID, "Clear account", false),
        ...(includeUnknown ? [profile(UNKNOWN_PROFILE_ID, "Unknown account", undefined)] : []),
      ],
    },
  ];
}

let currentAgents: Agent[] = makeAgents(true);
let profileVersion = 1;
const setSettingsAgents = vi.fn();
const setAuthState = vi.fn();
const applyAgentListSnapshot = vi.fn((snapshot: Agent[], expectedProfileVersion: number) => {
  if (expectedProfileVersion !== profileVersion) return false;
  currentAgents = snapshot;
  return true;
});
const storeState = {
  get settingsAgents() {
    return { items: currentAgents };
  },
  get agentProfiles() {
    return { version: profileVersion };
  },
  applyAgentListSnapshot,
  setSettingsAgents,
  setAuthState,
};
const storeApi = { getState: () => ({ ...storeState, ...storeState }) };

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof storeState) => unknown) => selector(storeState),
  useAppStoreApi: () => storeApi,
}));
vi.mock("@/hooks/domains/auth/use-org-config-manage", () => ({
  useCanManageOrgConfig: () => canManageState.value,
}));
vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast }) }));
vi.mock("@/lib/api", () => ({
  listAgents: (...args: unknown[]) => api.listAgents(...args),
  releaseAgentProfileAccountBlock: (...args: unknown[]) => api.release(...args),
}));
vi.mock("@/lib/api/domains/auth-api", () => ({
  fetchAuthState: (...args: unknown[]) => api.fetchAuthState(...args),
}));

beforeEach(() => {
  api.listAgents.mockReset();
  api.release.mockReset();
  api.fetchAuthState.mockReset();
  currentAgents = makeAgents(true);
  profileVersion = 1;
  canManageState.value = true;
  api.listAgents.mockImplementation(async () => ({ agents: currentAgents }));
  api.fetchAuthState.mockResolvedValue({ mode: "enabled", authenticated: true });
  toast.mockReset();
  applyAgentListSnapshot.mockClear();
  setSettingsAgents.mockClear();
  setAuthState.mockClear();
});

afterEach(cleanup);

// eslint-disable-next-line max-lines-per-function -- covers the card's complete state, race, failure and permission matrix together.
describe("HeldProfilesCard", () => {
  it("distinguishes held, clear and unknown profile states", () => {
    const agents = makeAgents(true);
    const entries = agents[0].profiles;
    expect(entries.map(accountBlockHoldState)).toEqual(["held", "clear", "unknown"]);
    expect(heldProfileEntries(agents).map((entry) => entry.profile.id)).toEqual([HELD_PROFILE_ID]);
  });

  it("cancels without a write and releases only the selected held profile", async () => {
    api.release.mockResolvedValue({ released: true });
    api.listAgents.mockImplementationOnce(async () => ({ agents: makeAgents(true) }));
    api.listAgents.mockImplementation(async () => ({ agents: makeAgents(false) }));
    render(<HeldProfilesCard />);
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(1));

    fireEvent.click(screen.getByTestId(`release-hold-${HELD_PROFILE_ID}`));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(api.release).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId(`release-hold-${HELD_PROFILE_ID}`));
    fireEvent.click(screen.getByRole("button", { name: CONFIRM_RELEASE_LABEL }));

    await waitFor(() => expect(api.release).toHaveBeenCalledWith(HELD_PROFILE_ID));
    expect(await screen.findByText("Released")).not.toBeNull();
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(2));
  });

  it("returns focus to the selected profile after cancelling its release", async () => {
    currentAgents = makeAgents(true);
    currentAgents[0].profiles[1] = profile(CLEAR_PROFILE_ID, "Second account", true);
    render(<HeldProfilesCard />);
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(1));
    const second = screen.getByTestId(`release-hold-${CLEAR_PROFILE_ID}`);
    fireEvent.click(second);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(document.activeElement).toBe(second));
  });

  it("reports an already-clear race separately from success", async () => {
    api.release.mockResolvedValue({ released: false });
    api.listAgents.mockImplementationOnce(async () => ({ agents: makeAgents(true) }));
    api.listAgents.mockImplementation(async () => ({ agents: makeAgents(false) }));
    render(<HeldProfilesCard />);
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(1));
    fireEvent.click(screen.getByTestId(`release-hold-${HELD_PROFILE_ID}`));
    fireEvent.click(screen.getByRole("button", { name: CONFIRM_RELEASE_LABEL }));
    expect(await screen.findByText("Already clear")).not.toBeNull();
  });

  it("shows recovery guidance on failure without claiming success", async () => {
    api.release.mockRejectedValue(new Error("disk unavailable"));
    render(<HeldProfilesCard />);
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(1));
    fireEvent.click(screen.getByTestId(`release-hold-${HELD_PROFILE_ID}`));
    fireEvent.click(screen.getByRole("button", { name: CONFIRM_RELEASE_LABEL }));
    expect(
      await screen.findByText("Failed to release hold. Check the profile status and retry."),
    ).not.toBeNull();
  });

  it("keeps unknown status distinct from clear after release refresh", async () => {
    api.release.mockResolvedValue({ released: true });
    api.listAgents.mockImplementationOnce(async () => ({ agents: makeAgents(true) }));
    api.listAgents.mockImplementation(async () => ({
      agents: [
        {
          ...makeAgents(false, false)[0],
          profiles: [profile(HELD_PROFILE_ID, "Work account", undefined)],
        },
      ],
    }));
    render(<HeldProfilesCard />);
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(1));
    fireEvent.click(screen.getByTestId(`release-hold-${HELD_PROFILE_ID}`));
    fireEvent.click(screen.getByRole("button", { name: CONFIRM_RELEASE_LABEL }));
    expect(await screen.findByText(/Could not confirm this profile hold state/)).not.toBeNull();
    expect(screen.queryByText("Released")).toBeNull();
  });
});

describe("HeldProfilesCard refresh and permissions", () => {
  it("removes the action for other viewers and denied callers", async () => {
    canManageState.value = false;
    render(<HeldProfilesCard />);
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(1));
    expect(screen.queryByTestId(`release-hold-${HELD_PROFILE_ID}`)).toBeNull();
    expect(screen.getByText(/settings configuration access/)).not.toBeNull();
  });

  it("captures membership version before reading and discards rejected snapshots", async () => {
    let resolveFirst: (value: { agents: Agent[] }) => void = () => {};
    const first = new Promise<{ agents: Agent[] }>((resolve) => {
      resolveFirst = resolve;
    });
    api.listAgents.mockImplementationOnce(() => first);
    api.listAgents.mockImplementation(async () => ({ agents: makeAgents(false) }));
    render(<HeldProfilesCard />);
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(1));

    profileVersion = 2; // a WS edit/deletion advanced membership while the read was pending
    resolveFirst({ agents: makeAgents(true) });
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(2));
    expect(applyAgentListSnapshot).toHaveBeenNthCalledWith(1, expect.any(Array), 1);
    expect(setSettingsAgents).not.toHaveBeenCalled();
  });

  it("does not resurrect a deleted agent from a delayed read", async () => {
    let resolveFirst: (value: { agents: Agent[] }) => void = () => {};
    const first = new Promise<{ agents: Agent[] }>((resolve) => {
      resolveFirst = resolve;
    });
    api.listAgents.mockImplementationOnce(() => first);
    api.listAgents.mockImplementation(async () => ({ agents: [] }));
    render(<HeldProfilesCard />);
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(1));

    currentAgents = [];
    profileVersion = 2;
    resolveFirst({ agents: makeAgents(true) });
    await waitFor(() => expect(setSettingsAgents).not.toHaveBeenCalled());
    await waitFor(() => expect(currentAgents).toEqual([]));
  });

  it("renders an explicit load error with retry instead of swallowing failures", async () => {
    currentAgents = [];
    api.listAgents.mockRejectedValueOnce(new Error("offline"));
    api.listAgents.mockResolvedValueOnce({ agents: makeAgents(true) });
    render(<HeldProfilesCard />);
    expect(await screen.findByRole("alert")).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(2));
    expect(screen.queryByText(/Could not load held profiles/)).toBeNull();
  });

  it("refreshes effective permissions when release returns 403", async () => {
    api.release.mockRejectedValue(new ApiError("forbidden", 403, {}));
    render(<HeldProfilesCard />);
    await waitFor(() => expect(api.listAgents).toHaveBeenCalledTimes(1));
    fireEvent.click(screen.getByTestId(`release-hold-${HELD_PROFILE_ID}`));
    fireEvent.click(screen.getByRole("button", { name: CONFIRM_RELEASE_LABEL }));
    await waitFor(() => expect(api.fetchAuthState).toHaveBeenCalledWith({ cache: "no-store" }));
    expect(setAuthState).toHaveBeenCalled();
  });
});
