import path from "node:path";
import { devices } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import {
  PORT_PROXY_STYLESHEET_TEST_NAME,
  runPortProxyStylesheetScenario,
} from "./port-proxy-stylesheet-scenario";

test.describe("port-proxy stylesheet stability", () => {
  test.describe.configure({ retries: 0, timeout: 150_000 });

  test.beforeAll(async ({ backend }) => {
    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "port-proxy-stylesheet-desktop.db"),
    });
  });

  test.afterAll(async ({ backend }) => {
    await backend.restart();
  });

  // @covers AC-UI-NATIVE-HTML-PREVIEW-001.4
  // @covers AC-UI-NATIVE-HTML-PREVIEW-001.6
  test(PORT_PROXY_STYLESHEET_TEST_NAME, async ({ browser, backend }) => {
    await runPortProxyStylesheetScenario({
      browser,
      backend,
      device: devices["Desktop Chrome"],
    });
  });
});
