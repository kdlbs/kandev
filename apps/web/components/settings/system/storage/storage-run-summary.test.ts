import { describe, expect, it } from "vitest";
import type { StorageMaintenanceRun } from "@/lib/types/system";
import { storageGoCacheResultSummary, storageRunSummary } from "./storage-run-summary";

const GIB = 1024 ** 3;
const PARENT_CHANGE_ERROR = "go-cache parent changed after scan";
const BUDGET_MESSAGE = "go_cache: entry_limit_reached";

function makeRun(overrides: Partial<StorageMaintenanceRun>): StorageMaintenanceRun {
  return {
    id: "run-1",
    trigger: "scheduled",
    state: "failed",
    settings_snapshot: { go_cache: { allow_cleanup_while_busy: false } } as never,
    result: {},
    message: "",
    started_at: "2026-11-03T05:54:07Z",
    ...overrides,
  };
}

function incidentRun(): StorageMaintenanceRun {
  return makeRun({
    id: "incident",
    state: "failed",
    settings_snapshot: { go_cache: { allow_cleanup_while_busy: true } } as never,
    result: {
      go_cache: {
        result: {
          reclaimed_bytes: 10.75 * GIB,
          bytes_after: 53.69 * GIB,
          partial: true,
          errors: ["entry_delete_failed", "cache_parent_changed", "entry_delete_failed"],
        },
        error: `${PARENT_CHANGE_ERROR}\nentry_delete_failed\n${PARENT_CHANGE_ERROR}`,
      },
      skipped_providers: {
        workspaces: { reason: "activity_busy" },
        quarantine: { reason: "activity_busy" },
      },
    },
    message: `go_cache: ${PARENT_CHANGE_ERROR}\nentry_delete_failed`,
  });
}

function progressRun(overrides: Partial<StorageMaintenanceRun> = {}): StorageMaintenanceRun {
  return makeRun({
    state: "failed",
    result: {
      go_cache: {
        result: {
          reclaimed_bytes: 58 * GIB,
          bytes_after: null,
          partial: true,
          reason: "cleanup_in_progress",
          errors: ["entry_limit_reached"],
        },
        error: "entry_limit_reached",
      },
    },
    message: BUDGET_MESSAGE,
    ...overrides,
  });
}

function zeroGoCacheRun(
  resultOverrides: Record<string, unknown> = {},
  runOverrides: Partial<StorageMaintenanceRun> = {},
): StorageMaintenanceRun {
  return makeRun({
    state: "succeeded",
    settings_snapshot: { go_cache: { max_bytes: 25 * GIB } } as never,
    result: {
      go_cache: {
        result: {
          reclaimed_bytes: 0,
          bytes_before: 24.37 * GIB,
          bytes_before_complete: true,
          bytes_after: 24.37 * GIB,
          ...resultOverrides,
        },
      },
    },
    ...runOverrides,
  });
}

