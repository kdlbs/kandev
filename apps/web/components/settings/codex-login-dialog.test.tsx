import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { AgentHostSetupActions } from "./agent-host-setup-actions";

const { request, openLink } = vi.hoisted(() => ({ request: vi.fn(), openLink: vi.fn() }));
vi.mock("@/lib/api/client", async (original) => ({
  ...(await original<typeof import("@/lib/api/client")>()),
  fetchJson: request,
}));
vi.mock("@/lib/utils/copy-to-clipboard", () => ({ copyToClipboard: vi.fn() }));
vi.mock("@/lib/desktop/external-links", () => ({ openExternalLink: openLink }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false }),
}));
vi.mock("./agent-login-dialog", () => ({
  AgentLoginDialog: ({ open }: { open: boolean }) => (open ? <div>Terminal fallback</div> : null),
}));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});
function start(agentName = "codex-acp") {
  const check = vi.fn().mockResolvedValue({ state: "ready" });
  render(
    <AgentHostSetupActions
      agentName={agentName}
      displayName="Codex"
      available
      canManage
      hostSetup={{
        state: "sign_in_required",
        runtime_revision: "r",
        scope: "kandev_server",
        reason_code: "not_signed_in",
      }}
      loginCommand={{ cmd: ["codex", "login"] }}
      onCheckSignIn={check}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Sign in with ChatGPT" }));
  return check;
}
const waiting = {
  attempt_id: "a",
  state: "waiting",
  url: "https://auth.openai.com/codex/device",
  code: "TEST-CODE",
};
it("checks automatically after device approval", async () => {
  request.mockResolvedValueOnce(waiting).mockResolvedValue({ attempt_id: "a", state: "succeeded" });
  const check = start();
  await screen.findByText("TEST-CODE");
  await waitFor(() => expect(check).toHaveBeenCalledTimes(1), { timeout: 3000 });
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});
it("cancels a late start even after closing the dialog", async () => {
  let resolve!: (s: typeof waiting) => void;
  request
    .mockReturnValueOnce(
      new Promise((r) => {
        resolve = r;
      }),
    )
    .mockResolvedValue({});
  const check = start("codex-app-server");
  await waitFor(() => expect(request).toHaveBeenCalledTimes(1));
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  resolve(waiting);
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith(
      "/api/v1/codex/login/a",
      expect.objectContaining({ init: expect.objectContaining({ method: "DELETE" }) }),
    ),
  );
  expect(check).not.toHaveBeenCalled();
});
it.each(["unsupported", "failed"])("offers explicit terminal fallback on %s", async (state) => {
  request.mockResolvedValueOnce({ attempt_id: "a", state });
  start();
  fireEvent.click(await screen.findByRole("button", { name: "Use terminal" }));
  await screen.findByText("Terminal fallback");
});

it("keeps a manual link after a browser launch fails and retires the device code", async () => {
  const browser = {
    attempt_id: "b",
    state: "waiting",
    url: "https://auth.openai.com/oauth/authorize",
  };
  request.mockResolvedValueOnce(waiting).mockResolvedValueOnce({}).mockResolvedValue(browser);
  openLink.mockRejectedValueOnce(new Error("blocked")).mockResolvedValue(undefined);
  start("codex-app-server");
  fireEvent.click(await screen.findByRole("button", { name: "Use a browser on the server" }));
  await waitFor(() => expect(openLink).toHaveBeenCalledWith(browser.url));
  expect(screen.queryByText("TEST-CODE")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Open ChatGPT" }));
  expect(openLink).toHaveBeenCalledTimes(2);
});

it("requires a retry after expiry and only displays the replacement code", async () => {
  request
    .mockResolvedValueOnce({ attempt_id: "a", state: "expired" })
    .mockResolvedValue({ ...waiting, attempt_id: "b", code: "NEXT-CODE" });
  start();
  const retry = await screen.findByRole("button", { name: /retry/i });
  expect(request).toHaveBeenCalledTimes(1);
  fireEvent.click(retry);
  await screen.findByText("NEXT-CODE");
});

it("leaves the code selectable when clipboard access fails", async () => {
  request.mockResolvedValue(waiting);
  start();
  vi.mocked(copyToClipboard).mockResolvedValue(false);
  const code = await screen.findByText("TEST-CODE");
  fireEvent.click(screen.getByRole("button", { name: "Copy to clipboard" }));
  await waitFor(() => expect(copyToClipboard).toHaveBeenCalledWith("TEST-CODE"));
  expect(code.classList.contains("select-all")).toBe(true);
  expect(code.textContent).toBe("TEST-CODE");
});

it("preserves the device code during probing and retires it on a runtime change", async () => {
  request.mockResolvedValue(waiting);
  const row = (revision?: string) => (
    <AgentHostSetupActions
      agentName="codex-acp"
      displayName="Codex"
      available
      canManage
      onCheckSignIn={vi.fn()}
      loginCommand={{ cmd: ["codex", "login"] }}
      hostSetup={
        revision
          ? {
              state: "sign_in_required",
              runtime_revision: revision,
              scope: "kandev_server",
              reason_code: "not_signed_in",
            }
          : undefined
      }
    />
  );
  const view = render(row("first"));
  fireEvent.click(screen.getByRole("button", { name: "Sign in with ChatGPT" }));
  await screen.findByText("TEST-CODE");
  view.rerender(row());
  expect(screen.getByText("TEST-CODE")).toBeTruthy();
  view.rerender(row("first"));
  expect(request).toHaveBeenCalledTimes(1);
  view.rerender(row("second"));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  view.rerender(row("first"));
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("reuses only the tab identifier when starting again after reload", async () => {
  const key = "kandev.codex.login.client";
  const client = "84688cd7-890e-401e-9640-891b741a45ed";
  sessionStorage.setItem(key, client);
  try {
    request.mockResolvedValue(waiting);
    start();
    await screen.findByText("TEST-CODE");
    expect(request).toHaveBeenCalledWith(
      "/api/v1/codex/login",
      expect.objectContaining({
        init: expect.objectContaining({ headers: { "X-Kandev-Login-Client": client } }),
      }),
    );
    expect(sessionStorage.getItem(key)).toBe(client);
  } finally {
    sessionStorage.removeItem(key);
  }
});
