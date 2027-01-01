import { describe, expect, it } from "vitest";
import { formatBinaryBytes } from "./format-binary-bytes";

describe("formatBinaryBytes", () => {
  it("uses IEC symbols with locale-formatted values", () => {
    expect(formatBinaryBytes(9.1 * 1024 ** 3, "en")).toBe("9.1 GiB");
    expect(formatBinaryBytes(9.1 * 1024 ** 3, "de")).toBe("9,1 GiB");
  });

  it("formats large capacities with larger IEC symbols", () => {
    expect(formatBinaryBytes(1024 ** 5, "en")).toBe("1 PiB");
    expect(formatBinaryBytes(8 * 1024 ** 8, "en")).toBe("8 YiB");
  });
});
