import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  clearAgentsPanelAutoSession,
  clearAgentsPanelClosedByUser,
  getAgentsPanelAutoSession,
  markAgentsPanelClosedByUser,
  setAgentsPanelAutoSession,
  wasAgentsPanelClosedByUser,
} from "@/lib/agents-panel-storage";
import {
  cleanupTaskStorage,
  getStoredLastSession,
  setStoredLastSession,
  wasStorageNoticeDismissed,
  markStorageNoticeDismissed,
  clearGlobalSidebarWidth,
  getEnvLayout,
  getEnvLayoutProfile,
  getGlobalSidebarWidth,
  getManualRightWidth,
  getOpenFileTabs,
  getStoredAutoScrollEnabled,
  getStoredAutoScrollTop,
  getChatDraftAttachments,
  markPRClosedBannerDismissed,
  markPRMergedBannerDismissed,
  markPRPanelOffered,
  restoreAttachmentPreview,
  removeEnvLayoutProfile,
  setEnvLayout,
  setGlobalSidebarWidth,
  setEnvLayoutProfile,
  setManualRightWidth,
  clearManualRightWidth,
  setOpenFileTabs,
  setStoredAutoScrollEnabled,
  setStoredAutoScrollTop,
  setChatDraftAttachments,
  wasPRClosedBannerDismissed,
  wasPRMergedBannerDismissed,
  wasPRPanelOffered,
} from "./local-storage";
import {
  loadSessionFavorites,
  persistSessionFavorites,
} from "./state/slices/message-favorites/persistence";

describe("message favorites storage", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("clears a session's favorites via cleanupTaskStorage but leaves other sessions intact", () => {
    persistSessionFavorites("session-a", ["msg-1"]);
    persistSessionFavorites("session-b", ["msg-2"]);

    cleanupTaskStorage("task-a", ["session-a"]);

    expect(loadSessionFavorites("session-a")).toEqual([]);
    expect(loadSessionFavorites("session-b")).toEqual(["msg-2"]);
  });
});

describe("last focused session storage", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("keeps the last focused session available outside the current tab", () => {
    setStoredLastSession("task-a", "session-a");
    window.sessionStorage.clear();

    expect(getStoredLastSession("task-a")).toBe("session-a");
  });

  it("removes only the deleted task's last focused session", () => {
    setStoredLastSession("task-a", "session-a");
    setStoredLastSession("task-b", "session-b");

    cleanupTaskStorage("task-a", ["session-a"]);

    expect(getStoredLastSession("task-a")).toBeNull();
    expect(getStoredLastSession("task-b")).toBe("session-b");
  });
});

describe("PR merged banner dismissal storage", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("returns false when no dismissal has been recorded", () => {
    expect(wasPRMergedBannerDismissed("task-a")).toBe(false);
  });

  it("persists dismissal per task and reads it back", () => {
    markPRMergedBannerDismissed("task-a");

    expect(wasPRMergedBannerDismissed("task-a")).toBe(true);
    expect(wasPRMergedBannerDismissed("task-b")).toBe(false);
  });

  it("clears the dismissal flag via cleanupTaskStorage", () => {
    markPRMergedBannerDismissed("task-a");
    markPRMergedBannerDismissed("task-b");

    cleanupTaskStorage("task-a", []);

    expect(wasPRMergedBannerDismissed("task-a")).toBe(false);
    expect(wasPRMergedBannerDismissed("task-b")).toBe(true);
  });
});

describe("PR closed banner dismissal storage", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("returns false when no dismissal has been recorded", () => {
    expect(wasPRClosedBannerDismissed("task-a")).toBe(false);
  });

  it("persists dismissal per task and reads it back", () => {
    markPRClosedBannerDismissed("task-a");

    expect(wasPRClosedBannerDismissed("task-a")).toBe(true);
    expect(wasPRClosedBannerDismissed("task-b")).toBe(false);
  });

  it("is independent from the merged banner dismissal flag", () => {
    markPRMergedBannerDismissed("task-a");

    expect(wasPRClosedBannerDismissed("task-a")).toBe(false);
  });

  it("clears the dismissal flag via cleanupTaskStorage", () => {
    markPRClosedBannerDismissed("task-a");
    markPRClosedBannerDismissed("task-b");

    cleanupTaskStorage("task-a", []);

    expect(wasPRClosedBannerDismissed("task-a")).toBe(false);
    expect(wasPRClosedBannerDismissed("task-b")).toBe(true);
  });
});

