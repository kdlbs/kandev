import { describe, expect, it } from "vitest";
import { mergeCopilotSkillBudgetWarning } from "./copilot-skill-budget-warning";

const BUDGET_100 = "100 budget";
const BUDGET_450 = "450 budget";

describe("mergeCopilotSkillBudgetWarning", () => {
  const first = "2026-12-09T10:00:05Z";
  const later = "2026-12-09T10:30:00Z";

  it("keeps the first receipt time when the revision advances", () => {
    expect(
      mergeCopilotSkillBudgetWarning(
        { at: first, text: BUDGET_100, revision: 0 },
        { at: later, text: BUDGET_450, revision: 1 },
      ),
    ).toEqual({ at: first, text: BUDGET_450, revision: 1 });
  });

  it("ignores stale details from a lower revision", () => {
    expect(
      mergeCopilotSkillBudgetWarning(
        { at: first, text: BUDGET_450, revision: 2 },
        { at: later, text: BUDGET_100, revision: 1 },
      ),
    ).toEqual({ at: first, text: BUDGET_450, revision: 2 });
  });

  it("keeps existing details when an older snapshot omits them", () => {
    expect(
      mergeCopilotSkillBudgetWarning({ at: first, text: BUDGET_450, revision: 1 }, { at: later }),
    ).toEqual({ at: first, text: BUDGET_450, revision: 1 });
  });

  it("accepts the first snapshot", () => {
    expect(mergeCopilotSkillBudgetWarning(undefined, undefined)).toBeUndefined();
    expect(
      mergeCopilotSkillBudgetWarning(undefined, {
        at: first,
        text: BUDGET_100,
        revision: 0,
      }),
    ).toEqual({ at: first, text: BUDGET_100, revision: 0 });
  });
});
