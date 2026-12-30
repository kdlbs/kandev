import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { WorkspaceHome } from "./workspace-home";

const snapshot = vi.hoisted(() => ({ loading: false, loaded: true, error: null as Error | null }));
vi.mock("@/hooks/domains/settings/use-settings-data", () => ({
  useAgentListResource: () => ({ snapshot }),
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (state: unknown) => unknown) =>
    select({ agentProfiles: { items: [{ id: "profile", enabled: true }] } }),
}));
vi.mock("@/hooks/domains/auth/use-is-admin", () => ({ useIsAdmin: () => true }));
vi.mock("@/hooks/domains/features/use-feature", () => ({ useFeature: () => false }));
vi.mock("@/components/page-shell", () => ({
  PageShell: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));
vi.mock("./workspace-home-recent-chats", () => ({ WorkspaceHomeRecentChats: () => null }));
afterEach(cleanup);

it("connect: a background catalogue failure keeps the same usable Home composer", () => {
  const { rerender } = render(<WorkspaceHome workspaceId="ws" />);
  const composer = screen.getByTestId("workspace-home-composer");
  Object.assign(snapshot, { loaded: false, error: new Error("refresh failed") });
  rerender(<WorkspaceHome workspaceId="ws" />);
  expect(screen.getByTestId("workspace-home-composer")).toBe(composer);
});
