import { describe, expect, it } from "vitest";
import { cardReadsTasks } from "./chat-card-data-access";

describe("cardReadsTasks", () => {
  it.each([
    [undefined, false],
    ["", false],
    ["tasks", true],
    ["tasks tasks.write", true],
    ["tasks.write", false],
  ])("returns %s -> %s", (data, expected) => {
    expect(cardReadsTasks(data)).toBe(expected);
  });
});
