import { defineConfig } from "@playwright/test";
import baseConfig from "./playwright.config";

export default defineConfig({
  ...baseConfig,
  globalSetup: undefined,
  timeout: 120_000,
  use: { ...baseConfig.use, trace: "on" },
});
