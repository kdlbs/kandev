import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { buttonVariants } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { Input } from "@kandev/ui/input";

afterEach(() => cleanup());

describe("shared control sizing", () => {
  it("keeps the ordinary button at desktop density and enlarges touch contexts", () => {
    const classes = buttonVariants({ size: "default" });

    expect(classes).toContain("h-7");
    expect(classes).toContain("max-md:h-11");
    expect(classes).toContain("[@media(pointer:coarse)]:h-11");
    expect(classes).toContain("max-md:min-h-[44px]");
    expect(classes).toContain("[@media(any-pointer:coarse)]:min-h-[44px]");
  });

  it("keeps the compact button variant at 24px on fine-pointer desktop", () => {
    const classes = buttonVariants({ size: "sm" });

    expect(classes).toContain("h-6");
    expect(classes).not.toContain("control-face");
    expect(classes).not.toContain("max-md:h-11");
    expect(classes).not.toContain("[@media(pointer:coarse)]:h-11");
  });

  it("shares the responsive standard classes with non-button controls", () => {
    expect(controlSizingClassName("standard")).toBe(
      "control-face h-7 max-md:h-11 [@media(pointer:coarse)]:h-11 max-md:min-h-[44px] [@media(any-pointer:coarse)]:min-h-[44px]",
    );
  });

  it("keeps touch icon controls square at 44 CSS pixels", () => {
    const classes = controlSizingClassName("icon");

    expect(classes).toContain("control-face control-face-icon");
    expect(classes).toContain("max-md:min-h-[44px]");
    expect(classes).toContain("max-md:min-w-[44px]");
    expect(classes).toContain("[@media(any-pointer:coarse)]:min-h-[44px]");
    expect(classes).toContain("[@media(any-pointer:coarse)]:min-w-[44px]");
  });

  it("keeps the painted face when a caller merges its own geometry and colors", () => {
    const classes = buttonVariants({
      variant: "outline",
      className: "phone-action h-8 rounded-full border-destructive/40",
    });

    expect(classes.split(" ")).toEqual(
      expect.arrayContaining(["control-face", "phone-action", "border", "border-destructive/40"]),
    );
  });

  it("allows fixed embedded inputs to opt out of adaptive sizing", () => {
    render(<Input data-testid="embedded-input" controlSize="none" className="h-5" />);

    const input = screen.getByTestId("embedded-input");
    expect(input.className).toContain("h-5");
    expect(input.className).not.toContain("control-face");
    expect(input.className).not.toContain("max-md:h-11");
    expect(input.className).not.toContain("[@media(pointer:coarse)]:h-11");
  });
});
