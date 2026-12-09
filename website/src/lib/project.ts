// Build time only: reads the repo checkout.
import { readFileSync } from "node:fs";
import path from "node:path";

/** The repo root; scripts run in `website/`. */
export const repoRoot = path.resolve(process.cwd(), "..");

/** `version` of mygo.json, the only place it is written (docs/release.md). */
export function readVersion(): string {
  const { version } = JSON.parse(readFileSync(path.join(repoRoot, "mygo.json"), "utf8")) as { version?: unknown };
  if (typeof version !== "string" || !/^\d+\.\d+\.\d+$/.test(version)) {
    throw new Error(`mygo.json: version ${JSON.stringify(version)} is not X.Y.Z`);
  }
  return version;
}
