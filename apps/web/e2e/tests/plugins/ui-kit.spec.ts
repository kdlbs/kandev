import { test } from "../../fixtures/test-base";
import { journey } from "./ui-kit-helpers";

// @covers AC-PLUGINS-UI-KIT-001.2 AC-PLUGINS-UI-KIT-001.3 AC-PLUGINS-UI-KIT-001.4
test("installed plugin menu supports dismissal and preview recovery", async ({
  testPage,
  apiClient,
}) => {
  await journey(testPage, apiClient, false);
});
