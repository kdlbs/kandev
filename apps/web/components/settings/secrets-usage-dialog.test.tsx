import { StateProvider } from "@/components/state-provider";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { SecretsUsageDialog } from "./secrets-usage-dialog";

const mocks = vi.hoisted(() => ({ listSecretUses: vi.fn() }));

vi.mock("@/lib/api/domains/secrets-api", () => ({
  listSecretUses: mocks.listSecretUses,
}));

const secret = {
  id: "secret-1",
  name: "TEAM_KEY",
  has_value: true,
  scope: "workspace" as const,
  owner_kind: "workspace" as const,
  use_policy: "collaborators" as const,
  workspace_id: "ws-1",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("SecretsUsageDialog", () => {
  it("lists account, task link, and time without a secret value", async () => {
    mocks.listSecretUses.mockResolvedValue([
      {
        id: "use-1",
        secret_id: "secret-1",
        workspace_id: "ws-1",
        task_id: "task-1",
        task_title: "Nightly triage",
        actor_user_id: "user-1",
        actor_name: "Bruno Lima",
        env_key: "TEAM_KEY",
        used_at: new Date().toISOString(),
      },
    ]);
    render(
      <StateProvider>
        <SecretsUsageDialog secret={secret} workspaceId="ws-1" open onClose={() => undefined} />
      </StateProvider>,
    );
    expect(await screen.findByText("Bruno Lima")).toBeDefined();
    expect(screen.getByRole("link", { name: "Nightly triage" })).toBeDefined();
    expect(mocks.listSecretUses).toHaveBeenCalledWith("secret-1", {
      workspaceId: "ws-1",
      cache: "no-store",
      init: expect.objectContaining({ signal: expect.any(AbortSignal) }),
    });
  });

  it("shows the empty state", async () => {
    mocks.listSecretUses.mockResolvedValue([]);
    render(
      <StateProvider>
        <SecretsUsageDialog secret={secret} workspaceId="ws-1" open onClose={() => undefined} />
      </StateProvider>,
    );
    expect(await screen.findByText("No uses yet")).toBeDefined();
  });
});