describe("PR panel offered storage", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("persists the offered flag per session", () => {
    expect(wasPRPanelOffered("session-a")).toBe(false);

    markPRPanelOffered("session-a");

    expect(wasPRPanelOffered("session-a")).toBe(true);
    expect(wasPRPanelOffered("session-b")).toBe(false);
  });

  it("clears the offered flag via cleanupTaskStorage", () => {
    markPRPanelOffered("session-a");
    markPRPanelOffered("session-b");

    cleanupTaskStorage("task-a", ["session-a"]);

    expect(wasPRPanelOffered("session-a")).toBe(false);
    expect(wasPRPanelOffered("session-b")).toBe(true);
  });
});

describe("Agents panel presence storage", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("tracks automatic presence and per-session closure and removes them in task cleanup", () => {
    expect(getAgentsPanelAutoSession()).toBeNull();
    setAgentsPanelAutoSession("session-a");
    expect(getAgentsPanelAutoSession()).toBe("session-a");

    markAgentsPanelClosedByUser("session-a");
    markAgentsPanelClosedByUser("session-b");
    expect(wasAgentsPanelClosedByUser("session-a")).toBe(true);

    cleanupTaskStorage("task-a", ["session-a"]);
    expect(getAgentsPanelAutoSession()).toBeNull();
    expect(wasAgentsPanelClosedByUser("session-a")).toBe(false);
    expect(wasAgentsPanelClosedByUser("session-b")).toBe(true);

    clearAgentsPanelClosedByUser("session-b");
    expect(wasAgentsPanelClosedByUser("session-b")).toBe(false);
    clearAgentsPanelAutoSession();
  });
});

describe("global sidebar width storage", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("returns null when no width has been stored", () => {
    expect(getGlobalSidebarWidth()).toBeNull();
  });

  it("persists a width globally and reads it back (rounded)", () => {
    setGlobalSidebarWidth(412.6);
    expect(getGlobalSidebarWidth()).toBe(413);
  });

  it("ignores non-positive or non-finite widths", () => {
    setGlobalSidebarWidth(0);
    setGlobalSidebarWidth(-100);
    setGlobalSidebarWidth(Number.NaN);
    expect(getGlobalSidebarWidth()).toBeNull();
  });

  it("clears the stored width", () => {
    setGlobalSidebarWidth(320);
    clearGlobalSidebarWidth();
    expect(getGlobalSidebarWidth()).toBeNull();
  });

  it("is NOT removed by cleanupTaskStorage (it is global, not task-scoped)", () => {
    setGlobalSidebarWidth(320);
    cleanupTaskStorage("task-a", []);
    expect(getGlobalSidebarWidth()).toBe(320);
  });
});

describe("manual right width storage", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("keeps a rounded width scoped to its environment", () => {
    setManualRightWidth("env-a", 421.6);

    expect(getManualRightWidth("env-a")).toBe(422);
    expect(getManualRightWidth("env-b")).toBeNull();
  });

  it("ignores invalid widths and can clear a preference", () => {
    setManualRightWidth("env-a", 0);
    setManualRightWidth("env-a", Number.NaN);
    expect(getManualRightWidth("env-a")).toBeNull();

    setManualRightWidth("env-a", 320);
    clearManualRightWidth("env-a");
    expect(getManualRightWidth("env-a")).toBeNull();
  });

  it("cleans only the deleted task environments while preserving other widths", () => {
    setManualRightWidth("env-a", 320);
    setManualRightWidth("env-b", 420);

    cleanupTaskStorage("task-a", [], ["env-a"]);

    expect(getManualRightWidth("env-a")).toBeNull();
    expect(getManualRightWidth("env-b")).toBe(420);
  });
});

