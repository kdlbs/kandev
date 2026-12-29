import { test } from "../../fixtures/test-base";
import { exerciseUnreadableJournalResume } from "../../helpers/unreadable-journal-resume";

// @covers AC-PLATFORM-UNREADABLE-JOURNAL-001.1
test("Resume restores a conversation whose delivery record is damaged", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  await exerciseUnreadableJournalResume({ page: testPage, apiClient, seedData, backend });
});

// @covers AC-PLATFORM-UNREADABLE-JOURNAL-001.4
test("Resume after damage during a running prompt does not resend it", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  await exerciseUnreadableJournalResume({
    page: testPage,
    apiClient,
    seedData,
    backend,
    inFlight: true,
  });
});
