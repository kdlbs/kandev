import type { Page } from "@playwright/test";

type E2EStore = {
  getState: () => {
    setConnectionIssueSeverity: (severity: "none" | "unstable" | "lost") => void;
  };
};

export async function setConnectionIssueSeverity(
  page: Page,
  severity: "none" | "unstable" | "lost",
) {
  await page.evaluate((nextSeverity) => {
    const store = (window as Window & { __KANDEV_E2E_STORE__?: E2EStore }).__KANDEV_E2E_STORE__;
    if (!store) throw new Error("E2E store bridge missing");
    store.getState().setConnectionIssueSeverity(nextSeverity);
  }, severity);
}
