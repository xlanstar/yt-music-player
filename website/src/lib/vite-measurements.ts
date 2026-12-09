// Build time only: the home page's measurements as a module of data (docs/website.md#load).
import { readFileSync } from "node:fs";
import path from "node:path";

import type { Plugin } from "vite";

import { measurements, perfFiles } from "./perf.ts";

const id = "virtual:measurements";
const resolved = `\0${id}`;

/** `virtual:measurements`, from perf/ under `repoRoot`; `vite dev` reloads when a baseline changes. */
export function measurementsModule(repoRoot: string): Plugin {
  return {
    name: "measurements",
    resolveId: (source) => (source === id ? resolved : undefined),
    load(module) {
      if (module !== resolved) return;
      const read = (file: string) => {
        const full = path.join(repoRoot, file);
        this.addWatchFile(full);
        return readFileSync(full, "utf8");
      };
      const m = measurements(read(perfFiles.desktop), read(perfFiles.daemon), read(perfFiles.size));
      return `export default ${JSON.stringify(m)};`;
    },
  };
}
