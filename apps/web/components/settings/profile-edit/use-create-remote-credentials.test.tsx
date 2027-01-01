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
import { RemoteCredentialsCard } from "./remote-credentials-card";
import {
  remoteCredentialsCardProps,
  useCreateRemoteCredentials,
} from "./use-create-remote-credentials";
import { fetchLocalGitIdentity, listRemoteCredentials } from "@/lib/api/domains/settings-api";
import { listAgentConfigBundles } from "@/lib/api/domains/agent-config-api";

vi.mock("@/lib/api/domains/settings-api", () => ({
  fetchLocalGitIdentity: vi.fn(),
  listRemoteCredentials: vi.fn(),
}));
vi.mock("@/lib/api/domains/agent-config-api", () => ({
  listAgentConfigBundles: vi.fn(),
}));

const DIRTY_ATTRIBUTE = "data-settings-dirty";

beforeEach(() => {
  vi.mocked(listRemoteCredentials).mockResolvedValue({ auth_specs: [] });
  vi.mocked(listAgentConfigBundles).mockResolvedValue({ bundles: [] });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function CreateHarness() {
  const draft = useCreateRemoteCredentials("ssh");
  return (
    <>
      <button type="button" onClick={draft.reset}>
        Reset
      </button>
      <RemoteCredentialsCard {...remoteCredentialsCardProps("ssh", draft)} secrets={[]} />
    </>
  );
}

describe("create remote credentials draft", () => {
  it("preserves identity edits made before a delayed controller lookup resolves", async () => {
    let resolveIdentity: (value: {
      user_name: string;
      user_email: string;
      detected: boolean;
    }) => void = () => {};
    vi.mocked(fetchLocalGitIdentity).mockReturnValue(
      new Promise((resolve) => {
        resolveIdentity = resolve;
      }),
    );
    const view = renderHook(() => useCreateRemoteCredentials("ssh"));

    act(() => view.result.current.setGitUserName("Custom User"));
    act(() => view.result.current.setGitUserEmail("custom@example.com"));
    await act(async () => {
      resolveIdentity({
        user_name: "Detected User",
        user_email: "detected@example.com",
        detected: true,
      });
    });

    expect(view.result.current.gitUserName).toBe("Custom User");
    expect(view.result.current.gitUserEmail).toBe("custom@example.com");
    expect(view.result.current.gitIdentityMode).toBe("override");
  });

  it("uses a detected Git identity as the clean create baseline", async () => {
    vi.mocked(fetchLocalGitIdentity).mockResolvedValue({
      user_name: "Detected User",
      user_email: "detected@example.com",
      detected: true,
    });
    render(<CreateHarness />);
    await waitFor(() => expect(screen.getByText("Auto-detect")).toBeTruthy());

    const card = () => screen.getByText("Remote Credentials").closest(`[${DIRTY_ATTRIBUTE}]`);
    expect(card()?.getAttribute(DIRTY_ATTRIBUTE)).toBe("false");

    fireEvent.click(screen.getByText("Reset"));
    await waitFor(() => expect(card()?.getAttribute(DIRTY_ATTRIBUTE)).toBe("false"));
  });

  it("uses the create default as the auth-mode baseline and Reset clears its dirty marker", async () => {
    vi.mocked(fetchLocalGitIdentity).mockResolvedValue({
      user_name: "",
      user_email: "",
      detected: false,
    });
    const { container } = render(<CreateHarness />);
    await screen.findByText("Authentication mode");

    const card = () => screen.getByText("Remote Credentials").closest(`[${DIRTY_ATTRIBUTE}]`);
    expect(card()?.getAttribute(DIRTY_ATTRIBUTE)).toBe("false");

    fireEvent.click(screen.getByText("Kandev managed"));
    await waitFor(() => expect(card()?.getAttribute(DIRTY_ATTRIBUTE)).toBe("true"));

    fireEvent.click(screen.getByText("Reset"));
    await waitFor(() => expect(card()?.getAttribute(DIRTY_ATTRIBUTE)).toBe("false"));
    expect(container.textContent).toContain("Authentication mode");
  });
});
