import { afterEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
} from "@testing-library/react";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { SpritesInstance, SpritesStatus } from "@/lib/types/http-sprites";
import * as spritesApi from "@/lib/api/domains/sprites-api";
import { useSprites } from "@/hooks/domains/settings/use-sprites";
import { TestResultDisplay } from "./profile-edit/sprites-api-key-card";
import { SpritesConnectionCard, SpritesInstancesCard } from "./sprites-settings";

const DESTROY_ALL = "sprites-destroy-all";
const DESTROY_CONFIRM = "sprites-destroy-confirm";

type StoreApi = ReturnType<typeof useAppStoreApi>;

function instance(overrides: Partial<SpritesInstance> = {}): SpritesInstance {
  return {
    name: "sprite-1",
    health_status: "running" as SpritesInstance["health_status"],
    created_at: "2026-01-01T00:00:00Z",
    uptime_seconds: 30,
    in_use: false,
    ...overrides,
  };
}

/**
 * Seeds the sprites slice through the store's own actions rather than
 * `StateProvider initialState`: `buildStateOverrides` does not re-assert
 * `sprites`, so `createSettingsSlice`'s default overwrites a caller-supplied
 * value.
 */
function renderSprites(sprites: { status?: SpritesStatus; instances?: SpritesInstance[] }) {
  let storeApi: StoreApi | null = null;
  function CaptureStore() {
    storeApi = useAppStoreApi();
    return null;
  }

  render(
    <StateProvider>
      <CaptureStore />
      <SpritesConnectionCard />
      <SpritesInstancesCard />
    </StateProvider>,
  );

  act(() => {
    const state = storeApi!.getState();
    if (sprites.status) state.setSpritesStatus(sprites.status);
    state.setSpritesInstances(sprites.instances ?? []);
  });
  return storeApi!;
}

afterEach(() => {
  vi.restoreAllMocks();
  cleanup();
});

describe("SpritesInstancesCard health labels", () => {
  it("renders a localized label for each known health status", () => {
    renderSprites({
      instances: [
        instance({ name: "a", health_status: "running" as SpritesInstance["health_status"] }),
        instance({ name: "b", health_status: "cold" as SpritesInstance["health_status"] }),
        instance({ name: "c", health_status: "unknown" }),
      ],
    });

    expect(screen.getByText("Running")).toBeTruthy();
    expect(screen.getByText("Cold")).toBeTruthy();
    expect(screen.getByText("Unknown")).toBeTruthy();
  });

  it("capitalizes a status that is not in the label map instead of showing it raw", () => {
    // The backend lower-cases whatever Sprites.dev reports and does not constrain
    // the value (`NormalizeSpriteStatus`), so an unmapped status must still
    // render capitalized, as it did before the labels were externalized.
    renderSprites({
      instances: [instance({ health_status: "provisioning" as SpritesInstance["health_status"] })],
    });

    expect(screen.getByText("Provisioning")).toBeTruthy();
    expect(screen.queryByText("provisioning")).toBeNull();
  });
});

describe("SpritesConnectionCard instance count", () => {
  it("uses the singular form for exactly one active sprite", () => {
    renderSprites({ status: { connected: true, token_configured: true, instance_count: 1 } });

    expect(screen.getByText(/1 active sprite\./)).toBeTruthy();
  });

  it("uses the plural form for other counts", () => {
    renderSprites({ status: { connected: true, token_configured: true, instance_count: 3 } });

    expect(screen.getByText(/3 active sprites\./)).toBeTruthy();
  });

  it("reports the disconnected case instead of a count", () => {
    renderSprites({ status: { connected: false, token_configured: true, instance_count: 0 } });

    expect(screen.getByText(/Unable to connect\./)).toBeTruthy();
  });
});

