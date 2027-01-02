import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";

/** Every static path in `src/settings-routes.tsx`, including redirects. */
export const SETTINGS_STATIC_ROUTES = [
  "/settings",
  "/settings/preferences",
  "/settings/preferences/appearance",
  "/settings/preferences/keyboard-shortcuts",
  "/settings/preferences/layouts",
  "/settings/preferences/notifications",
  "/settings/preferences/task-behavior",
  "/settings/preferences/terminal-editors",
  "/settings/sidebar",
  "/settings/general",
  "/settings/general/appearance",
  "/settings/general/changes-panel",
  "/settings/general/chat-input",
  "/settings/general/editors",
  "/settings/general/keyboard-shortcuts",
  "/settings/general/layouts",
  "/settings/general/message-queue",
  "/settings/general/notifications",
  "/settings/general/resource-metrics",
  "/settings/general/secrets",
  "/settings/general/shell",
  "/settings/general/sprites",
  "/settings/general/task-actions",
  "/settings/general/terminal",
  "/settings/workspaces",
  "/settings/workspace",
  "/settings/secrets",
  "/settings/ssh-connections",
  "/settings/executors/ssh-connections",
  "/settings/agents",
  "/settings/agents/browse",
  "/settings/automations",
  "/settings/executors",
  "/settings/executor/new",
  "/settings/utility-agents",
  "/settings/external-mcp",
  "/settings/prompts",
  "/settings/plugins",
  "/settings/integrations",
  "/settings/integrations/github",
  "/settings/integrations/gitlab",
  "/settings/integrations/jira",
  "/settings/integrations/linear",
  "/settings/integrations/sentry",
  "/settings/system",
  "/settings/system/users",
  "/settings/account/security",
  "/settings/account/tokens",
  "/settings/system/about",
  "/settings/system/data-storage",
  "/settings/system/backups",
  "/settings/system/database",
  "/settings/units",
  "/settings/sso",
  "/settings/system/organizations",
  "/settings/system/executor-policy",
  "/settings/executors/executor-policy",
  "/settings/system/feature-toggles",
  "/settings/system/installation-controls",
  "/settings/system/licenses",
  "/settings/system/logs",
  "/settings/system/message-queue",
  "/settings/system/status",
  "/settings/system/storage",
  "/settings/system/updates",
  "/settings/changelog",
] as const;

export function sourceStaticSettingsRoutes(): string[] {
  const source = fs.readFileSync(path.resolve(__dirname, "../../src/settings-routes.tsx"), "utf8");
  const block = source.match(/const SETTINGS_ROUTES[\s\S]*?\n\};/)?.[0] ?? "";
  return [...block.matchAll(/^\s*"(\/settings[^"]*)":/gm)].map((match) => match[1]);
}

type RouteGeometry = {
  viewportWidth: number;
  frame: { x: number; width: number };
  scroll: { x: number; width: number };
  documentWidth: number;
  clientWidth: number;
};

export async function gotoStaticSettingsRoute(page: Page, route: string): Promise<void> {
  await page.goto(route);
  const frame = page.getByTestId("settings-page-frame");
  await expect(frame).toBeVisible({ timeout: 15_000 });
  await expect
    .poll(async () => (await frame.textContent())?.trim().length ?? 0, {
      message: `${route} should render page content`,
    })
    .toBeGreaterThan(0);
}

export async function readRouteGeometry(page: Page): Promise<RouteGeometry> {
  return page.evaluate(() => {
    const frame = document.querySelector<HTMLElement>('[data-testid="settings-page-frame"]');
    const scroll = document.querySelector<HTMLElement>('[data-testid="settings-scroll-container"]');
    if (!frame || !scroll) throw new Error("Settings frame or scroll container missing");
    const frameBox = frame.getBoundingClientRect();
    const scrollBox = scroll.getBoundingClientRect();
    return {
      viewportWidth: window.innerWidth,
      frame: { x: frameBox.x, width: frameBox.width },
      scroll: { x: scrollBox.x, width: scrollBox.width },
      documentWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    };
  });
}

const DISABLED_FEATURE_ENDPOINTS = [
  "/api/v1/users",
  "/api/v1/sso/account",
  "/api/v1/auth/sessions",
  "/api/v1/auth/tokens",
  "/api/v1/units",
  "/api/v1/orgs/current",
];

/**
 * The default E2E instance has auth and multi-tenancy disabled. Reaching a
 * feature-gated static route directly still renders its shell and component,
 * whose loader gets 404 from the absent endpoint. Other console errors stay
 * fatal.
 */
export function isExpectedDisabledFeatureError(text: string, url: string): boolean {
  if (!text.includes("status of 404")) return false;
  try {
    return DISABLED_FEATURE_ENDPOINTS.includes(new URL(url).pathname);
  } catch {
    return false;
  }
}

export function expectedDesktopMaxWidth(route: string): number {
  const layoutRoutes = [
    "/settings/preferences/layouts",
    "/settings/sidebar",
    "/settings/general/layouts",
  ];
  return layoutRoutes.includes(route) ? 1280 : 896;
}

