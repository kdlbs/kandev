import { expect, type Locator, type Page } from "@playwright/test";

type ActionGeometry = {
  left: number;
  right: number;
  width: number;
  height: number;
  center: { x: number; y: number };
  contentFits: boolean;
  centerReceivesPointer: boolean;
};

export type CommandActionsGeometry = {
  left: number;
  right: number;
  width: number;
  innerWidth: number;
  contentWidth: number;
  show: ActionGeometry;
  copy: ActionGeometry;
};

export async function moveWorkloadPanelToRightDock(page: Page, panelId: string, workId: string) {
  await page.evaluate((id) => {
    type Panel = {
      group: unknown;
      api: { moveTo(options: { group: unknown; position: "center" }): void };
    };
    type DockApi = {
      getPanel(id: string): Panel | undefined;
      addPanel(options: {
        id: string;
        component: string;
        title: string;
        position: { referencePanel: string; direction: "right" };
      }): void;
    };
    const api = (window as Window & { __dockviewApi__?: DockApi }).__dockviewApi__;
    if (!api?.getPanel(id)) throw new Error("The workload detail panel must be open");
    if (!api.getPanel("files")) {
      api.addPanel({
        id: "files",
        component: "files",
        title: "Files",
        position: { referencePanel: id, direction: "right" },
      });
    }
    const files = api.getPanel("files");
    if (!files) throw new Error("The right split did not open");
    api.getPanel(id)!.api.moveTo({ group: files.group, position: "center" });
  }, panelId);

  await page.locator(`.dv-tab:has([data-workload-id="${workId}"])`).click();
}

export async function measureCommandActions(detail: Locator): Promise<CommandActionsGeometry> {
  return detail.evaluate((panel) => {
    const scroll = panel.querySelector<HTMLElement>(
      '[data-testid="background-work-detail-scroll"]',
    )!;
    const pane = scroll.getBoundingClientRect();
    const describe = (testId: string) => {
      const element = panel.querySelector<HTMLElement>(`[data-testid="${testId}"]`)!;
      const box = element.getBoundingClientRect();
      const target = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
      return {
        left: box.left,
        right: box.right,
        width: box.width,
        height: box.height,
        center: { x: box.x + box.width / 2, y: box.y + box.height / 2 },
        contentFits: element.scrollWidth <= element.clientWidth,
        centerReceivesPointer: target !== null && element.contains(target),
      };
    };

    return {
      left: pane.left,
      right: pane.right,
      width: pane.width,
      innerWidth: scroll.clientWidth,
      contentWidth: scroll.scrollWidth,
      show: describe("background-work-command-toggle"),
      copy: describe("background-work-copy-command"),
    };
  });
}

/** Checks an English page's start against the browser's own formatter. */
export async function expectStartTime(scope: Locator, startedAt: string) {
  const time = scope.getByTestId("background-work-started-at");
  await expect(time).toHaveCount(1);
  await expect(time).toBeVisible();
  await expect(time).toHaveAttribute("datetime", new Date(startedAt).toISOString());
  const date = await scope
    .page()
    .evaluate(
      (value) =>
        new Intl.DateTimeFormat("en", { dateStyle: "medium", timeStyle: "short" }).format(
          new Date(value),
        ),
      startedAt,
    );
  await expect(time).toHaveText(`Started ${date}`);
}

/** Elapsed seconds shown by an open detail view. */
export async function readElapsedSeconds(detail: Locator): Promise<number> {
  const text = await detail.getByTestId("background-work-elapsed").innerText();
  const match = /^Elapsed (?:(\d+)h )?(?:(\d+)m )?(\d+)s$/.exec(text);
  if (!match) throw new Error(`Unexpected elapsed time: ${text}`);
  const [, hours = "0", minutes = "0", seconds = "0"] = match;
  return Number(hours) * 3600 + Number(minutes) * 60 + Number(seconds);
}