describe("Sprites sandbox management", () => {
  it("confirms a fixed name snapshot and keeps individual destroy failures retryable", async () => {
    const store = renderSprites({
      instances: [
        instance({ name: "sprite-1", in_use: true }),
        instance({ name: "sprite-2" }),
        instance({ name: "sprite-3" }),
      ],
    });
    const destroy = vi.spyOn(spritesApi, "destroySprites").mockResolvedValue({
      results: [
        { name: "sprite-1", destroyed: true },
        { name: "sprite-2", destroyed: false, reason: "provider returned HTTP 500" },
        { name: "sprite-3", destroyed: true },
      ],
    });

    fireEvent.click(screen.getByTestId(DESTROY_ALL));
    expect(screen.getByTestId("sprites-destroy-all-confirmation").textContent).toContain(
      "1 of 3 selected sandboxes are in use",
    );
    expect(destroy).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("sprites-destroy-cancel"));
    expect(destroy).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId(DESTROY_ALL));
    act(() => {
      store
        .getState()
        .setSpritesInstances([
          instance({ name: "sprite-1", in_use: true }),
          instance({ name: "sprite-2" }),
          instance({ name: "sprite-3" }),
          instance({ name: "sprite-4" }),
        ]);
    });
    fireEvent.click(screen.getByTestId(DESTROY_CONFIRM));
    await waitFor(() => expect(destroy).toHaveBeenCalledTimes(1));

    expect(destroy).toHaveBeenCalledWith(["sprite-1", "sprite-2", "sprite-3"], undefined);
    await waitFor(() => expect(screen.getAllByTestId("sprites-instance-row")).toHaveLength(2));
    expect(screen.getByTestId("sprites-destroy-error").textContent).toContain(
      "provider returned HTTP 500",
    );
    expect(screen.getByRole("button", { name: "Destroy sprite-2" })).toBeTruthy();

    destroy.mockResolvedValueOnce({ results: [{ name: "sprite-2", destroyed: true }] });
    fireEvent.click(screen.getByRole("button", { name: "Destroy sprite-2" }));
    fireEvent.click(screen.getByTestId(DESTROY_CONFIRM));
    await waitFor(() =>
      expect(screen.getByTestId("sprites-instance-row").getAttribute("data-sprite-name")).toBe(
        "sprite-4",
      ),
    );
    expect(destroy).toHaveBeenNthCalledWith(2, ["sprite-2"], undefined);
  });

  it("translates stable token-test step IDs instead of showing backend labels", () => {
    render(
      <StateProvider>
        <TestResultDisplay
          result={{
            success: false,
            total_duration_ms: 37,
            sprite_name: "",
            error: "provider returned HTTP 403",
            steps: [
              {
                id: "command",
                state: "failure",
                name: "backend label that must not be used",
                duration_ms: 4,
                success: false,
                error: "provider returned HTTP 403",
              },
            ],
          }}
        />
      </StateProvider>,
    );

    expect(screen.getByText("Run a command")).toBeTruthy();
    expect(screen.queryByText("backend label that must not be used")).toBeNull();
    expect(screen.getByText("provider returned HTTP 403")).toBeTruthy();
  });
});

describe("useSprites profile token changes", () => {
  it("ignores a slow answer from an earlier selection of the same token", async () => {
    vi.spyOn(spritesApi, "getSpritesStatus").mockResolvedValue({
      connected: true,
      token_configured: true,
      instance_count: 1,
    });
    let releaseStale: (value: SpritesInstance[]) => void = () => {};
    const listInstances = vi
      .spyOn(spritesApi, "listSpritesInstances")
      .mockImplementationOnce(() => new Promise((resolve) => (releaseStale = resolve)))
      .mockResolvedValue([instance({ name: "current" })]);
    function Wrapper({ children }: { children: React.ReactNode }) {
      return <StateProvider>{children}</StateProvider>;
    }
    const { result, rerender } = renderHook(
      ({ secretId }: { secretId: string }) => useSprites(secretId),
      { initialProps: { secretId: "secret-a" }, wrapper: Wrapper },
    );
    await waitFor(() => expect(listInstances).toHaveBeenCalledTimes(1));
    rerender({ secretId: "secret-b" });
    await waitFor(() => expect(listInstances).toHaveBeenCalledTimes(2));
    rerender({ secretId: "secret-a" });
    await waitFor(() => expect(result.current.instances[0]?.name).toBe("current"));

    await act(async () => releaseStale([instance({ name: "stale" })]));
    expect(result.current.instances[0]?.name).toBe("current");
  });
});

