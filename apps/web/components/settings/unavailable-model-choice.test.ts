import { describe, expect, it } from "vitest";

import { unavailableModelChoice, unavailableModelPatch } from "./unavailable-model-choice";

describe("unavailableModelChoice", () => {
  it.each([
    [{ require_exact_model: true, auto_fallback: true, fallback_model: "a" }, "stop"],
    [{ auto_fallback: true, fallback_model: "a" }, "auto"],
    [{ fallback_model: "a" }, "another"],
    [{}, "default"],
  ] as const)("reads %o as %s", (stored, choice) => {
    expect(unavailableModelChoice(stored)).toBe(choice);
  });

  it.each([
    ["default", { require_exact_model: false, auto_fallback: false, fallback_model: "" }],
    ["another", { require_exact_model: false, auto_fallback: false }],
    ["auto", { require_exact_model: false, auto_fallback: true }],
    ["stop", { require_exact_model: true, auto_fallback: false }],
  ] as const)("writes %s, clearing the model only for the default", (choice, patch) => {
    expect(unavailableModelPatch(choice)).toEqual(patch);
  });
});
