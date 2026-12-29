import { describe, expect, it, vi } from "vitest";
import { createBackendReloadCoordinator } from "./backend-reload-coordinator";

describe("backend reload coordinator", () => {
  it("latches the first signal and reports it once", () => {
    const report = vi.fn();
    const coordinator = createBackendReloadCoordinator({ reporter: report });
    const listener = vi.fn();
    coordinator.subscribe(listener);

    expect(coordinator.getSnapshot()).toEqual({
      reloadRequired: false,
      source: null,
      ownerCount: 0,
      automaticReloadStarted: false,
    });
    expect(coordinator.signal("boot_id_changed")).toBe(true);
    expect(coordinator.signal("settings_interlock_rejected")).toBe(false);

    expect(coordinator.getSnapshot()).toEqual({
      reloadRequired: true,
      source: "boot_id_changed",
      ownerCount: 0,
      automaticReloadStarted: false,
    });
    expect(listener).toHaveBeenCalledTimes(1);
    expect(report).toHaveBeenCalledOnce();
    expect(report).toHaveBeenCalledWith("boot_id_changed");
  });

  it("reports a latched signal when the reporter is installed later", () => {
    const coordinator = createBackendReloadCoordinator();
    const report = vi.fn();

    coordinator.signal("settings_interlock_rejected");
    coordinator.setDiagnosticReporter(report);
    coordinator.setDiagnosticReporter(report);

    expect(report).toHaveBeenCalledOnce();
    expect(report).toHaveBeenCalledWith("settings_interlock_rejected");
  });

  it("tracks idempotent intentional restart owners", () => {
    const coordinator = createBackendReloadCoordinator();
    const firstRelease = coordinator.registerOwner();
    const secondRelease = coordinator.registerOwner();

    expect(coordinator.getSnapshot().ownerCount).toBe(2);
    firstRelease();
    firstRelease();
    expect(coordinator.getSnapshot().ownerCount).toBe(1);
    secondRelease();
    expect(coordinator.getSnapshot().ownerCount).toBe(0);
    secondRelease();
    expect(coordinator.getSnapshot().ownerCount).toBe(0);
  });
});

function createStorage(initial: Record<string, string> = {}) {
  const values = new Map(Object.entries(initial));
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => void values.set(key, value),
  };
}

function setupAutomaticReload(overrides: Record<string, unknown> = {}) {
  const coordinator = createBackendReloadCoordinator();
  const reload = vi.fn();
  const options = {
    isTouched: () => false,
    getStorage: () => createStorage(),
    now: () => 100_000,
    reload,
    ...overrides,
  };
  return { coordinator, reload, attempt: () => coordinator.tryAutomaticReload(options) };
}

describe("automatic reload after a backend restart", () => {
  it("reloads an untouched document once", () => {
    const { coordinator, reload, attempt } = setupAutomaticReload();
    expect(attempt()).toBe(false);
    coordinator.signal("boot_id_changed");

    expect(attempt()).toBe(true);
    expect(attempt()).toBe(false);

    expect(reload).toHaveBeenCalledOnce();
    expect(coordinator.getSnapshot().automaticReloadStarted).toBe(true);
  });

  it("keeps a touched document", () => {
    const { coordinator, reload, attempt } = setupAutomaticReload({ isTouched: () => true });
    coordinator.signal("boot_id_changed");
    expect(attempt()).toBe(false);
    expect(reload).not.toHaveBeenCalled();
    expect(coordinator.getSnapshot().automaticReloadStarted).toBe(false);
  });

  it("does not reload for a rejected settings write or while another flow owns the reload", () => {
    const rejected = setupAutomaticReload();
    rejected.coordinator.signal("settings_interlock_rejected");
    expect(rejected.attempt()).toBe(false);

    const owned = setupAutomaticReload();
    owned.coordinator.registerOwner();
    owned.coordinator.signal("boot_id_changed");
    expect(owned.attempt()).toBe(false);
  });

  it("allows one reload per tab in 60 seconds across documents", () => {
    const storage = createStorage();
    let now = 100_000;
    const nextDocument = () => {
      const setup = setupAutomaticReload({ getStorage: () => storage, now: () => now });
      setup.coordinator.signal("boot_id_changed");
      return setup.attempt();
    };

    expect(nextDocument()).toBe(true);
    now += 59_999;
    expect(nextDocument()).toBe(false);
    now += 1;
    expect(nextDocument()).toBe(true);
  });

  it.each([
    [
      "blocked",
      () => {
        throw new Error("blocked");
      },
    ],
    ["not persistent", () => ({ getItem: () => null, setItem: () => undefined })],
  ])("does not reload when session storage is %s", (_, getStorage) => {
    const { coordinator, reload, attempt } = setupAutomaticReload({ getStorage });
    coordinator.signal("boot_id_changed");
    expect(attempt()).toBe(false);
    expect(reload).not.toHaveBeenCalled();
  });
});
