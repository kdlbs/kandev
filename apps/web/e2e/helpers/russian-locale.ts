import type { Page } from "@playwright/test";
import { expect, test } from "../fixtures/test-base";
import { KanbanPage } from "../pages/kanban-page";
import { MobileKanbanPage } from "../pages/mobile-kanban-page";
import { SessionPage } from "../pages/session-page";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import { LONG_STARTUP_TIMINGS } from "./startup-timing-fixture";

export const APPEARANCE_URL = "/settings/preferences/appearance";
const RU_CHUNK = /\/assets\/i18n-ru-[^/]+\.js$/;
const LANGUAGE = "Язык интерфейса";
type Surface = "desktop" | "phone";

export async function setLocaleViewport(page: Page, surface: Surface) {
  const phone = surface === "phone";
  await page.setViewportSize(phone ? { width: 390, height: 844 } : { width: 1440, height: 900 });
  await page.emulateMedia({ colorScheme: phone ? "dark" : "light" });
}

async function expectLanguage(page: Page, locale: "en" | "ru", label: string) {
  await expect(page.locator("html")).toHaveAttribute("lang", locale);
  const select = page.locator("#language-select");
  await expect(select).toHaveAccessibleName(label);
  await expect(select).toHaveText(locale === "ru" ? "Русский" : "English");
  await select.evaluate((el) => el.scrollIntoView({ block: "center" }));
  await expect(select).toBeInViewport({ ratio: 1 });
  const target = await select.evaluate((el) => {
    const rect = el.getBoundingClientRect();
    const center = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
    return {
      reachable: el.contains(center),
      height: rect.height,
      touch: matchMedia("(pointer: coarse)").matches,
    };
  });
  expect(target.reachable).toBe(true);
  if (target.touch) expect(target.height).toBeGreaterThanOrEqual(44);
  await expect(page.locator("body")).not.toContainText(/\b(?:settings|sidebar|common):[a-zA-Z]/);
  await assertNoDocumentHorizontalOverflow(page, label);
  return select;
}

async function localeCookie(page: Page) {
  return (await page.context().cookies()).find((cookie) => cookie.name === "kandev_locale")?.value;
}

async function chooseLanguage(page: Page, surface: Surface, locale: "ru" | "en") {
  const select = page.locator("#language-select");
  const before = await page.evaluate(() => performance.timeOrigin);
  if (surface === "phone") await select.tap();
  else await select.press("Enter");
  const list = page.getByRole("listbox");
  const pseudo = list.getByRole("option", { name: "Pseudo (QA)" });
  await expect(pseudo).toHaveCount(1);
  const option = list.getByRole("option", {
    name: locale === "ru" ? "Русский" : "English",
    exact: true,
  });
  if (surface === "phone") {
    await option.tap();
  } else {
    if (locale === "ru") {
      await page.keyboard.press("End");
      await expect(pseudo).toBeFocused();
      await page.keyboard.press("ArrowUp");
    } else {
      await page.keyboard.press("Home");
    }
    await expect(option).toBeFocused();
    await page.keyboard.press("Enter");
  }
  await expectLanguage(page, locale, locale === "ru" ? LANGUAGE : "Display language");
  await expect(select).toBeFocused();
  expect(await localeCookie(page)).toBe(locale);
  expect(await page.evaluate(() => performance.timeOrigin)).toBe(before);
}

