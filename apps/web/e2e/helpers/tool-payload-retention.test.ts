import { describe, expect, it, vi } from "vitest";
import type { Page } from "@playwright/test";
import { CLEANUP_API, withRetentionPolicyRestore } from "./tool-payload-retention";

vi.mock("@playwright/test", async () => ({
  expect: (await import("vitest")).expect,
}));

type Schedule = {
  revision: number;
  enabled: boolean;
  scope?: string;
  age?: { value: number; unit: string };
  categories?: { id: string; enabled: boolean }[];
  backup_choice?: string;
};

function scheduleServer() {
  let schedule: Schedule = { revision: 0, enabled: false };
  let rejectWrites = false;
  const get = async () => ({
    ok: () => true,
    text: async () => JSON.stringify({ supported: true, schedule }),
    json: async () => ({ supported: true, schedule: structuredClone(schedule) }),
  });
  const put = async (_url: string, { data }: { data: Schedule }) => {
    const conflict = rejectWrites || data.revision !== schedule.revision;
    if (!conflict) {
      schedule = { ...structuredClone(data), revision: schedule.revision + 1 };
    }
    return {
      status: () => (conflict ? 409 : 200),
      ok: () => !conflict,
      text: async () => (conflict ? "schedule revision conflict" : JSON.stringify({ schedule })),
      json: async () => ({ schedule: structuredClone(schedule) }),
    };
  };
  return {
    page: { request: { get, put } } as unknown as Page,
    changeSchedule: async () => {
      await put(`${CLEANUP_API}/schedule`, {
        data: {
          revision: 0,
          enabled: true,
          scope: "finished_or_archived",
          age: { value: 30, unit: "days" },
          categories: [{ id: "tool_payloads", enabled: true }],
          backup_choice: "skip",
        },
      });
      await put(`${CLEANUP_API}/schedule`, { data: { revision: 1, enabled: false } });
    },
    failRestoration: () => {
      rejectWrites = true;
    },
    schedule: () => structuredClone(schedule),
  };
}

describe("cleanup schedule restoration", () => {
  it("restores saved values using the revision after intervening schedule updates", async () => {
    const server = scheduleServer();
    const result = await withRetentionPolicyRestore(server.page, async () => {
      await server.changeSchedule();
      return "retained amounts unchanged";
    });

    expect(result).toBe("retained amounts unchanged");
    expect(server.schedule()).toEqual({ revision: 3, enabled: false });
  });

  it("keeps the original assertion when restoration also fails", async () => {
    const server = scheduleServer();
    const original = new Error("retained amounts changed");
    const failure = await withRetentionPolicyRestore(server.page, async () => {
      server.failRestoration();
      throw original;
    }).catch((error: unknown) => error);

    expect(failure).toBeInstanceOf(AggregateError);
    const errors = (failure as AggregateError).errors;
    expect(errors).toHaveLength(2);
    expect(errors[0]).toBe(original);
    expect(errors[1].message).toContain("schedule revision conflict");
  });

  it("rethrows the original failure after successful restoration", async () => {
    const server = scheduleServer();
    const original = new Error("native amount assertion");
    await expect(
      withRetentionPolicyRestore(server.page, async () => {
        throw original;
      }),
    ).rejects.toBe(original);
  });
});
