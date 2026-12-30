import { describe, it, expect, afterEach, vi } from "vitest";
import { fireEvent, render, screen, cleanup, waitFor, within } from "@testing-library/react";
import { useRef, useState } from "react";

import { linkToTask } from "@/lib/links";
import {
  ARCHIVE_LABEL,
  PROFILE_NAME,
  renderConflictDialog,
} from "./agent-profile-delete-dialog.test-helpers";
import type { AgentProfileDeleteConflict } from "@/lib/types/agent-profile-errors";
import {
  AgentProfileDeleteConfirmation,
  AgentProfileDisableConflictDialog,
} from "./agent-profile-delete-dialog";

afterEach(() => {
  cleanup();
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 1024 });
});

function renderLocalConfirmation(
  isFinePointer: boolean,
  onConfirm: () => void | Promise<void> = () => {},
) {
  function Harness() {
    const [open, setOpen] = useState(true);
    const anchorRef = useRef<HTMLButtonElement>(null);
    const close = () => setOpen(false);
    return (
      <>
        <button ref={anchorRef} type="button" data-testid="profile-delete-trigger">
          Delete
        </button>
        <AgentProfileDeleteConfirmation
          profileId="profile-1"
          profileName={PROFILE_NAME}
          open={open}
          isFinePointer={isFinePointer}
          anchorRef={anchorRef}
          onOpenChange={setOpen}
          onCancel={close}
          onConfirm={onConfirm}
        />
      </>
    );
  }

  return render(<Harness />);
}

describe("AgentProfileDeleteConfirmation", () => {
  it("names the phone target and restores the original trigger on Cancel", async () => {
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 });
    const onConfirm = vi.fn();
    renderLocalConfirmation(false, onConfirm);
    const sheet = screen.getByRole("dialog", { name: "Delete agent profile?" });
    expect(sheet.getAttribute("data-slot")).toBe("drawer-content");
    expect(within(sheet).getByText(PROFILE_NAME, { selector: "p" })).toBeTruthy();
    fireEvent.click(within(sheet).getByRole("button", { name: "Cancel" }));
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByTestId("profile-delete-trigger")),
    );
    expect(onConfirm).not.toHaveBeenCalled();
  });
  it("uses touch-sized inline actions on coarse pointers and cancels without mutating", async () => {
    const onConfirm = vi.fn();
    renderLocalConfirmation(false, onConfirm);

    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole("button", { name: "Cancel" })),
    );
    expect(screen.getByTestId("agent-profile-delete-inline-confirmation")).toBeTruthy();
    const inlineConfirmation = screen.getByTestId("agent-profile-delete-inline-confirmation");
    expect(within(inlineConfirmation).getByRole("button", { name: "Delete" }).className).toContain(
      "h-11",
    );

    fireEvent.click(within(inlineConfirmation).getByRole("button", { name: "Cancel" }));

    expect(onConfirm).not.toHaveBeenCalled();
    expect(screen.queryByTestId("agent-profile-delete-inline-confirmation")).toBeNull();
  });

  it("uses a non-modal fine-pointer popover and confirms exactly once after closing", async () => {
    let shellClosed = false;
    const onConfirm = vi.fn(() => {
      shellClosed = screen.queryByTestId("agent-profile-delete-confirm-popover") === null;
    });
    renderLocalConfirmation(true, onConfirm);

    const popover = screen.getByTestId("agent-profile-delete-confirm-popover");
    expect(popover).toBeTruthy();
    expect(screen.queryByRole("alertdialog")).toBeNull();

    fireEvent.click(within(popover).getByRole("button", { name: "Delete" }));

    await waitFor(() => expect(onConfirm).toHaveBeenCalledTimes(1));
    expect(shellClosed).toBe(true);
  });
});

const DYNAMIC_PROFILE_REFERENCE = { id: "dyn-1", name: "Balanced selector" };