describe("measured Go zero comparison", () => {
  it("shows measured Go zero against the run snapshot", () => {
    const summary = storageRunSummary(zeroGoCacheRun());

    expect(summary.goCache).toMatchObject({
      reclaimedBytes: 0,
      bytesBefore: 24.37 * GIB,
      bytesBeforeComplete: true,
      bytesAfter: 24.37 * GIB,
    });
    expect(summary.goCacheZeroComparison).toEqual({
      bytesBefore: 24.37 * GIB,
      triggerBytes: 25 * GIB,
    });
  });

  it("omits comparisons without complete unchanged measurements at or below the snapshot trigger", () => {
    const cases: StorageMaintenanceRun[] = [
      zeroGoCacheRun({ bytes_before_complete: false }),
      zeroGoCacheRun({ bytes_before: undefined }),
      zeroGoCacheRun({ bytes_after: null }),
      zeroGoCacheRun({ bytes_after: 24.36 * GIB }),
      zeroGoCacheRun({ bytes_before: Number.NaN }),
      zeroGoCacheRun({ bytes_after: Number.POSITIVE_INFINITY }),
      zeroGoCacheRun({ reclaimed_bytes: 1 }),
      zeroGoCacheRun({ skipped: true }),
      zeroGoCacheRun({ partial: true }),
      zeroGoCacheRun({ errors: ["entry_delete_failed"] }),
      zeroGoCacheRun({ reason: "cleanup_in_progress" }),
      zeroGoCacheRun({ reason: { code: "unknown" } }),
      zeroGoCacheRun({}, { state: "failed" }),
      zeroGoCacheRun({}, { result: { go_cache: { result: { reclaimed_bytes: 0 } } } }),
      zeroGoCacheRun({}, { settings_snapshot: {} as never }),
      zeroGoCacheRun(
        {},
        {
          settings_snapshot: { go_cache: { max_bytes: 0 } } as never,
        },
      ),
      zeroGoCacheRun({ bytes_before: 26 * GIB, bytes_after: 26 * GIB }),
      zeroGoCacheRun(
        {},
        {
          result: {
            go_cache: {
              result: {
                reclaimed_bytes: 0,
                bytes_before: 24.37 * GIB,
                bytes_before_complete: true,
                bytes_after: 24.37 * GIB,
              },
              error: "permission denied",
            },
          },
        },
      ),
    ];

    for (const run of cases) {
      expect(storageRunSummary(run).goCacheZeroComparison).toBeNull();
    }
  });
});

describe("storageRunSummary failures", () => {
  it("classifies the incident as partial with one distinct explanation", () => {
    const summary = storageRunSummary(incidentRun());

    expect(summary.status).toBe("partial");
    expect(summary.goCache?.reclaimedBytes).toBe(10.75 * GIB);
    expect(summary.goCache?.bytesAfter).toBe(53.69 * GIB);
    expect(summary.goCache?.issueCategories).toEqual(["entries_changed"]);
    expect(summary.goCache?.hasUnknownIssue).toBe(false);
    expect(summary.hasProviderError).toBe(true);
    expect(summary.hasNonGoProviderError).toBe(false);
    expect(summary.otherProvidersSkipped).toBe(true);
    expect(summary.busyPolicyEnabled).toBe(true);
  });

  it("shows expected entry-limit progress as incomplete", () => {
    const summary = storageRunSummary(progressRun());

    expect(summary.status).toBe("incomplete");
    expect(summary.goCache?.bytesAfter).toBeNull();
    expect(summary.goCache?.issueCategories).toEqual(["entry_limit"]);
    expect(summary.hasProviderError).toBe(true);
  });

  it.each([null, {}, "entry_limit_reached"])(
    "treats malformed progress errors (%s) as a provider failure",
    (errors) => {
      const summary = storageRunSummary(
        progressRun({
          result: {
            go_cache: {
              result: {
                reclaimed_bytes: 0,
                bytes_after: null,
                reason: "cleanup_in_progress",
                errors,
              },
              error: "entry_limit_reached",
            },
          },
        }),
      );

      expect(summary.status).toBe("failed");
    },
  );

  it("requires incomplete_scan progress when discovery stopped early", () => {
    const summary = storageRunSummary(
      progressRun({
        result: {
          go_cache: {
            result: {
              reclaimed_bytes: 0,
              bytes_after: null,
              reason: "incomplete_scan",
              errors: ["entry_limit_reached"],
            },
            error: "entry_limit_reached",
          },
        },
      }),
    );

    expect(summary.status).toBe("incomplete");
  });

  it("recognizes a completed run stopped at the overall time limit", () => {
    const summary = storageRunSummary(
      makeRun({
        state: "succeeded",
        result: {
          go_cache: {
            result: {
              reclaimed_bytes: 30.5 * GIB,
              bytes_after: 85.7 * GIB,
              reason: "cleanup_time_limit",
              can_continue: true,
            },
          },
        },
      }),
    );

    expect(summary.status).toBe("incomplete");
    expect(summary.goCache).toMatchObject({ reclaimedBytes: 30.5 * GIB, canContinue: true });
  });
});

