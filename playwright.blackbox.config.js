// @ts-check

import { defineConfig } from "@playwright/test";

export default defineConfig({
  outputDir: "./test-results/blackbox",
  testDir: "./tests/blackbox",
  timeout: 180000,
  workers: 1,
  fullyParallel: false,
  reporter: "list",
  use: {
    browserName: "chromium",
    // Each test stack creates its own certificate. Chromium cannot trust a new root for one run.
    ignoreHTTPSErrors: true,
    screenshot: "only-on-failure",
    trace: "retain-on-failure",
  },
});
