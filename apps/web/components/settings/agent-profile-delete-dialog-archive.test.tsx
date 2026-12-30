import { afterEach, describe, it, expect, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { useState } from "react";
import { StateProvider } from "@/components/state-provider";
import type { AgentProfileDeleteConflict } from "@/lib/types/agent-profile-errors";
import {
  ARCHIVE_LABEL,
  PROFILE_NAME,
  TASK_ONE_ID,
  TASK_TWO_ID,
  renderConflictDialog,
} from "./agent-profile-delete-dialog.test-helpers";
import { AgentProfileDeleteConflictDialog } from "./agent-profile-delete-dialog";

const ARIA_CHECKED_ATTRIBUTE = "aria-checked";

afterEach(() => {
  cleanup();
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 1024 });
});

const ARCHIVE_TASK_CONFLICT: AgentProfileDeleteConflict = {
  activeSessions: [
    {
      task_id: TASK_ONE_ID,
      task_title: "Live task",
      is_ephemeral: false,
      session_state: "RUNNING",
    },
    {
      task_id: TASK_TWO_ID,
      task_title: "Starting task",
      is_ephemeral: false,
      session_state: "STARTING",
    },
  ],
  watchers: [],
  routingTiers: [],
  automations: [],
};

describe("AgentProfileDeleteConflictDialog archive confirmation", () => {
  it("starts unchecked and prevents Radix from closing before the handler completes", () => {
    const onConfirm = vi.fn(() => new Promise<void>(() => {}));
    const onOpenChange = vi.fn();
    renderConflictDialog(ARCHIVE_TASK_CONFLICT, [], onConfirm, PROFILE_NAME, { onOpenChange });

    const checkbox = screen.getByRole("checkbox", { name: ARCHIVE_LABEL });
    expect(checkbox.getAttribute(ARIA_CHECKED_ATTRIBUTE)).toBe("false");
    fireEvent.click(checkbox);

    expect(checkbox.getAttribute(ARIA_CHECKED_ATTRIBUTE)).toBe("true");
    expect(screen.getByText("2 tasks are running. Archiving will stop them.")).toBeTruthy();
    const confirm = screen.getByRole("button", {
      name: "Archive 2 tasks and delete profile",
    });
    fireEvent.click(confirm);

    expect(onConfirm).toHaveBeenCalledWith(true);
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
    expect(screen.getByTestId("agent-profile-delete-conflict-dialog")).toBeTruthy();
  });
});

describe("AgentProfileDeleteConflictDialog archive progress", () => {
  it("keeps controls disabled and ignores Escape while an archive is running", () => {
    const onOpenChange = vi.fn();
    renderConflictDialog(ARCHIVE_TASK_CONFLICT, [], vi.fn(), PROFILE_NAME, {
      isBusy: true,
      archiveProgress: { current: 1, total: 1 },
      onOpenChange,
    });

    const dialog = screen.getByTestId("agent-profile-delete-conflict-dialog");
    expect(screen.getByRole("status").textContent).toContain("Archiving task 1 of 1");
    expect(screen.getByRole("checkbox", { name: ARCHIVE_LABEL }).hasAttribute("disabled")).toBe(
      true,
    );
    expect(within(dialog).getByRole("button", { name: "Cancel" }).hasAttribute("disabled")).toBe(
      true,
    );
    expect(
      within(dialog).getByRole("button", { name: "Delete anyway" }).hasAttribute("disabled"),
    ).toBe(true);
    fireEvent.keyDown(document, { key: "Escape" });
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
    expect(dialog).toBeTruthy();
  });
});

describe("AgentProfileDeleteConflictDialog archive reopening", () => {
  it("resets the archive option when a closed conflict is opened again", () => {
    function Harness() {
      const [conflict, setConflict] = useState<AgentProfileDeleteConflict | null>(
        ARCHIVE_TASK_CONFLICT,
      );
      return (
        <>
          <button
            type="button"
            data-testid="reopen-profile-conflict"
            onClick={() => setConflict(ARCHIVE_TASK_CONFLICT)}
          >
            Reopen conflict
          </button>
          <StateProvider initialState={{}}>
            <AgentProfileDeleteConflictDialog
              conflict={conflict}
              profileName={PROFILE_NAME}
              onOpenChange={(open) => {
                if (!open) setConflict(null);
              }}
              onConfirm={() => {}}
            />
          </StateProvider>
        </>
      );
    }

    render(<Harness />);
    const checkbox = screen.getByRole("checkbox", { name: ARCHIVE_LABEL });
    fireEvent.click(checkbox);
    expect(checkbox.getAttribute(ARIA_CHECKED_ATTRIBUTE)).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    fireEvent.click(screen.getByTestId("reopen-profile-conflict"));
    expect(
      screen.getByRole("checkbox", { name: ARCHIVE_LABEL }).getAttribute(ARIA_CHECKED_ATTRIBUTE),
    ).toBe("false");
  });
});

describe("AgentProfileDeleteConflictDialog archive failure", () => {
  it("shows archive failure details while leaving the option available", () => {
    renderConflictDialog(ARCHIVE_TASK_CONFLICT, [], vi.fn(), PROFILE_NAME, {
      failedTaskIds: [TASK_ONE_ID],
    });

    expect(screen.getByRole("alert").textContent).toBe(
      "1 task could not be archived. The profile was not deleted.",
    );
    expect(screen.getByTestId("profile-conflict-archive-failure").textContent).toBe(
      "Could not archive",
    );
    expect(screen.getByRole("checkbox", { name: ARCHIVE_LABEL })).toBeTruthy();
  });
});

describe("AgentProfileDeleteConflictDialog layout", () => {
  it("keeps conflict details scrollable and decisions outside the scroll region", () => {
    renderConflictDialog({
      activeSessions: [{ task_id: "t1", task_title: "Live task", is_ephemeral: false }],
      watchers: [],
      routingTiers: [],
      automations: [],
    });

    const dialog = screen.getByTestId("agent-profile-delete-conflict-dialog");
    const body = screen.getByTestId("agent-profile-delete-conflict-body");
    const footer = screen.getByTestId("agent-profile-delete-conflict-footer");

    expect(dialog.getAttribute("data-layout")).toBe("contained");
    expect(dialog.contains(body)).toBe(true);
    expect(body.contains(footer)).toBe(false);
    expect(within(footer).getByRole("button", { name: "Cancel" })).toBeTruthy();
  });

  // @covers AC-UI-SURFACE-TEXT-HIERARCHY-001.2, AC-UI-SURFACE-TEXT-HIERARCHY-001.3
  it("keeps long conflict labels in one left-aligned semantic description", () => {
    const longTaskTitle = `Profile task ${"x".repeat(320)}`;
    renderConflictDialog({
      activeSessions: [{ task_id: "long-task", task_title: longTaskTitle, is_ephemeral: false }],
      watchers: [],
      routingTiers: [],
      automations: [],
    });

    const body = screen.getByTestId("agent-profile-delete-conflict-body");
    expect(body.className).toContain("min-w-0");
    expect(body.className).toContain("text-left");
    expect(body.className).toContain("space-y-2");
    const directParagraphs = body.querySelectorAll(":scope > p");
    expect(directParagraphs).toHaveLength(1);

    const taskItem = screen.getByText(longTaskTitle);
    expect(taskItem.closest("li")).not.toBeNull();
    expect(taskItem.className).toContain("break-words");
  });
});