describe("storageRunSummary invalidated outcomes", () => {
  it("keeps a legacy invalidated run incomplete when changed entries were its only issue", () => {
    const summary = storageRunSummary(
      makeRun({
        state: "failed",
        result: {
          go_cache: {
            result: {
              reclaimed_bytes: 30.5 * GIB,
              bytes_after: 85.7 * GIB,
              partial: true,
              reason: "cache_scan_invalidated",
              errors: ["path_changed_or_unsafe"],
            },
            error: "path_changed_or_unsafe",
          },
        },
        message: "go_cache: path_changed_or_unsafe",
      }),
    );

    expect(summary.status).toBe("incomplete");
    expect(summary.goCache?.canContinue).toBe(false);
    expect(summary.goCache?.issueCategories).toEqual(["entries_changed"]);
  });

  it("treats the retired hot-protection codes as completed facts", () => {
    const summary = storageRunSummary(
      makeRun({
        state: "failed",
        result: {
          go_cache: {
            result: {
              reclaimed_bytes: 0,
              partial: true,
              reason: "cleanup_target_unmet",
              errors: ["hot_entries_protected", "cleanup_target_unmet"],
            },
            error: "hot_entries_protected, cleanup_target_unmet",
          },
        },
        message: "go_cache: hot_entries_protected, cleanup_target_unmet",
      }),
    );

    expect(summary.status).toBe("succeeded");
    expect(summary.goCache?.issueCategories).toEqual(["entries_preserved"]);
  });

  it("keeps a genuine provider failure from classifying as progress", () => {
    const summary = storageRunSummary(
      progressRun({
        result: {
          go_cache: {
            result: {
              reclaimed_bytes: 2 * GIB,
              bytes_after: null,
              reason: "cleanup_in_progress",
              errors: ["entry_limit_reached"],
            },
            error: "entry_limit_reached",
          },
          temporary_artifacts: {
            result: { reclaimed_bytes: 0, failed: 1, failed_bytes: 10 },
            error: "temporary artifact quarantine move failed",
          },
        },
        message: `${BUDGET_MESSAGE}\ntemporary_artifacts: move failed`,
      }),
    );

    expect(summary.status).toBe("partial");
    expect(summary.hasNonGoProviderError).toBe(true);
  });

  it("shows failed when a genuine error removed nothing", () => {
    const summary = storageRunSummary(
      makeRun({
        state: "failed",
        result: {
          quarantine: {
            result: { deleted_bytes: 0, failed: 2 },
            error: "purge failed",
          },
        },
        message: "quarantine: purge failed",
      }),
    );

    expect(summary.status).toBe("failed");
    expect(summary.hasNonGoProviderError).toBe(true);
    expect(summary.goCache).toBeNull();
  });
});

describe("storageRunSummary error evidence", () => {
  it("keeps malformed and unknown evidence visible as failures", () => {
    const summary = storageRunSummary(
      makeRun({
        state: "failed",
        result: {
          go_cache: {
            result: { reclaimed_bytes: 0, errors: ["mystery_code"] },
            error: { nested: true } as never,
          },
          unknown_provider: "not-an-object",
        },
      }),
    );

    expect(summary.status).toBe("failed");
    expect(summary.hasProviderError).toBe(true);
    expect(summary.goCache?.issueCategories).toEqual(["unknown"]);
    expect(summary.goCache?.hasUnknownIssue).toBe(true);
  });

  it("keeps a raw-only Go failure visible as partial", () => {
    const summary = storageRunSummary(
      makeRun({
        state: "failed",
        result: {
          go_cache: {
            error: "permission denied",
            result: { reclaimed_bytes: 1024, bytes_after: null, partial: true },
          },
        },
        message: "go_cache: permission denied",
      }),
    );

    expect(summary.status).toBe("partial");
    expect(summary.goCache?.issueCategories).toEqual(["other"]);
    expect(summary.hasProviderError).toBe(true);
  });

  it("keeps an unknown raw cause visible beside a budget code", () => {
    const summary = storageRunSummary(
      progressRun({
        result: {
          go_cache: {
            result: {
              reclaimed_bytes: 2 * GIB,
              bytes_after: null,
              reason: "cleanup_in_progress",
              errors: ["entry_limit_reached"],
              partial: true,
            },
            error: "entry_limit_reached, permission denied",
          },
        },
        message: `${BUDGET_MESSAGE}, permission denied`,
      }),
    );

    expect(summary.status).toBe("partial");
    expect(summary.goCache?.issueCategories).toEqual(["entry_limit", "other"]);
  });

  it("keeps a genuine error visible beside known issue codes", () => {
    const summary = storageRunSummary(
      progressRun({
        result: {
          go_cache: {
            result: {
              reclaimed_bytes: 0,
              bytes_after: null,
              reason: "incomplete_scan",
              errors: ["entry_limit_reached", "weird_future_code"],
            },
            error: "entry_limit_reached, weird_future_code",
          },
        },
        message: `${BUDGET_MESSAGE}, weird_future_code`,
      }),
    );

    expect(summary.status).toBe("failed");
    expect(summary.goCache?.hasUnknownIssue).toBe(true);
  });
});