describe("AgentProfileDisableConflictDialog", () => {
  it("lists dynamic profiles that block disabling and confirms", () => {
    const onConfirm = vi.fn();
    render(
      <AgentProfileDisableConflictDialog
        agents={[]}
        dynamicProfiles={[DYNAMIC_PROFILE_REFERENCE]}
        onCancel={() => {}}
        onConfirm={onConfirm}
      />,
    );

    const section = screen.getByTestId("disable-conflict-dynamic-profiles");
    expect(within(section).getByText(DYNAMIC_PROFILE_REFERENCE.name)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Disable profile" }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it("lists utility agents and dynamic profiles together before confirmation", () => {
    render(
      <AgentProfileDisableConflictDialog
        agents={[{ id: "utility-1", name: "Commit message" }]}
        dynamicProfiles={[DYNAMIC_PROFILE_REFERENCE]}
        onCancel={() => {}}
        onConfirm={() => {}}
      />,
    );

    const dialog = screen.getByRole("alertdialog");
    expect(within(dialog).getByText("Commit message")).toBeTruthy();
    expect(within(dialog).getByText(DYNAMIC_PROFILE_REFERENCE.name)).toBeTruthy();
  });
});

describe("AgentProfileDeleteConflictDialog", () => {
  // An automation is configuration, not a session: nothing is running, so it
  // never reaches activeSessions. Before this was rendered, an automation-only
  // conflict popped a dialog that listed nothing at all and then offered
  // "Delete anyway".
  it("names the automations on an automation-only conflict", () => {
    renderConflictDialog({
      activeSessions: [],
      watchers: [],
      routingTiers: [],
      automations: [{ id: "auto-1", name: "Nightly dependency sweep", workspace_id: "ws-1" }],
    });

    expect(screen.getByTestId("delete-conflict-automations")).toBeTruthy();
    screen.getByText("Nightly dependency sweep");
  });

  it("renders the watcher list grouped by kind on a watcher-only conflict", () => {
    renderConflictDialog({
      activeSessions: [],
      watchers: [
        { id: "linear-w1", kind: "linear", label: "team ENG" },
        { id: "linear-w2", kind: "linear", label: "team WEB" },
        { id: "github-w1", kind: "github_issue", label: "kdlbs/kandev" },
      ],
      routingTiers: [],
      automations: [],
    });

    // Watcher group headings render the human-friendly kind label, and
    // each watcher's label string appears once. Critically: the dialog
    // pops even with no active sessions — this is the bug class the
    // backend self-heal pre-flight fix would have left unaddressed
    // without the frontend wiring.
    expect(screen.getByText(/Watchers \(will be disabled\)/)).toBeTruthy();
    expect(screen.getByText(/Linear:/)).toBeTruthy();
    expect(screen.getByText(/GitHub Issues:/)).toBeTruthy();
    expect(screen.getByText(/team ENG/)).toBeTruthy();
    expect(screen.getByText(/team WEB/)).toBeTruthy();
    expect(screen.getByText(/kdlbs\/kandev/)).toBeTruthy();
  });

  it("does not render the watchers section when the conflict is sessions-only", () => {
    renderConflictDialog({
      activeSessions: [{ task_id: "t1", task_title: "Live task", is_ephemeral: false }],
      watchers: [],
      routingTiers: [],
      automations: [],
    });

    expect(screen.getByText(/Tasks:/)).toBeTruthy();
    expect(screen.getByText("Live task")).toBeTruthy();
    expect(screen.getByText(/1 task still uses this profile/)).toBeTruthy();
    expect(screen.queryByText(/These sessions will no longer/)).toBeNull();
    expect(screen.queryByText(/Watchers \(will be disabled\)/)).toBeNull();
  });

  it("renders both sections when sessions and watchers coexist", () => {
    renderConflictDialog({
      activeSessions: [{ task_id: "t1", task_title: "Live task", is_ephemeral: false }],
      watchers: [{ id: "jira-w1", kind: "jira", label: "project = ENG" }],
      routingTiers: [],
      automations: [],
    });

    expect(screen.getByText("Live task")).toBeTruthy();
    expect(screen.getByText(/Jira:/)).toBeTruthy();
    expect(screen.getByText(/project = ENG/)).toBeTruthy();
    expect(
      screen.getByText("This profile is currently in use. Deleting it will affect the following:"),
    ).toBeTruthy();
    expect(screen.getByText(/These sessions will no longer/)).toBeTruthy();
  });

  it("renders tier mappings as a hard blocker", () => {
    renderConflictDialog({
      activeSessions: [],
      watchers: [],
      routingTiers: [{ workspace_id: "ws-1", provider_id: "codex-acp", tier: "balanced" }],
      automations: [],
    });

    expect(screen.getByText(`Cannot delete "${PROFILE_NAME}"`)).toBeTruthy();
    expect(screen.getByText(/Workspace tier mappings:/)).toBeTruthy();
    expect(
      screen.getByText((_content, element) =>
        Boolean(
          element?.tagName === "LI" &&
          element.textContent?.includes(
            "Balanced tier in Office Workspace (ws-1) for Codex (codex-acp)",
          ),
        ),
      ),
    ).toBeTruthy();
    expect(screen.queryByText(/Delete anyway/)).toBeNull();
    expect(screen.queryByRole("checkbox", { name: ARCHIVE_LABEL })).toBeNull();
  });
});

describe("AgentProfileDeleteConflictDialog watcher labels", () => {
  // The watcher `kind` is the wire enum and its label is a catalog key, so a
  // renamed key or a dropped entry must fail here rather than silently render
  // the raw enum value to the user.
  it("resolves every known watcher kind to its label, and echoes an unknown one", () => {
    renderConflictDialog({
      activeSessions: [],
      watchers: [
        { id: "w1", kind: "linear", label: "team ENG" },
        { id: "w2", kind: "jira", label: "project = ENG" },
        { id: "w3", kind: "github_issue", label: "kdlbs/kandev" },
        { id: "w4", kind: "github_review", label: "kdlbs/kandev PRs" },
        // A kind the frontend does not know yet — the raw value is echoed
        // rather than rendering an empty label.
        { id: "w5", kind: "sentry" as never, label: "proj/backend" },
      ],
      routingTiers: [],
      automations: [],
    });

    expect(screen.getByText(/Linear:/)).toBeTruthy();
    expect(screen.getByText(/Jira:/)).toBeTruthy();
    expect(screen.getByText(/GitHub Issues:/)).toBeTruthy();
    expect(screen.getByText(/GitHub PR Reviews:/)).toBeTruthy();
    expect(screen.getByText(/sentry:/)).toBeTruthy();
  });

  it("does not render the dialog when conflict is null", () => {
    renderConflictDialog(null);

    expect(screen.queryByText(/Delete agent profile/i)).toBeNull();
  });
});

describe("AgentProfileDeleteConflictDialog dynamic profiles", () => {
  it("names live dynamic profiles and offers Delete anyway", () => {
    const onConfirm = vi.fn();
    renderConflictDialog(
      {
        activeSessions: [],
        watchers: [],
        routingTiers: [],
        automations: [],
        dynamicProfiles: [DYNAMIC_PROFILE_REFERENCE],
      },
      [],
      onConfirm,
    );

    const section = screen.getByTestId("profile-conflict-dynamic-profiles");
    expect(within(section).getByText(DYNAMIC_PROFILE_REFERENCE.name)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Delete anyway" }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });
});

describe("AgentProfileDeleteConflictDialog workspace groups", () => {
  it("groups tasks and quick chats under workspace headings", () => {
    renderConflictDialog({
      activeSessions: [
        {
          task_id: "t1",
          task_title: "Fix login",
          is_ephemeral: false,
          workspace_id: "ws-b",
          workspace_name: "Backend",
        },
        {
          task_id: "t2",
          task_title: "Billing page",
          is_ephemeral: false,
          workspace_id: "ws-f",
          workspace_name: "Frontend",
        },
        {
          task_id: "q1",
          task_title: "Quick question",
          is_ephemeral: true,
          workspace_id: "ws-b",
          workspace_name: "Backend",
        },
      ],
      watchers: [],
      routingTiers: [],
      automations: [],
    });

    const groups = screen.getAllByTestId("profile-conflict-workspace-group");
    expect(
      groups.map((g) => [
        within(g).getByRole("heading", { level: 3 }).textContent,
        within(g)
          .getAllByRole("listitem")
          .map((li) => li.textContent),
      ]),
    ).toEqual([
      ["Backend", ["Fix login"]],
      ["Frontend", ["Billing page"]],
      ["Backend", ["Quick question"]],
    ]);
  });

  it("sorts groups by the workspace name shown, not the raw response name", () => {
    renderConflictDialog(
      {
        activeSessions: [
          // ws-z has no response name, so its label resolves from the store
          // ("Backend") before ordering; ws-f carries its own name.
          { task_id: "t1", task_title: "Zeta task", is_ephemeral: false, workspace_id: "ws-z" },
          {
            task_id: "t2",
            task_title: "Frontend task",
            is_ephemeral: false,
            workspace_id: "ws-f",
            workspace_name: "Frontend",
          },
        ],
        watchers: [],
        routingTiers: [],
        automations: [],
      },
      [{ id: "ws-z", name: "Backend" }],
    );

    const names = screen.getAllByRole("heading", { level: 3 }).map((el) => el.textContent);
    expect(names).toEqual(["Backend", "Frontend"]);
  });

  it("falls back to the store workspace name, then Unknown workspace", () => {
    renderConflictDialog({
      activeSessions: [
        { task_id: "t1", task_title: "Known by store", is_ephemeral: false, workspace_id: "ws-1" },
        {
          task_id: "t2",
          task_title: "Orphan",
          is_ephemeral: false,
          workspace_id: "ws-gone",
          workspace_name: "",
        },
      ],
      watchers: [],
      routingTiers: [],
      automations: [],
    });

    const names = screen
      .getAllByTestId("profile-conflict-workspace-name")
      .map((el) => el.textContent);
    expect(names).toEqual(["Office Workspace", "Unknown workspace"]);
  });
});

describe("AgentProfileDeleteConflictDialog task activity", () => {
  it("links task rows and shows available activity while keeping missing facts optional", () => {
    const currentYear = new Date().getFullYear();
    const currentYearDate = `${currentYear}-09-21T09:00:00Z`;
    const previousYearDate = `${currentYear - 1}-09-25T09:00:00Z`;
    const activeSessions = [
      {
        task_id: "task/running",
        task_title: "Live task",
        is_ephemeral: false,
        session_state: "RUNNING",
        last_active_at: currentYearDate,
      },
      {
        task_id: "task/starting",
        task_title: "Starting task",
        is_ephemeral: false,
        session_state: "STARTING",
        last_active_at: currentYearDate,
      },
      {
        task_id: "task/waiting",
        task_title: "Waiting task",
        is_ephemeral: false,
        session_state: "WAITING_FOR_INPUT",
        last_active_at: currentYearDate,
      },
      {
        task_id: "task/older-year",
        task_title: "Older year task",
        is_ephemeral: false,
        session_state: "WAITING_FOR_INPUT",
        last_active_at: previousYearDate,
      },
      { task_id: "task/old", task_title: "Older backend task", is_ephemeral: false },
      {
        task_id: "task/invalid-date",
        task_title: "Invalid date task",
        is_ephemeral: false,
        last_active_at: "2026-02-30T09:00:00Z",
      },
    ] as unknown as AgentProfileDeleteConflict["activeSessions"];
    renderConflictDialog({ activeSessions, watchers: [], routingTiers: [], automations: [] });

    const runningLink = screen.getByRole("link", { name: /Live task/ });
    expect(runningLink.getAttribute("href")).toBe(linkToTask("task/running"));
    expect(runningLink.getAttribute("target")).toBe("_blank");
    expect(runningLink.getAttribute("rel")).toContain("noopener");
    expect(within(runningLink).getByText("Running")).toBeTruthy();
    expect(within(runningLink).queryByText(/Last active/)).toBeNull();

    const startingLink = screen.getByRole("link", { name: /Starting task/ });
    expect(within(startingLink).getByText("Starting")).toBeTruthy();
    expect(within(startingLink).queryByText(/Last active/)).toBeNull();

    const waitingLink = screen.getByRole("link", { name: /Waiting task/ });
    expect(within(waitingLink).getByText("Waiting for input")).toBeTruthy();
    expect(within(waitingLink).getByText(/Last active/).textContent).toContain("21");
    expect(within(waitingLink).getByText(/Last active/).textContent).not.toContain(
      `${currentYear}`,
    );

    const olderYearLink = screen.getByRole("link", { name: /Older year task/ });
    expect(within(olderYearLink).getByText(/Last active/).textContent).toContain(
      `${currentYear - 1}`,
    );

    const olderLink = screen.getByRole("link", { name: "Older backend task" });
    expect(within(olderLink).queryByText(/Last active/)).toBeNull();
    const invalidDateLink = screen.getByRole("link", { name: "Invalid date task" });
    expect(within(invalidDateLink).queryByText(/Last active/)).toBeNull();
    fireEvent.click(runningLink);
    expect(screen.getByTestId("agent-profile-delete-conflict-dialog")).toBeTruthy();
  });
});