export function testRussianSwitcher(surface: Surface) {
  // @covers AC-PLATFORM-I18N-001.4 AC-PLATFORM-I18N-001.12 AC-PLATFORM-I18N-001.16
  test("switches to Russian and back without changing a task or its workflow step", async ({
    testPage: page,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await setLocaleViewport(page, surface);
    const title = "Fix API #7 · Проверить ответ";
    const stepName = "Review · Этап QA";
    const step = await apiClient.createWorkflowStep(seedData.workflowId, stepName, 0);
    try {
      const task = await apiClient.createTask(seedData.workspaceId, title, {
        workflow_id: seedData.workflowId,
        workflow_step_id: step.id,
        repository_ids: [seedData.repositoryId],
      });
      try {
        const chunks: string[] = [];
        page.on("request", (req) => {
          if (RU_CHUNK.test(req.url())) chunks.push(req.url());
        });
        await page.goto(APPEARANCE_URL);
        await expectLanguage(page, "en", "Display language");
        expect(chunks).toHaveLength(0);
        await chooseLanguage(page, surface, "ru");
        expect(chunks).toHaveLength(1);
        await prCapture.screenshot("ru-selected", { caption: "Russian selected in Appearance" });
        await page.reload();
        await expectLanguage(page, "ru", LANGUAGE);
        await prCapture.screenshot("ru-reload", { caption: "Saved Russian language after reload" });

        const board = new KanbanPage(page);
        await board.goto(seedData.workflowId);
        if (surface === "phone") {
          const mobile = new MobileKanbanPage(page);
          await mobile.boardNavigator.tap();
          const drawer = page.getByTestId("mobile-board-navigator-drawer");
          const tab = drawer.locator('[data-testid^="column-tab-"]').filter({ hasText: stepName });
          await expect(tab).toHaveCount(1);
          await tab.tap();
          await expect(drawer).toBeHidden();
          await expect(mobile.boardNavigator).toContainText(stepName);
        } else {
          await expect(board.columnByStepId(step.id)).toContainText(stepName);
        }
        const card = board.taskCard(task.id);
        await expect(card).toHaveCount(1);
        await expect(card).toBeInViewport();
        await expect(card.getByTestId("task-card-title")).toHaveText(title);
        await prCapture.screenshot("ru-board", {
          caption: "The original task and step on the Russian board",
        });
        const session = new SessionPage(page);
        await page.goto(`/t/${task.id}`);
        const sidebar =
          surface === "phone" ? await session.openPhoneTaskSwitcher() : session.sidebar;
        const row = sidebar.getByTestId("sidebar-task-item").filter({ hasText: title });
        await expect(row).toHaveCount(1);
        await expect(row).toBeVisible();
        expect(await apiClient.getTask(task.id)).toMatchObject({
          id: task.id,
          title,
          workflow_step_id: step.id,
        });
        await page.goto(APPEARANCE_URL);
        await expectLanguage(page, "ru", LANGUAGE);
        await chooseLanguage(page, surface, "en");
      } finally {
        await apiClient.deleteTask(task.id);
      }
    } finally {
      await apiClient.deleteWorkflowStep(step.id);
    }
  });
}

export function testRussianBoot(surface: Surface) {
  test.describe("Russian browser locale", () => {
    test.use({ locale: "ru-RU" });

    // @covers AC-PLATFORM-I18N-001.12
    test("matches the first visible language label to the regional Russian shell", async ({
      testPage: page,
      prCapture,
    }) => {
      await setLocaleViewport(page, surface);
      await page.addInitScript(() => {
        const observer = new MutationObserver(() => {
          const label = document.querySelector('label[for="language-select"]');
          if (!label?.textContent || !label.getClientRects().length) return;
          sessionStorage.setItem("first-language-label", label.textContent);
          observer.disconnect();
        });
        observer.observe(document, { subtree: true, childList: true, characterData: true });
      });
      const response = await page.goto(APPEARANCE_URL);
      if (!response) throw new Error("Appearance navigation returned no document");
      expect(await response.request().headerValue("accept-language")).toContain("ru-RU");
      const shell = await response.text();
      expect(shell).toContain('<html lang="ru"');
      expect(shell).toContain('"locale":"ru"');
      await expectLanguage(page, "ru", LANGUAGE);
      expect(await page.evaluate(() => sessionStorage.getItem("first-language-label"))).toBe(
        LANGUAGE,
      );
      await prCapture.screenshot("ru-cold", {
        caption: "First load in Russian from the browser preference",
      });
    });
  });

  // @covers AC-PLATFORM-I18N-001.14
  test("retains Russian through a failed download, one retry and recovery", async ({
    testPage: page,
    backend,
    prCapture,
  }) => {
    await setLocaleViewport(page, surface);
    await page
      .context()
      .addCookies([{ name: "kandev_locale", value: "ru", url: backend.frontendUrl }]);
    let blocked = 0;
    await page.route(RU_CHUNK, (route) => {
      blocked++;
      return route.abort();
    });
    await page.goto(APPEARANCE_URL, { waitUntil: "commit" });
    await expect.poll(() => blocked).toBe(2);
    const select = await expectLanguage(page, "ru", "Display language");
    if (surface === "phone") await select.tap();
    else await select.press("Enter");
    await expect(page.getByRole("listbox").getByRole("option", { name: "English" })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(select).toBeFocused();
    expect(await localeCookie(page)).toBe("ru");
    expect(blocked).toBe(2);
    await prCapture.screenshot("ru-fallback", {
      caption: "Usable English fallback with the saved Russian selection",
    });
    await page.unroute(RU_CHUNK);
    await page.reload();
    await expectLanguage(page, "ru", LANGUAGE);
    expect(await localeCookie(page)).toBe("ru");
    await prCapture.screenshot("ru-recovered", {
      caption: "Russian restored once the catalog is available",
    });
  });
}

export const RUSSIAN_STARTUP = {
  phase: "recovering_sessions",
  boot: 1,
  seq: 1,
  elapsed_ms: 21_000,
  phase_elapsed_ms: 1000,
  completed_steps: LONG_STARTUP_TIMINGS,
  step: {
    id: "startup.queue_reconciliation",
    label_key: "startup.step.queue_reconciliation",
    measure: "counting",
    unit: "messages",
    done: 21,
    elapsed_ms: 1000,
    stalled: false,
  },
};

export function testRussianStartup(surface: Surface) {
  // @covers AC-PLATFORM-I18N-001.13 AC-PLATFORM-I18N-001.15
  test("keeps Russian cardinals through startup polling and resumes the app", async ({
    testPage: page,
    backend,
    request,
    prCapture,
  }) => {
    await setLocaleViewport(page, surface);
    const headers = { "Accept-Language": "ru-RU" };
    const initial = await request.post(`${backend.baseUrl}/api/v1/e2e/startup-page-fixture`, {
      headers,
      data: RUSSIAN_STARTUP,
    });
    expect(initial.status()).toBe(503);
    const html = await initial.text();
    const firstPoll = Promise.withResolvers<void>();
    let ready = false;
    const advanced = {
      ...RUSSIAN_STARTUP,
      seq: 2,
      elapsed_ms: 25_000,
      step: { ...RUSSIAN_STARTUP.step, done: 22, elapsed_ms: 2000 },
    };
    let snapshot: Record<string, unknown> = advanced;
    await page.route("**/ready", async (route) => {
      await firstPoll.promise;
      return route.fulfill({
        status: ready ? 200 : 503,
        json: { status: ready ? "ok" : "starting", startup: snapshot },
      });
    });
    await page.route("**/startup-ru-fixture", (route) =>
      route.fulfill({
        status: ready ? 200 : 503,
        contentType: "text/html",
        body: ready
          ? '<html lang="ru"><body data-testid="post-reload-marker">Kandev</body></html>'
          : html,
      }),
    );
    const progress = page.locator("#startup-progress");
    const timings = page.locator("#startup-timings");
    try {
      await page.goto("/startup-ru-fixture");
      await expect(page.locator("html")).toHaveAttribute("lang", "ru");
      await expect(page.locator("#startup-status")).toHaveAttribute("aria-live", "polite");
      await expect(page.locator("#startup-phase")).toHaveText("Восстановление сессий");
      await expect(page.locator("#startup-step-label")).toHaveText("Сообщения в очереди");
      await expect(page.locator("#startup-elapsed")).toHaveText("Прошло: 21 секунда");
      await expect(page.locator("#startup-step-elapsed")).toHaveText("Прошло: 1 секунда");
      await expect(progress).toHaveText("21 сообщение");
      await expect(timings).toContainText("82 миллисекунды");
      await expect(timings).toContainText("Замер не завершён");
      await prCapture.screenshot("ru-startup", {
        caption: "The initial server-rendered startup page",
      });
    } finally {
      firstPoll.resolve();
    }
    await expect(progress).toHaveText("22 сообщения");
    await expect(page.locator("#startup-elapsed")).toHaveText("Прошло: 25 секунд");
    await expect(page.locator("#startup-step-elapsed")).toHaveText("Прошло: 2 секунды");
    await expect(progress).toBeInViewport();
    await assertNoDocumentHorizontalOverflow(page, "Russian startup");
    await prCapture.screenshot("ru-poll", {
      caption: "Live Russian progress after the first poll",
    });
    snapshot = { ...advanced, seq: 3, step: { ...advanced.step, measure: "counted", total: 25 } };
    await expect(progress).toHaveText("22 / 25 сообщений");
    await expect(page.locator("#startup-bar")).toBeVisible();
    expect(await timings.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
    await timings.press("End");
    await expect(timings.getByText("113 миллисекунд", { exact: true })).toBeInViewport();
    await expect(progress).toBeInViewport();
    snapshot = { ...snapshot, seq: 4, phase: "ready" };
    ready = true;
    await expect(page.getByTestId("post-reload-marker")).toBeVisible();
  });
}
