import { cleanup, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it } from "vitest";
import { ReviewOutcomeResult } from "./storage-cleanup-review-result";

const GIB = 1024 ** 3;
const FREED_TEST_ID = "storage-review-freed";

afterEach(cleanup);

function renderResult(result: Record<string, unknown>) {
  return render(
    <ReviewOutcomeResult
      outcome="succeeded"
      result={result}
      message=""
      busyPolicyEnabled={false}
      canContinue={false}
    />,
    { wrapper: TooltipProvider },
  );
}

describe("Storage cleanup review result", () => {
  it("includes bytes deleted by other providers in the headline", () => {
    renderResult({
      go_cache: { result: { reclaimed_bytes: 0 } },
      docker_unused_images: { result: { bytes_reclaimed: 2 * GIB, deleted: 2 } },
      quarantine: { result: { deleted_bytes: 3 * GIB, deleted: 1 } },
      prompt_attachments: { result: { deleted: 4 } },
    });

    expect(screen.getByTestId(FREED_TEST_ID).textContent).toBe("Freed 5 GB");
  });

  it("labels quarantined workspaces as moved and excludes them from freed bytes", () => {
    renderResult({
      go_cache: { result: { reclaimed_bytes: 0 } },
      workspaces: { result: { reclaimed_bytes: 5 * GIB, quarantined: 2 } },
    });

    expect(screen.queryByTestId(FREED_TEST_ID)).toBeNull();
    const workspaceResult = screen.getByTestId("storage-review-provider-result-workspaces");
    expect(workspaceResult.textContent).toContain(
      "Orphan task workspaces: 5 GB moved to quarantine.",
    );
    expect(workspaceResult.textContent).toContain("Space is freed after permanent deletion.");
  });
});
