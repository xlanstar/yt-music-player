import { expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import path from "node:path";

import { formatMB, measurements, parseFootprint, perfFiles } from "./perf";
import { repoRoot } from "./project";

const read = (file: string) => readFileSync(path.join(repoRoot, file), "utf8");

test("the committed baselines parse", () => {
  const m = measurements(read(perfFiles.desktop), read(perfFiles.daemon), read(perfFiles.size));
  expect(m.desktopIdleMB).toBeGreaterThan(0);
  expect(m.daemonIdleMB).toBeGreaterThan(0);
  expect(m.frames.map((row) => row.label)).toContain("Idle");
  expect(m.sizes.map((size) => size.program)).toEqual(["desktop", "ytmd", "ytm"]);
  expect(m.date).toMatch(/^\d{4}-\d{2}-\d{2}$/);
});

test("a baseline without the phase fails", () => {
  const desktop = "# cpu: M1\n# date: 2026-01-01T00:00:00Z\nphase=idle frames/min=0 MB-mean=60\n";
  expect(() => measurements(desktop, read(perfFiles.daemon), read(perfFiles.size))).toThrow(
    "perf/footprint-baseline.txt: no frames/min in phase paused",
  );
  expect(() => parseFootprint("# nothing\n", "x.txt")).toThrow("x.txt: no phases");
});

test("formatMB", () => {
  expect(formatMB(17_427_378)).toBe("17.4 MB");
});
