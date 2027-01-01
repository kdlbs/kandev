import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { LoginCommand } from "@/lib/types/http";
import { AgentSignInAction, type AgentSignInActionProps } from "./agent-sign-in-action";

const mounts = vi.hoisted(() => ({ login: 0 }));

vi.mock("@/components/settings/agent-login-dialog", async () => {
  const { useEffect } = await import("react");
  return {
    AgentLoginDialog: ({ open }: { open: boolean }) => {
      useEffect(() => {
        mounts.login += 1;
      }, []);
      return open ? <div data-testid={LOGIN_DIALOG_TEST_ID} /> : null;
    },
  };
});
vi.mock("@/components/settings/host-shell-dialog", () => ({
  HostShellDialog: ({ open }: { open: boolean }) =>
    open ? <div data-testid="shell-dialog" /> : null,
}));
vi.mock("@/components/settings/codex-login-dialog", () => ({
  CodexLoginDialog: ({ revision }: { revision: string }) => (
    <div data-testid="codex-dialog">{revision}</div>
  ),
}));
vi.mock("@/components/settings/antigravity-login-dialog", () => ({
  AntigravityLoginDialog: () => null,
}));

const SIGN_IN_CLAUDE = "Sign in: Claude Code";
const LOGIN_DIALOG_TEST_ID = "login-dialog";
const LOGIN: LoginCommand = { cmd: ["claude", "login"] } as LoginCommand;

function baseProps(overrides: Partial<AgentSignInActionProps> = {}): AgentSignInActionProps {
  return {
    agentName: "claude-acp",
    displayName: "Claude Code",
    canManage: true,
    showSignIn: true,
    checking: false,
    checkFailed: false,
    loginCommand: LOGIN,
    onSignedIn: vi.fn(async () => {}),
    ...overrides,
  };
}

function signInButton() {
  return screen.queryByRole("button", { name: SIGN_IN_CLAUDE });
}

describe("AgentSignInAction", () => {
  afterEach(() => {
    cleanup();
    mounts.login = 0;
  });

  it("shows one Sign in button named for the agent", () => {
    render(<AgentSignInAction {...baseProps()} />);
    expect(signInButton()?.textContent).toBe("Sign in");
    expect(screen.getAllByRole("button")).toHaveLength(1);
  });

  it("opens the login command's surface from the button", () => {
    render(<AgentSignInAction {...baseProps()} />);
    expect(screen.queryByTestId(LOGIN_DIALOG_TEST_ID)).toBeNull();
    fireEvent.click(signInButton()!);
    expect(screen.getByTestId(LOGIN_DIALOG_TEST_ID)).toBeTruthy();
  });

  it("opens a host shell when the agent has no login command", () => {
    render(<AgentSignInAction {...baseProps({ loginCommand: undefined })} />);
    fireEvent.click(signInButton()!);
    expect(screen.getByTestId("shell-dialog")).toBeTruthy();
    expect(screen.queryByTestId(LOGIN_DIALOG_TEST_ID)).toBeNull();
  });

  it("opens the native Codex sign-in for a runtime revision", () => {
    render(
      <AgentSignInAction
        {...baseProps({ agentName: "codex-acp", displayName: "Codex", revision: "rev-1" })}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Sign in: Codex" }));
    expect(screen.getByTestId("codex-dialog").textContent).toBe("rev-1");
  });

  it("carries provider detail on the Sign in button's tooltip and description", async () => {
    const detail = "Agent authentication is required.";
    const { TooltipProvider } = await import("@kandev/ui/tooltip");
    render(
      <TooltipProvider>
        <AgentSignInAction {...baseProps({ description: detail })} />
      </TooltipProvider>,
    );
    const button = signInButton()!;
    const descriptionId = button.getAttribute("aria-describedby");
    expect(descriptionId).toBeTruthy();
    expect(document.getElementById(descriptionId!)?.textContent).toBe(detail);
    fireEvent.focus(button);
    const tooltip = await screen.findByRole("tooltip");
    expect(tooltip.textContent).toContain(detail);
  });

  it("tells a non-administrator to ask an administrator instead of offering Sign in", () => {
    render(<AgentSignInAction {...baseProps({ canManage: false })} />);
    expect(signInButton()).toBeNull();
    expect(screen.getByText("Ask an administrator to sign in")).toBeTruthy();
  });

  it("shows progress and no button while a check runs", () => {
    render(<AgentSignInAction {...baseProps({ showSignIn: false, checking: true })} />);
    expect(signInButton()).toBeNull();
    expect(screen.getByText("Checking sign-in…")).toBeTruthy();
  });

  it("offers Check again after a failed check and runs the check", () => {
    const onCheckSignIn = vi.fn(async () => {});
    render(
      <AgentSignInAction {...baseProps({ showSignIn: false, checkFailed: true, onCheckSignIn })} />,
    );
    expect(screen.getByText("Sign-in check failed")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Check sign-in again for Claude Code" }));
    expect(onCheckSignIn).toHaveBeenCalledTimes(1);
  });

  it("keeps an open sign-in dialog mounted when the agent moves out of the sign-in group", () => {
    const { rerender } = render(<AgentSignInAction {...baseProps()} />);
    fireEvent.click(signInButton()!);
    expect(screen.getByTestId(LOGIN_DIALOG_TEST_ID)).toBeTruthy();
    expect(mounts.login).toBe(1);

    rerender(<AgentSignInAction {...baseProps({ showSignIn: false })} />);

    expect(screen.getByTestId(LOGIN_DIALOG_TEST_ID)).toBeTruthy();
    expect(mounts.login).toBe(1);
    expect(signInButton()).toBeNull();
  });

  it("closes a Codex dialog when its runtime revision changes", () => {
    const props = baseProps({ agentName: "codex-acp", displayName: "Codex", revision: "rev-1" });
    const { rerender } = render(<AgentSignInAction {...props} />);
    fireEvent.click(screen.getByRole("button", { name: "Sign in: Codex" }));
    expect(screen.getByTestId("codex-dialog")).toBeTruthy();

    rerender(<AgentSignInAction {...props} revision="rev-2" />);

    expect(screen.queryByTestId("codex-dialog")).toBeNull();
  });
});