describe("useSprites list states", () => {
  it("keeps the token state when the list fails once and reloads it on retry", async () => {
    vi.spyOn(spritesApi, "getSpritesStatus").mockResolvedValue({
      connected: true,
      token_configured: true,
      instance_count: 1,
    });
    const listInstances = vi
      .spyOn(spritesApi, "listSpritesInstances")
      .mockRejectedValueOnce(new Error("temporary"))
      .mockResolvedValue([instance()]);
    render(
      <StateProvider>
        <SpritesConnectionCard secretId="secret-a" />
        <SpritesInstancesCard secretId="secret-a" />
      </StateProvider>,
    );

    const retry = await screen.findByTestId("sprites-list-retry");
    expect(screen.getByText("Connected")).toBeTruthy();
    expect(screen.queryByText("No active sprites.")).toBeNull();
    expect(listInstances).toHaveBeenCalledTimes(1);

    fireEvent.click(retry);
    expect(await screen.findByTestId("sprites-instance-row")).toBeTruthy();
    expect(screen.queryByTestId("sprites-list-error")).toBeNull();
    expect(listInstances).toHaveBeenCalledTimes(2);
  });

  it("drops an open destroy confirmation when the selected token changes", async () => {
    vi.spyOn(spritesApi, "getSpritesStatus").mockResolvedValue({
      connected: true,
      token_configured: true,
      instance_count: 1,
    });
    vi.spyOn(spritesApi, "listSpritesInstances").mockImplementation(async (secretId) => [
      instance({ name: `sprite-of-${secretId}` }),
    ]);
    const destroy = vi.spyOn(spritesApi, "destroySprites").mockResolvedValue({ results: [] });
    const card = (secretId: string) => (
      <StateProvider>
        <SpritesInstancesCard secretId={secretId} />
      </StateProvider>
    );

    const { rerender } = render(card("secret-a"));
    await screen.findByText("sprite-of-secret-a");
    fireEvent.click(screen.getByTestId(DESTROY_ALL));
    expect(screen.getByTestId(DESTROY_CONFIRM)).toBeTruthy();

    rerender(card("secret-b"));
    await screen.findByText("sprite-of-secret-b");
    expect(screen.queryByTestId(DESTROY_CONFIRM)).toBeNull();
    expect(destroy).not.toHaveBeenCalled();
  });

  it("loads a new list when the selected profile secret changes", async () => {
    const getStatus = vi.spyOn(spritesApi, "getSpritesStatus").mockResolvedValue({
      connected: true,
      token_configured: true,
      instance_count: 1,
    });
    const listInstances = vi
      .spyOn(spritesApi, "listSpritesInstances")
      .mockImplementation(async (secretId) => [instance({ name: secretId ?? "no-secret" })]);
    function Wrapper({ children }: { children: React.ReactNode }) {
      return <StateProvider>{children}</StateProvider>;
    }

    const { result, rerender } = renderHook(
      ({ secretId }: { secretId: string }) => useSprites(secretId),
      {
        initialProps: { secretId: "secret-a" },
        wrapper: Wrapper,
      },
    );
    await waitFor(() => expect(result.current.instances[0]?.name).toBe("secret-a"));

    rerender({ secretId: "secret-b" });
    await waitFor(() => expect(result.current.instances[0]?.name).toBe("secret-b"));
    expect(getStatus).toHaveBeenCalledWith("secret-b", { cache: "no-store" });
    expect(listInstances).toHaveBeenCalledWith("secret-b", { cache: "no-store" });
  });
});