describe("dockview environment layout storage", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("reports whether an environment layout write reached session storage", () => {
    const layout = { panels: {} };
    expect(setEnvLayout("env-a", layout)).toBe(true);
    expect(getEnvLayout("env-a")).toEqual(layout);

    const setItem = vi.spyOn(window.sessionStorage, "setItem").mockImplementation(() => {
      throw new Error("storage unavailable");
    });
    try {
      expect(setEnvLayout("env-b", layout)).toBe(false);
    } finally {
      setItem.mockRestore();
    }
  });
});

describe("dockview layout profile storage", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("round-trips profile identity per environment", () => {
    setEnvLayoutProfile("env-a", { kind: "custom", id: "layout-copied-default" });

    expect(getEnvLayoutProfile("env-a")).toEqual({
      kind: "custom",
      id: "layout-copied-default",
    });
    expect(getEnvLayoutProfile("env-b")).toBeNull();
  });

  it("ignores malformed profile identity and supports explicit removal", () => {
    window.sessionStorage.setItem(
      "kandev.dockview.env-layout-profile-v1.env-a",
      JSON.stringify({ kind: "custom" }),
    );
    expect(getEnvLayoutProfile("env-a")).toBeNull();

    setEnvLayoutProfile("env-a", { kind: "built-in", id: "default" });
    removeEnvLayoutProfile("env-a");
    expect(getEnvLayoutProfile("env-a")).toBeNull();
  });

  it("cleans profile identity with the deleted environment", () => {
    setEnvLayoutProfile("env-a", { kind: "built-in", id: "default" });
    setEnvLayoutProfile("env-b", { kind: "custom", id: "other" });

    cleanupTaskStorage("task-a", [], ["env-a"]);

    expect(getEnvLayoutProfile("env-a")).toBeNull();
    expect(getEnvLayoutProfile("env-b")).toEqual({ kind: "custom", id: "other" });
  });
});

describe("task-scoped artifact notification storage", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("clears walkthrough last-seen state via cleanupTaskStorage", () => {
    window.localStorage.setItem(
      "kandev.walkthrough.lastSeenByTask",
      JSON.stringify({ "task-a": "2026-01-01T00:00:00Z", "task-b": "2026-01-02T00:00:00Z" }),
    );

    cleanupTaskStorage("task-a", []);

    expect(
      JSON.parse(window.localStorage.getItem("kandev.walkthrough.lastSeenByTask") ?? "{}"),
    ).toEqual({
      "task-b": "2026-01-02T00:00:00Z",
    });
  });
});

describe("open file tabs storage", () => {
  const sourcePath = "README.md";

  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("round-trips generic rendered preview state with the multi-repo repo subpath", () => {
    setOpenFileTabs("sess-1", [
      {
        path: sourcePath,
        name: "README.md",
        repo: "enrichment-commons",
        renderedPreview: true,
        pinned: true,
      },
    ]);

    expect(JSON.parse(window.sessionStorage.getItem("kandev.openFiles.sess-1") ?? "null")).toEqual([
      {
        path: sourcePath,
        name: "README.md",
        repo: "enrichment-commons",
        renderedPreview: true,
        pinned: true,
      },
    ]);
    const tabs = getOpenFileTabs("sess-1");
    expect(tabs).toHaveLength(1);
    expect(tabs[0]).toEqual({
      path: sourcePath,
      name: "README.md",
      repo: "enrichment-commons",
      renderedPreview: true,
      pinned: true,
    });
  });

  it("normalizes legacy Markdown preview state when reading session storage", () => {
    window.sessionStorage.setItem(
      "kandev.openFiles.sess-1",
      JSON.stringify([
        {
          path: "README.md",
          name: "README.md",
          markdownPreview: true,
          pinned: true,
        },
      ]),
    );

    expect(getOpenFileTabs("sess-1")).toEqual([
      {
        path: "README.md",
        name: "README.md",
        renderedPreview: true,
        pinned: true,
      },
    ]);
  });

  it("leaves repo undefined for single-repo tabs", () => {
    setOpenFileTabs("sess-1", [{ path: sourcePath, name: "foo.ts", pinned: true }]);
    expect(getOpenFileTabs("sess-1")[0].repo).toBeUndefined();
  });

  it("drops obsolete in-place preview state for HTML tabs", () => {
    setOpenFileTabs("sess-1", [
      { path: "reports/index.html", name: "index.html", renderedPreview: true, pinned: true },
    ]);

    expect(getOpenFileTabs("sess-1")[0]).toEqual({
      path: "reports/index.html",
      name: "index.html",
      pinned: true,
    });
  });
});

