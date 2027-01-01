import { describe, expect, it } from "vitest";
import { dockerStorageFieldErrors, hasDockerStorageError } from "./docker-storage-validation";

const blank = {
  dockerMemoryLimit: "",
  dockerTmpSize: "",
  dockerLogMaxSize: "",
  dockerLogMaxFiles: "",
};
const sizeFields = ["dockerMemoryLimit", "dockerTmpSize", "dockerLogMaxSize"] as const;

describe("dockerStorageFieldErrors", () => {
  it.each(["", "  ", "1024", "512m", "10g", " 1.5G ", "2 gb", "100MiB", "64b", "1t"])(
    "accepts the size %j that the daemon parser accepts",
    (value) => {
      for (const field of sizeFields) {
        expect(dockerStorageFieldErrors({ ...blank, [field]: value })[field]).toBe(false);
      }
    },
  );

  it.each(["lots", "0", "0g", "-1", "10x", "10gg", "g", "1e3g", "10  g", "5ki", "1.2.3m"])(
    "rejects the size %j",
    (value) => {
      for (const field of sizeFields) {
        expect(dockerStorageFieldErrors({ ...blank, [field]: value })[field]).toBe(true);
      }
    },
  );

  it.each([
    ["", false],
    ["1", false],
    [" 3 ", false],
    ["0", true],
    ["-2", true],
    ["2.5", true],
    ["many", true],
  ])("checks the log file count %j", (value, invalid) => {
    const errors = dockerStorageFieldErrors({ ...blank, dockerLogMaxFiles: value });
    expect(errors.dockerLogMaxFiles).toBe(invalid);
    expect(hasDockerStorageError({ ...blank, dockerLogMaxFiles: value })).toBe(invalid);
  });
});
