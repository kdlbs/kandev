import { describe, expect, it } from "vitest";
import { activeFilter, countEnvironmentStates, filterGroupRows } from "./environment-filter";

type Row = { key: string; pending?: boolean; conflict?: boolean; missing?: boolean };
const rows: Row[] = [
  { key: "GONE", missing: true },
  { key: "NPM_TOKEN", conflict: true },
  { key: "LOG_LEVEL", pending: true },
];
const flags = (row: Row) => ({
  pending: row.pending,
  conflict: row.conflict,
  missing: row.missing,
});

describe("filterGroupRows", () => {
  it("shows every row without a filter", () => {
    expect(filterGroupRows(rows, flags, null)).toEqual({ rows, total: 3, hidden: false });
  });

  it("keeps matching rows and reports matched of total", () => {
    const result = filterGroupRows(rows, flags, "missing");
    expect(result.rows.map((row) => row.key)).toEqual(["GONE"]);
    expect(result).toMatchObject({ total: 3, hidden: false });
  });

  it("filters rows whose launch definitions are pending", () => {
    expect(filterGroupRows(rows, flags, "pending").rows.map((row) => row.key)).toEqual([
      "LOG_LEVEL",
    ]);
  });

  it("hides a group without a matching row", () => {
    expect(filterGroupRows(rows, flags, "conflict").hidden).toBe(false);
    expect(filterGroupRows([], flags, "missing").hidden).toBe(true);
    expect(filterGroupRows([], flags, "conflict").hidden).toBe(true);
  });

  it("keeps a whole group whose header matches, even with no rows", () => {
    expect(filterGroupRows(rows, flags, "conflict", { conflict: true })).toEqual({
      rows,
      total: 3,
      hidden: false,
    });
    expect(filterGroupRows([], flags, "conflict", { conflict: true }).hidden).toBe(false);
  });
});

describe("countEnvironmentStates", () => {
  it("counts conflicts and missing references", () => {
    expect(
      countEnvironmentStates({
        pendingKeys: 2,
        conflictKeys: 1,
        missingReferences: 1,
      }),
    ).toEqual({ pending: 2, conflict: 1, missing: 1 });
  });
});

describe("activeFilter", () => {
  const counts = { pending: 1, conflict: 1, missing: 0 };

  it("drops a filter whose count reached zero", () => {
    expect(activeFilter("missing", counts)).toBeNull();
    expect(activeFilter("conflict", counts)).toBe("conflict");
  });
});