describe("storageGoCacheResultSummary evidence", () => {
  it("keeps partial evidence when no issue codes are retained", () => {
    const outcome = storageGoCacheResultSummary({
      go_cache: { result: { reclaimed_bytes: 1024, bytes_after: null, partial: true } },
    });

    expect(outcome?.partial).toBe(true);
    expect(outcome?.issueCategories).toEqual([]);
  });

  it("keeps a raw-only permission failure visible", () => {
    const outcome = storageGoCacheResultSummary({
      go_cache: {
        error: "permission denied",
        result: { reclaimed_bytes: 1024, bytes_after: null, partial: true },
      },
    });

    expect(outcome?.partial).toBe(true);
    expect(outcome?.issueCategories).toEqual(["other"]);
  });

  it("distinguishes read and delete failures from identity changes", () => {
    const read = storageGoCacheResultSummary({
      go_cache: {
        result: { reclaimed_bytes: 0, errors: ["entry_read_failed"] },
        error: "permission denied\nentry_read_failed",
      },
    });
    const deleted = storageGoCacheResultSummary({
      go_cache: {
        result: { reclaimed_bytes: 0, errors: ["entry_delete_failed"] },
        error: "permission denied\nentry_delete_failed",
      },
    });

    expect(read?.issueCategories).toEqual(["unreadable"]);
    expect(deleted?.issueCategories).toEqual(["delete_failed"]);
  });

  it("keeps an unrelated read failure visible beside a parent change", () => {
    const outcome = storageGoCacheResultSummary({
      go_cache: {
        result: { reclaimed_bytes: 1, errors: ["cache_parent_changed", "entry_read_failed"] },
        error: "go-cache parent changed after scan\npermission denied\nentry_read_failed",
      },
    });

    expect(outcome?.issueCategories).toEqual(["entries_changed", "unreadable"]);
  });

  it("keeps the incident deduplicated when legacy codes accompany parent change", () => {
    const outcome = storageGoCacheResultSummary({
      go_cache: {
        result: { reclaimed_bytes: 1, errors: ["entry_delete_failed", "entry_read_failed"] },
        error: "go-cache parent changed after scan\nentry_delete_failed",
      },
    });

    expect(outcome?.issueCategories).toEqual(["entries_changed"]);
  });
});