export async function expectDesktopRouteGeometry(page: Page, route: string): Promise<void> {
  const geometry = await readRouteGeometry(page);
  expect(geometry.frame.width, `${route} page frame width`).toBeLessThanOrEqual(
    expectedDesktopMaxWidth(route) + 1,
  );
  const frameCenter = geometry.frame.x + geometry.frame.width / 2;
  const scrollCenter = geometry.scroll.x + geometry.scroll.width / 2;
  expect(Math.abs(frameCenter - scrollCenter), `${route} is centered`).toBeLessThanOrEqual(1);
  expect(geometry.frame.x, `${route} starts inside its scroll container`).toBeGreaterThanOrEqual(
    geometry.scroll.x - 1,
  );
  expect(
    geometry.frame.x + geometry.frame.width,
    `${route} ends inside its scroll container`,
  ).toBeLessThanOrEqual(geometry.scroll.x + geometry.scroll.width + 1);
  expect(geometry.frame.x + geometry.frame.width, `${route} fits viewport`).toBeLessThanOrEqual(
    geometry.viewportWidth + 1,
  );
  expect(geometry.documentWidth, `${route} has no horizontal overflow`).toBeLessThanOrEqual(
    geometry.clientWidth,
  );
}

export async function expectMobileRouteGeometry(page: Page, route: string): Promise<void> {
  const geometry = await readRouteGeometry(page);
  expect(geometry.frame.x, `${route} left page padding`).toBeGreaterThanOrEqual(15);
  expect(
    geometry.viewportWidth - (geometry.frame.x + geometry.frame.width),
    `${route} right page padding`,
  ).toBeGreaterThanOrEqual(15);
  expect(geometry.frame.x + geometry.frame.width, `${route} fits viewport`).toBeLessThanOrEqual(
    geometry.viewportWidth + 1,
  );
  expect(geometry.documentWidth, `${route} has no horizontal overflow`).toBeLessThanOrEqual(
    geometry.clientWidth,
  );
}

type ControlSample = { tag: string; height: number; testId: string | null; label: string };

export async function readVisibleFieldControls(page: Page): Promise<ControlSample[]> {
  return page.evaluate(() => {
    const frame = document.querySelector<HTMLElement>('[data-testid="settings-page-frame"]');
    if (!frame) return [];
    const selector = [
      'input:not([type="hidden"]):not([type="checkbox"]):not([type="radio"]):not([type="file"]):not([type="range"]):not([type="color"])',
      '[data-slot="select-trigger"]',
      '[data-slot="popover-trigger"]',
    ].join(", ");
    return Array.from(frame.querySelectorAll<HTMLElement>(selector))
      .filter((element) => {
        const style = getComputedStyle(element);
        const box = element.getBoundingClientRect();
        return (
          style.visibility !== "hidden" &&
          style.display !== "none" &&
          box.width > 0 &&
          box.height > 0 &&
          !element.closest('[aria-hidden="true"]')
        );
      })
      .map((element) => ({
        tag: element.tagName.toLowerCase(),
        height: Math.round(element.getBoundingClientRect().height * 100) / 100,
        testId: element.getAttribute("data-testid"),
        label: (element.getAttribute("aria-label") ?? element.textContent ?? "")
          .replace(/\s+/g, " ")
          .trim()
          .slice(0, 60),
      }));
  });
}

export async function expectDesktopControlHeights(page: Page, scope: string): Promise<void> {
  const controls = await readVisibleFieldControls(page);
  for (const control of controls) {
    expect(
      Math.abs(control.height - 28),
      `${scope}: ${control.tag} ${control.testId ?? control.label} is 28px high`,
    ).toBeLessThanOrEqual(1);
  }
}

export async function expectMobileControlsTouchSized(page: Page, scope: string): Promise<void> {
  const controls = await readVisibleFieldControls(page);
  for (const control of controls) {
    expect(
      control.height,
      `${scope}: ${control.tag} ${control.testId ?? control.label} is at least 44px high`,
    ).toBeGreaterThanOrEqual(44);
  }
}

export async function expectScopedFieldControlHeights(
  root: Locator,
  expected: "desktop" | "mobile",
  scope: string,
): Promise<void> {
  const controls = await root.evaluate((container) => {
    const selector = [
      'input:not([type="hidden"]):not([type="checkbox"]):not([type="radio"]):not([type="file"]):not([type="range"]):not([type="color"])',
      '[data-slot="select-trigger"]',
      '[data-slot="popover-trigger"]',
    ].join(", ");
    return Array.from(container.querySelectorAll<HTMLElement>(selector))
      .filter((element) => {
        const style = getComputedStyle(element);
        const box = element.getBoundingClientRect();
        return (
          style.visibility !== "hidden" &&
          style.display !== "none" &&
          box.width > 0 &&
          box.height > 0 &&
          !element.closest('[aria-hidden="true"]')
        );
      })
      .map((element) => ({
        tag: element.tagName.toLowerCase(),
        height: Math.round(element.getBoundingClientRect().height * 100) / 100,
        testId: element.getAttribute("data-testid"),
        label: (element.getAttribute("aria-label") ?? element.textContent ?? "")
          .replace(/\s+/g, " ")
          .trim()
          .slice(0, 60),
      }));
  });
  for (const control of controls) {
    const message = `${scope}: ${control.tag} ${control.testId ?? control.label}`;
    if (expected === "desktop") {
      expect(Math.abs(control.height - 28), `${message} is 28px high`).toBeLessThanOrEqual(1);
    } else {
      expect(control.height, `${message} is at least 44px high`).toBeGreaterThanOrEqual(44);
    }
  }
}
