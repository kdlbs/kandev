import { afterEach, describe, expect, it, vi } from "vitest";
import {
  SETTINGS_TARGET_DISCLOSURE_OPEN_EVENT,
  SETTINGS_TARGET_ATTRIBUTE,
  SETTINGS_TARGET_HIGHLIGHT_ATTRIBUTE,
  createSettingsTargetRegistry,
  revealSettingsTarget,
  settingsTargetFromHash,
  settingsTargetSelector,
} from "./target";

afterEach(() => {
  document.body.innerHTML = "";
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("settings target identity", () => {
  it("decodes valid fragments and ignores empty or malformed fragments", () => {
    expect(settingsTargetFromHash("#setting-terminal-font-size")).toBe(
      "setting-terminal-font-size",
    );
    expect(settingsTargetFromHash("#setting%3Aterminal")).toBe("setting:terminal");
    expect(settingsTargetFromHash("")).toBeNull();
    expect(settingsTargetFromHash("#")).toBeNull();
    expect(settingsTargetFromHash("#%E0%A4%A")).toBeNull();
  });

  it("escapes target ids used in DOM selectors", () => {
    expect(settingsTargetSelector("setting:terminal")).toBe(
      `[${SETTINGS_TARGET_ATTRIBUTE}="setting\\:terminal"]`,
    );
  });
});

describe("settings target registry", () => {
  it("reveals a target already registered", () => {
    const reveal = vi.fn();
    const registry = createSettingsTargetRegistry(reveal);
    const target = document.createElement("div");

    registry.register("font-size", target);

    expect(registry.request("font-size")).toBe(true);
    expect(reveal).toHaveBeenCalledWith(target);
  });

  it("keeps a missing request pending until asynchronous content registers", () => {
    const reveal = vi.fn();
    const registry = createSettingsTargetRegistry(reveal);
    const target = document.createElement("div");

    expect(registry.request("late-control")).toBe(false);
    registry.register("late-control", target);

    expect(reveal).toHaveBeenCalledWith(target);
  });

  it("re-reveals a target when the same fragment is requested twice", () => {
    const reveal = vi.fn();
    const registry = createSettingsTargetRegistry(reveal);
    const target = document.createElement("div");
    registry.register("font-size", target);

    registry.request("font-size");
    registry.request("font-size");

    expect(reveal).toHaveBeenCalledTimes(2);
  });

  it("waits for a hidden target until its owning tab is visible", () => {
    const reveal = vi.fn();
    const registry = createSettingsTargetRegistry(reveal);
    const panel = document.createElement("div");
    panel.hidden = true;
    const target = document.createElement("div");
    panel.appendChild(target);
    document.body.appendChild(panel);

    registry.register("backups", target);
    expect(registry.request("backups")).toBe(false);
    expect(reveal).not.toHaveBeenCalled();

    panel.hidden = false;
    registry.register("backups", target);
    expect(reveal).toHaveBeenCalledWith(target);
  });

  it("activates a registered action without scrolling an element", () => {
    const reveal = vi.fn();
    const activate = vi.fn();
    const registry = createSettingsTargetRegistry(reveal);
    registry.registerAction("runtime-updates", activate);

    expect(registry.request("runtime-updates")).toBe(true);
    expect(activate).toHaveBeenCalledOnce();
    expect(reveal).not.toHaveBeenCalled();
  });

  it("resolves a pending action request when delayed metadata registers it", () => {
    const activate = vi.fn();
    const registry = createSettingsTargetRegistry(vi.fn());

    expect(registry.request("runtime-update-claude-acp")).toBe(false);
    expect(activate).not.toHaveBeenCalled();
    registry.registerAction("runtime-update-claude-acp", activate);

    expect(activate).toHaveBeenCalledOnce();
  });

  it("keeps element targets unchanged when actions share the registry", () => {
    vi.useFakeTimers();
    const reveal = vi.fn();
    const registry = createSettingsTargetRegistry(reveal);
    const target = document.createElement("div");
    document.body.appendChild(target);
    registry.registerAction("runtime-updates", vi.fn());
    registry.register("backups", target);

    expect(registry.request("backups")).toBe(true);
    expect(reveal).toHaveBeenCalledWith(target);
    vi.useRealTimers();
  });
});

describe("revealSettingsTarget", () => {
  it("centers, focuses the first control, then removes its one-shot highlight", () => {
    vi.useFakeTimers();
    const target = document.createElement("div");
    const input = document.createElement("input");
    target.appendChild(input);
    target.scrollIntoView = vi.fn();
    document.body.appendChild(target);

    revealSettingsTarget(target, { highlightDurationMs: 900, reducedMotion: false });

    expect(target.scrollIntoView).toHaveBeenCalledWith({ behavior: "smooth", block: "center" });
    expect(document.activeElement).toBe(input);
    expect(target.getAttribute(SETTINGS_TARGET_HIGHLIGHT_ATTRIBUTE)).toBe("true");

    vi.advanceTimersByTime(900);
    expect(target.hasAttribute(SETTINGS_TARGET_HIGHLIGHT_ATTRIBUTE)).toBe(false);
  });

  it("honors an explicit focus marker and reduced motion", () => {
    const target = document.createElement("div");
    const first = document.createElement("button");
    const marked = document.createElement("button");
    marked.setAttribute("data-settings-target-focus", "");
    target.append(first, marked);
    target.scrollIntoView = vi.fn();
    document.body.appendChild(target);

    revealSettingsTarget(target, { reducedMotion: true });

    expect(target.scrollIntoView).toHaveBeenCalledWith({ behavior: "auto", block: "center" });
    expect(document.activeElement).toBe(marked);
  });
});

describe("revealSettingsTarget disclosures", () => {
  it("opens enclosing native details before focusing a discovered control", () => {
    const details = document.createElement("details");
    const summary = document.createElement("summary");
    const target = document.createElement("div");
    const input = document.createElement("input");
    target.appendChild(input);
    details.append(summary, target);
    document.body.appendChild(details);
    target.scrollIntoView = vi.fn();
    const opened = vi.fn();
    details.addEventListener(SETTINGS_TARGET_DISCLOSURE_OPEN_EVENT, opened);

    revealSettingsTarget(target, { reducedMotion: true });

    expect(details.open).toBe(true);
    expect(opened).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(input);
  });
});

describe("revealSettingsTarget parent resizing", () => {
  it("re-centers the target when surrounding content grows while settling", () => {
    vi.useFakeTimers();
    let callback: ResizeObserverCallback | undefined;
    const observed: Element[] = [];
    const disconnect = vi.fn(() => {
      callback = undefined;
    });
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(cb: ResizeObserverCallback) {
          callback = cb;
        }
        observe = (el: Element) => void observed.push(el);
        unobserve = vi.fn();
        disconnect = disconnect;
      },
    );

    const parent = document.createElement("div");
    const target = document.createElement("div");
    parent.appendChild(target);
    document.body.appendChild(parent);
    target.scrollIntoView = vi.fn();

    revealSettingsTarget(target, { reducedMotion: true });
    expect(observed).toContain(parent);

    const resize = (el: Element, height: number) =>
      callback?.([{ target: el, contentRect: { width: 100, height } }] as never, {} as never);

    resize(parent, 100); // baseline notification — no shift yet
    expect(target.scrollIntoView).toHaveBeenCalledTimes(1);

    resize(parent, 400); // async content grew above the target
    expect(target.scrollIntoView).toHaveBeenCalledTimes(2);
    expect(target.scrollIntoView).toHaveBeenLastCalledWith({ behavior: "auto", block: "center" });

    vi.advanceTimersByTime(3000); // settle window elapsed
    resize(parent, 800);
    expect(target.scrollIntoView).toHaveBeenCalledTimes(2);
    expect(disconnect).toHaveBeenCalled();
  });
});

