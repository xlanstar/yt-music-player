/// <reference types="vite/client" />

// Replaced by Vite `define`, from mygo.json.
declare const __APP_VERSION__: string;

declare module "virtual:measurements" {
  /** perf/'s baselines, read at build time (`lib/vite-measurements.ts`). */
  const measurements: import("./lib/perf").Measurements;
  export default measurements;
}