describe("storageRunSummary compatibility", () => {
  it("reads legacy nested result envelopes", () => {
    const summary = storageRunSummary(
      makeRun({
        state: "failed",
        result: {
          result: {
            go_cache: {
              result: { reclaimed_bytes: 1 * GIB, bytes_after: 2 * GIB },
              error: PARENT_CHANGE_ERROR,
            },
          },
        },
        message: `go_cache: ${PARENT_CHANGE_ERROR}`,
      }),
    );

    expect(summary.status).toBe("partial");
    expect(summary.goCache?.issueCategories).toEqual(["entries_changed"]);
  });

  it("preserves queued, running, cancelled, and busy states", () => {
    for (const state of ["queued", "running", "cancelled", "skipped_busy"] as const) {
      expect(storageRunSummary(makeRun({ state })).status).toBe(state);
    }
  });

  it("falls back to an unknown status for an unrecognized stored state", () => {
    expect(storageRunSummary(makeRun({ state: "future_state" as never })).status).toBe("unknown");
  });

  it("keeps a successful run successful and a bare failure failed", () => {
    expect(storageRunSummary(makeRun({ state: "succeeded", result: {} })).status).toBe("succeeded");
    expect(storageRunSummary(makeRun({ state: "failed", result: {} })).status).toBe("failed");
  });

  it("recognizes useful non-Go work only from byte evidence", () => {
    expect(
      storageRunSummary(
        makeRun({ state: "succeeded", result: { workspaces: { result: { reclaimed_bytes: 4 } } } }),
      ).status,
    ).toBe("succeeded");
    expect(
      storageRunSummary(
        makeRun({
          state: "failed",
          result: { workspaces: { result: { quarantine: 2 }, error: "purge failed" } },
        }),
      ).status,
    ).toBe("failed");
    expect(
      storageRunSummary(
        makeRun({
          state: "failed",
          result: { workspaces: { result: { reclaimed_bytes: 4, errors: ["io_error"] } } },
        }),
      ).status,
    ).toBe("partial");
  });

  it("does not infer progress from an English parent-change message alone", () => {
    const summary = storageRunSummary(
      makeRun({
        state: "failed",
        result: { go_cache: { result: { reclaimed_bytes: 0 } } },
        message: `go_cache: ${PARENT_CHANGE_ERROR}`,
      }),
    );

    expect(summary.status).toBe("failed");
  });
});

describe("storageGoCacheResultSummary", () => {
  it("returns null without Go-cache result bytes", () => {
    expect(storageGoCacheResultSummary({ temporary_artifacts: { result: {} } })).toBeNull();
    expect(
      storageGoCacheResultSummary({ go_cache: { result: { reclaimed_bytes: "2" } } }),
    ).toBeNull();
  });

  it("keeps an explicitly missing remaining measurement unknown", () => {
    const outcome = storageGoCacheResultSummary({
      go_cache: { result: { reclaimed_bytes: 0, bytes_after: null } },
    });

    expect(outcome?.bytesAfter).toBeNull();
    expect(outcome?.reclaimedBytes).toBe(0);
  });

  it("reports an unknown issue code without inventing a count", () => {
    const outcome = storageGoCacheResultSummary({
      go_cache: {
        result: { reclaimed_bytes: 0, errors: ["future_code", "future_code"] },
      },
    });

    expect(outcome?.issueCategories).toEqual(["unknown"]);
    expect(outcome?.hasUnknownIssue).toBe(true);
  });
});

describe("finished manual cleanup evidence", () => {
  function finishedRun(result: Record<string, unknown>): StorageMaintenanceRun {
    return makeRun({
      trigger: "manual",
      state: "succeeded",
      result: { go_cache: { result: { reclaimed_bytes: 20 * GIB, ...result } } },
    });
  }

  it("treats kept files as information when nothing more can be cleaned", () => {
    const summary = storageRunSummary(
      finishedRun({ bytes_after: 18 * GIB, skipped_changed_count: 2, can_continue: false }),
    );
    expect(summary.status).toBe("succeeded");
    expect(summary.goCache).toMatchObject({ skippedChangedCount: 2, canContinue: false });
  });

  it("does not infer unfinished work from changed-file counts alone", () => {
    const summary = storageRunSummary(
      finishedRun({ bytes_after: 90 * GIB, skipped_changed_count: 2 }),
    );
    expect(summary.status).toBe("succeeded");
    expect(summary.goCache?.issueCategories).toContain("entries_changed");
  });

  it.each([
    ["cleanup_policy_changed", "policy_changed"],
    ["cleanup_scan_restart_limit", "entries_changed"],
    ["cleanup_no_progress", "entries_preserved"],
  ])("reports %s as an explained early stop", (reason, category) => {
    const summary = storageRunSummary(finishedRun({ reason }));
    expect(summary.status).toBe("incomplete");
    expect(summary.goCache?.issueCategories).toContain(category);
  });
});