describe("revealSettingsTarget interaction settling", () => {
  it("stops re-centering as soon as the user interacts", () => {
    vi.useFakeTimers();
    let callback: ResizeObserverCallback | undefined;
    const disconnect = vi.fn(() => {
      callback = undefined;
    });
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(cb: ResizeObserverCallback) {
          callback = cb;
        }
        observe = vi.fn();
        unobserve = vi.fn();
        disconnect = disconnect;
      },
    );

    const target = document.createElement("div");
    document.body.appendChild(target);
    target.scrollIntoView = vi.fn();

    revealSettingsTarget(target, { reducedMotion: true });
    const resize = (height: number) =>
      callback?.([{ target, contentRect: { width: 100, height } }] as never, {} as never);
    resize(100);

    window.dispatchEvent(new Event("wheel"));
    expect(disconnect).toHaveBeenCalled();

    resize(400);
    expect(target.scrollIntoView).toHaveBeenCalledTimes(1);
  });
});

describe("revealSettingsTarget tall targets", () => {
  it("centers the marked control only while the target is taller than its scroll area", () => {
    vi.useFakeTimers();
    let callback: ResizeObserverCallback | undefined;
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(cb: ResizeObserverCallback) {
          callback = cb;
        }
        observe = vi.fn();
        disconnect = vi.fn();
      },
    );

    const scrollArea = document.createElement("div");
    scrollArea.style.overflowY = "auto";
    Object.defineProperty(scrollArea, "clientHeight", { configurable: true, value: 300 });
    const target = document.createElement("div");
    const marked = document.createElement("button");
    marked.setAttribute("data-settings-target-focus", "");
    target.appendChild(marked);
    scrollArea.appendChild(target);
    document.body.appendChild(scrollArea);
    let targetHeight = 200;
    vi.spyOn(target, "getBoundingClientRect").mockImplementation(
      () => ({ height: targetHeight }) as DOMRect,
    );
    target.scrollIntoView = vi.fn();
    marked.scrollIntoView = vi.fn();

    revealSettingsTarget(target, { reducedMotion: true });
    expect(target.scrollIntoView).toHaveBeenCalledTimes(1);
    expect(marked.scrollIntoView).not.toHaveBeenCalled();

    const resize = (height: number) => {
      targetHeight = height;
      callback?.([{ target, contentRect: { width: 100, height } }] as never, {} as never);
    };
    resize(200);
    expect(target.scrollIntoView).toHaveBeenCalledTimes(1);
    resize(400);
    expect(marked.scrollIntoView).toHaveBeenCalledWith({ behavior: "auto", block: "center" });

    resize(200);
    expect(target.scrollIntoView).toHaveBeenCalledTimes(2);
    expect(target.scrollIntoView).toHaveBeenLastCalledWith({ behavior: "auto", block: "center" });
  });

  it("centers a tall target when it has no marked control", () => {
    const target = document.createElement("div");
    const scrollArea = document.createElement("div");
    scrollArea.style.overflowY = "auto";
    Object.defineProperty(scrollArea, "clientHeight", { configurable: true, value: 300 });
    scrollArea.appendChild(target);
    document.body.appendChild(scrollArea);
    vi.spyOn(target, "getBoundingClientRect").mockImplementation(
      () => ({ height: 500 }) as DOMRect,
    );
    target.scrollIntoView = vi.fn();

    revealSettingsTarget(target, { reducedMotion: true });

    expect(target.scrollIntoView).toHaveBeenCalledWith({ behavior: "auto", block: "center" });
  });
});

it("focuses the setting control rather than its optional info button", () => {
  const row = document.createElement("div");
  row.innerHTML = '<button data-settings-info="true">Info</button><input type="number" />';
  document.body.append(row);
  revealSettingsTarget(row, { settleDurationMs: 0 });
  expect(document.activeElement).toBe(row.querySelector("input"));
  row.remove();
});
