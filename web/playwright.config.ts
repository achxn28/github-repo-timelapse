import { defineConfig, devices } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  workers: 1,
  use: { ...devices["Desktop Chrome"], baseURL: "http://127.0.0.1:3181", trace: "retain-on-failure" },
  webServer: [
    {
      command: "exec node e2e/start-api.mjs",
      url: "http://127.0.0.1:3180/healthz",
      timeout: 120_000,
      gracefulShutdown: { signal: "SIGTERM", timeout: 5_000 },
    },
    {
      command: "npm run dev -- --port 3181",
      url: "http://127.0.0.1:3181",
      env: { TIMELAPSE_API_ORIGIN: "http://127.0.0.1:3180", NEXT_TELEMETRY_DISABLED: "1" },
      timeout: 120_000,
    },
  ],
});
