import { describe, expect, it } from "vitest";
import { recoveryNoticeActions, type NoticeAction } from "./recovery-notice-actions";

function choice(kind: string, extra: Partial<NoticeAction> = {}): NoticeAction {
  return { kind, label: kind, ...extra };
}

function kindsOf(actions: Array<NoticeAction | null | undefined>) {
  return actions.flatMap((action) => (action ? [action.kind] : []));
}

describe("recoveryNoticeActions placement", () => {
  it("shows Resume with Use another agent for a stopped agent and moves the rest to the menu", () => {
    const placement = recoveryNoticeActions(
      [choice("resume"), choice("fresh_start"), choice("restore")],
      { cause: "generic", handoffPossible: true },
    );
    expect(placement.main?.kind).toBe("resume");
    expect(placement.second).toBeNull();
    expect(placement.handoff).toBe("second");
    expect(kindsOf(placement.menu)).toEqual(["fresh_start", "restore"]);
  });

  it("keeps Start fresh session as the main action when Resume has no profile", () => {
    const placement = recoveryNoticeActions(
      [choice("resume", { disabled: true }), choice("fresh_start")],
      { cause: "generic", handoffPossible: true },
    );
    expect(placement.main?.kind).toBe("fresh_start");
    expect(placement.handoff).toBe("menu");
    expect(kindsOf(placement.menu)).toEqual(["resume"]);
    expect(placement.menu[0].disabled).toBe(true);
  });

  it("uses the recommended choice as main and sends Resume to the menu", () => {
    const placement = recoveryNoticeActions([choice("resume"), choice("fresh_start")], {
      cause: "generic",
      handoffPossible: true,
      preferred: "fresh_start",
    });
    expect(placement.main?.kind).toBe("fresh_start");
    expect(placement.handoff).toBe("menu");
    expect(kindsOf(placement.menu)).toEqual(["resume"]);
  });

  it("gives a pending route Try next agent as main and Retry as second", () => {
    const placement = recoveryNoticeActions(
      [
        choice("route_try_next"),
        choice("route_retry"),
        choice("route_cancel_wait"),
        choice("route_stop"),
        choice("restore"),
      ],
      { cause: "route", handoffPossible: false, routePending: true },
    );
    expect(placement.main?.kind).toBe("route_try_next");
    expect(placement.second?.kind).toBe("route_retry");
    expect(placement.handoff).toBe("none");
    expect(kindsOf(placement.menu)).toEqual(["route_cancel_wait", "route_stop", "restore"]);
  });
});

describe("recoveryNoticeActions causes", () => {
  it("lets a pending route supply the actions under an authentication cause", () => {
    const placement = recoveryNoticeActions(
      [choice("route_try_next"), choice("route_retry"), choice("route_stop")],
      { cause: "authentication", handoffPossible: false, routePending: true },
    );
    expect(placement.main?.kind).toBe("route_try_next");
    expect(placement.second?.kind).toBe("route_retry");
    expect(kindsOf(placement.menu)).toEqual(["route_stop"]);
  });

  it("puts a sign-in cause's Restart session as main with no second action", () => {
    const placement = recoveryNoticeActions(
      [choice("fresh_start"), choice("restore"), choice("resume_new_branch")],
      { cause: "authentication", handoffPossible: false, preferred: "fresh_start" },
    );
    expect(placement.main?.kind).toBe("fresh_start");
    expect(placement.second).toBeNull();
    expect(placement.handoff).toBe("none");
    expect(kindsOf(placement.menu)).toEqual(["restore", "resume_new_branch"]);
  });

  it("offers Open storage settings and Resume for a local capacity failure", () => {
    const placement = recoveryNoticeActions(
      [choice("storage_settings"), choice("resume"), choice("fresh_start")],
      { cause: "storage_local", handoffPossible: false },
    );
    expect(placement.main?.kind).toBe("storage_settings");
    expect(placement.second?.kind).toBe("resume");
    expect(kindsOf(placement.menu)).toEqual(["fresh_start"]);
  });

  it("keeps Open storage settings ahead of a preferred Resume for a local capacity failure", () => {
    const placement = recoveryNoticeActions(
      [choice("resume"), choice("storage_settings"), choice("fresh_start")],
      {
        cause: "storage_local",
        handoffPossible: false,
        preferred: "resume",
      },
    );
    expect(placement.main?.kind).toBe("storage_settings");
    expect(placement.second?.kind).toBe("resume");
    expect(kindsOf(placement.menu)).toEqual(["fresh_start"]);
  });

  it("keeps the recommended choice as the only visible action for other storage causes", () => {
    const placement = recoveryNoticeActions([choice("resume"), choice("fresh_start")], {
      cause: "storage_other",
      handoffPossible: false,
      preferred: "resume",
    });
    expect(placement.main?.kind).toBe("resume");
    expect(placement.second).toBeNull();
    expect(kindsOf(placement.menu)).toEqual(["fresh_start"]);
  });

  it("shows only Retry runtime for a managed runtime failure", () => {
    const placement = recoveryNoticeActions([choice("runtime_retry"), choice("fresh_start")], {
      cause: "runtime",
      handoffPossible: false,
    });
    expect(placement.main?.kind).toBe("runtime_retry");
    expect(placement.second).toBeNull();
    expect(kindsOf(placement.menu)).toEqual(["fresh_start"]);
  });

  it("shows only Move files and resume for a clone relocation", () => {
    const placement = recoveryNoticeActions(
      [choice("relocate_and_resume"), choice("fresh_start")],
      { cause: "relocation", handoffPossible: false },
    );
    expect(placement.main?.kind).toBe("relocate_and_resume");
    expect(placement.second).toBeNull();
    expect(kindsOf(placement.menu)).toEqual(["fresh_start"]);
  });
});

describe("recoveryNoticeActions blocked choices", () => {
  it("returns no main action when every choice is blocked, and keeps them in the menu", () => {
    const placement = recoveryNoticeActions(
      [choice("resume", { disabled: true }), choice("restore", { disabled: true })],
      { cause: "generic", handoffPossible: false },
    );
    expect(placement.main).toBeNull();
    expect(placement.second).toBeNull();
    expect(placement.handoff).toBe("none");
    expect(kindsOf(placement.menu)).toEqual(["resume", "restore"]);
  });

  it("returns an empty placement without choices", () => {
    const placement = recoveryNoticeActions([], { cause: "other", handoffPossible: false });
    expect(placement).toEqual({ main: null, second: null, handoff: "none", menu: [] });
  });

  it("never loses or duplicates an eligible action", () => {
    const choices = [
      choice("resume"),
      choice("fresh_start"),
      choice("restore"),
      choice("resume_new_branch"),
      choice("continue_from_history"),
    ];
    const placement = recoveryNoticeActions(choices, {
      cause: "generic",
      handoffPossible: true,
    });
    const shown = kindsOf([placement.main, placement.second, ...placement.menu]);
    expect(shown.sort()).toEqual(choices.map((action) => action.kind).sort());
  });

  it("keeps disclosures on the action they describe", () => {
    const placement = recoveryNoticeActions(
      [choice("resume", { disclosure: "Restores the provider session." }), choice("restore")],
      { cause: "generic", handoffPossible: false },
    );
    expect(placement.main?.disclosure).toBe("Restores the provider session.");
    expect(placement.menu[0].kind).toBe("restore");
  });
});
