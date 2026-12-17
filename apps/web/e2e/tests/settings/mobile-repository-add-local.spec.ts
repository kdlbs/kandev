import { test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { addExplicitLocalRepository } from "./repository-add-local-helpers";

useRegularMode();

test.describe("Add explicit local repository on mobile", () => {
  test("offers a saved local repository outside discovery roots in the warm task picker", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }) => {
    await addExplicitLocalRepository({
      page: testPage,
      apiClient,
      backend,
      seedData,
      prCapture,
      mobile: true,
    });
  });
});
