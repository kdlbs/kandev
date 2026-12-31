import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import { TaskSwitcher, type TaskSwitcherItem, type TaskSwitcherProps } from "./task-switcher";

const device = vi.hoisted(() => ({ isMobile: false, isFinePointer: true }));
vi.mock("@/hooks/use-responsive-breakpoint", async (load) => {
  const actual = await load<typeof import("@/hooks/use-responsive-breakpoint")>();
  return {
    ...actual,
    useResponsiveBreakpoint: () => ({ ...actual.getCurrentResponsiveBreakpoint(), ...device }),
  };
});

const PHONE = { isMobile: true, isFinePointer: false };
const TABLET = { isMobile: false, isFinePointer: false };
const MENU_TEST_ID = "task-menu-repositories";
const REPOSITORIES = ["cloud-app", "cloud-api", "cloud-web"];
const TASK: TaskSwitcherItem = {
  id: "task-1",
  title: "Add the export button",
  state: "IN_PROGRESS",
  repositoryPath: "cloud-app",
  repositories: REPOSITORIES,
};

beforeEach(() => Object.assign(device, { isMobile: false, isFinePointer: true }));
afterEach(() => cleanup());

async function openMenu(
  task: TaskSwitcherItem,
  {
    groupKey = "none",
    ...props
  }: Partial<TaskSwitcherProps> & { groupKey?: TaskSwitcherProps["grouped"]["groupKey"] } = {},
) {
  render(
    <StateProvider>
      <ToastProvider>
        <TooltipProvider>
          <TaskSwitcher
            grouped={{
              groups: [{ key: "all", label: "All", tasks: [task] }],
              subTasksByParentId: new Map(),
              groupKey,
            }}
            activeTaskId={null}
            selectedTaskId={null}
            unreadMessagesEnabled={false}
            unreadDotHideDelayMs={0}
            displayedSessionId={null}
            onSelectTask={vi.fn()}
            onDeleteTask={vi.fn()}
            {...props}
          />
        </TooltipProvider>
      </ToastProvider>
    </StateProvider>,
  );
  fireEvent.contextMenu(screen.getByTestId("sidebar-task-item"));
  await screen.findByText("Delete");
}

function menuNames() {
  return [...screen.getByTestId(MENU_TEST_ID).querySelectorAll("li")].map(
    (line) => line.textContent,
  );
}

// @covers AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.20
describe("repository names in the task menu", () => {
  it.each([
    ["phone", PHONE],
    ["tablet", TABLET],
  ])("lists every name on a %s", async (_name, setup) => {
    Object.assign(device, setup);
    await openMenu(TASK);
    expect(menuNames()).toEqual(REPOSITORIES);
  });

  it("lists them for an archived task", async () => {
    Object.assign(device, PHONE);
    await openMenu({ ...TASK, isArchived: true });
    expect(menuNames()).toEqual(REPOSITORIES);
  });

  it("leaves the menu alone where the row can be hovered", async () => {
    await openMenu(TASK);
    expect(screen.queryByTestId(MENU_TEST_ID)).toBeNull();
  });

  it("leaves the menu alone for one repository", async () => {
    Object.assign(device, PHONE);
    await openMenu({ ...TASK, repositories: ["cloud-app"] });
    expect(screen.queryByTestId(MENU_TEST_ID)).toBeNull();
  });

  it("leaves the menu alone when the list is grouped by repository", async () => {
    Object.assign(device, PHONE);
    await openMenu(TASK, { groupKey: "repository" });
    expect(screen.queryByTestId(MENU_TEST_ID)).toBeNull();
  });

  it("leaves the menu alone when the view hides the repository", async () => {
    Object.assign(device, PHONE);
    await openMenu(TASK, {
      taskRowPresentation: {
        detailsEnabled: true,
        detailOrder: ["relative_time", "repository", "pull_request_number"],
        visibleDetails: ["relative_time"],
        trailing: "none",
      },
    });
    expect(screen.queryByTestId(MENU_TEST_ID)).toBeNull();
  });
});
