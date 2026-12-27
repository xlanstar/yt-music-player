// Smoke tests against the built site served by `bun run preview` (docs/website.md#checks); run `bun run build` first.
import { defineConfig, devices } from "@playwright/test";

const port = 8787;

export default defineConfig({
  testDir: "e2e",
  // `.e2e.ts`, not `.test.ts` or `.spec.ts`, which `bun test` would pick up.
  testMatch: "*.e2e.ts",
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["github"], ["list"]] : "list",
  use: { baseURL: `http://localhost:${port}`, trace: "retain-on-failure" },
  projects: [
    { name: "light", use: { ...devices["Desktop Chrome"], colorScheme: "light" } },
    { name: "dark", use: { ...devices["Desktop Chrome"], colorScheme: "dark" } },
  ],
  webServer: {
    command: `bun run preview --port ${port} --strictPort`,
    url: `http://localhost:${port}/`,
    reuseExistingServer: !process.env.CI,
    timeout: 120_000,
    env: { CF_SEND_TELEMETRY: "false" },
  },
});