describe("chat draft attachment storage", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("does not persist file bytes while an upload is incomplete", () => {
    const file = new File(["pending"], "pending.txt", { type: "text/plain" });
    setChatDraftAttachments("session-a", [
      {
        id: "pending-file",
        file,
        data: "cGVuZGluZw==",
        mimeType: "text/plain",
        fileName: file.name,
        size: file.size,
        isImage: false,
      },
    ]);

    expect(getChatDraftAttachments("session-a")).toEqual([]);
  });

  it("normalizes invalid restored image delivery modes to prompt", () => {
    const restored = restoreAttachmentPreview({
      id: "att-1",
      data: "abc",
      mimeType: "image/png",
      fileName: "shot.png",
      size: 3,
      isImage: true,
      deliveryMode: "inline" as "prompt",
    });

    expect(restored.deliveryMode).toBe("prompt");
    expect(restored.preview).toBe("data:image/png;base64,abc");
  });

  it("normalizes invalid restored file delivery modes to path", () => {
    const restored = restoreAttachmentPreview({
      id: "att-2",
      data: "abc",
      mimeType: "application/pdf",
      fileName: "doc.pdf",
      size: 3,
      isImage: false,
      deliveryMode: "inline" as "path",
    });

    expect(restored.deliveryMode).toBe("path");
  });
});

describe("transcript auto-scroll storage", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
  });

  it("returns null for a session with no recorded preference", () => {
    expect(getStoredAutoScrollEnabled("session-a")).toBeNull();
  });

  it("persists the enabled preference per session and reads it back", () => {
    setStoredAutoScrollEnabled("session-a", false);

    expect(getStoredAutoScrollEnabled("session-a")).toBe(false);
    expect(getStoredAutoScrollEnabled("session-b")).toBeNull();
  });

  it("persists the last scrollTop per session and reads it back", () => {
    setStoredAutoScrollTop("session-a", 480);

    expect(getStoredAutoScrollTop("session-a")).toBe(480);
    expect(getStoredAutoScrollTop("session-b")).toBeNull();
  });

  it("clears both the enabled preference and scrollTop via cleanupTaskStorage", () => {
    setStoredAutoScrollEnabled("session-a", false);
    setStoredAutoScrollTop("session-a", 480);
    setStoredAutoScrollEnabled("session-b", false);
    setStoredAutoScrollTop("session-b", 200);

    cleanupTaskStorage("task-a", ["session-a"]);

    expect(getStoredAutoScrollEnabled("session-a")).toBeNull();
    expect(getStoredAutoScrollTop("session-a")).toBeNull();
    expect(getStoredAutoScrollEnabled("session-b")).toBe(false);
    expect(getStoredAutoScrollTop("session-b")).toBe(200);
  });
});

// @covers AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-004.2
describe("Storage notice dismissal storage", () => {
  beforeEach(() => window.sessionStorage.clear());

  it("isolates tasks and PR flags, removes deleted tasks, and resets with tab storage", () => {
    expect(wasStorageNoticeDismissed("task-a")).toBe(false);
    markStorageNoticeDismissed("task-a");
    expect(wasStorageNoticeDismissed("task-a")).toBe(true);
    expect(wasStorageNoticeDismissed("task-b")).toBe(false);
    expect(wasPRMergedBannerDismissed("task-a")).toBe(false);
    expect(wasPRClosedBannerDismissed("task-a")).toBe(false);
    markStorageNoticeDismissed("task-b");
    cleanupTaskStorage("task-a", []);
    expect(wasStorageNoticeDismissed("task-a")).toBe(false);
    expect(wasStorageNoticeDismissed("task-b")).toBe(true);
    window.sessionStorage.clear();
    expect(wasStorageNoticeDismissed("task-b")).toBe(false);
  });
});
