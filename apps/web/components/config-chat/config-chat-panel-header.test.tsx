import { useState } from "react";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { ConfigChatHeaderActionContext } from "./config-chat-header-action";

const responsive = vi.hoisted(() => ({ isMobile: true }));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    isMobile: responsive.isMobile,
    isFinePointer: !responsive.isMobile,
  }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      quickChat: { sessions: [] },
      openQuickChat: vi.fn(),
      setQuickChatInitialPrompt: vi.fn(),
    }),
}));

vi.mock("./use-config-chat", () => ({
  useConfigChat: () => ({
    isStarting: false,
    error: null,
    defaultProfileId: "profile-1",
    reset: vi.fn(),
    startSession: vi.fn(),
    restartBlocked: false,
    isRestarting: false,
    restartSession: vi.fn(),
    refreshRestart: vi.fn(),
    session: null,
  }),
}));

vi.mock("@/components/quick-chat/quick-chat-session-view", () => ({
  QuickChatSessionView: () => null,
}));

vi.mock("./config-chat-setup", () => ({
  ConfigChatSetup: () => <div data-testid="config-chat-setup-marker" />,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

import { ConfigChatPanel } from "./config-chat-panel";

beforeEach(() => {
  responsive.isMobile = true;
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function HeaderFixture() {
  const [host, setHost] = useState<HTMLElement | null>(null);
  return (
    <ConfigChatHeaderActionContext.Provider
      value={{ headerActionHost: host, setHeaderActionHost: setHost }}
    >
      <div data-testid="settings-header-actions" ref={setHost} />
      <TooltipProvider delayDuration={0}>
        <ConfigChatPanel workspaceId="workspace-1" />
      </TooltipProvider>
    </ConfigChatHeaderActionContext.Provider>
  );
}

describe("phone Settings header launcher", () => {
  it("portals the existing trigger into the header and anchors the panel below it", async () => {
    render(<HeaderFixture />);

    const launcher = await screen.findByRole("button", { name: "common:configurationChat" });
    expect(screen.getByTestId("settings-header-actions").contains(launcher)).toBe(true);
    expect(launcher.className).toContain("size-11");
    expect(screen.getByTestId("config-chat-phone-anchor")).toBeTruthy();
    expect(launcher.getAttribute("aria-haspopup")).toBe("dialog");
    await waitFor(() => expect(screen.getByTestId("config-chat-phone-anchor")).toBeTruthy());
  });

  it("keeps the fixed lower launcher on desktop", () => {
    responsive.isMobile = false;
    render(
      <ConfigChatHeaderActionContext.Provider
        value={{ headerActionHost: document.createElement("div"), setHeaderActionHost: vi.fn() }}
      >
        <TooltipProvider delayDuration={0}>
          <ConfigChatPanel workspaceId="workspace-1" />
        </TooltipProvider>
      </ConfigChatHeaderActionContext.Provider>,
    );

    const launcher = screen.getByRole("button", { name: "common:configurationChat" });
    expect(launcher.className).toContain("fixed");
    expect(screen.queryByTestId("config-chat-phone-anchor")).toBeNull();
  });
});
