// The home page's measurements, from the baselines scripts/footprint.sh and scripts/binsize.sh write in perf/
// (docs/performance.md, docs/benchmarks.md#binary-size). Parsing throws, so a changed format fails the build.

export const perfFiles = {
  desktop: "perf/footprint-baseline.txt",
  daemon: "perf/footprint-daemon-baseline.txt",
  size: "perf/binsize-baseline.txt",
} as const;

type Phase = Record<string, string>;

interface Baseline {
  /** `# key: value` header lines. */
  header: Record<string, string>;
  phases: Map<string, Phase>;
}

/** A footprint baseline: `# key: value` headers, then a `phase=… key=value …` line per phase. */
export function parseFootprint(text: string, file: string): Baseline {
  const header: Record<string, string> = {};
  const phases = new Map<string, Phase>();
  for (const line of text.split("\n")) {
    const comment = /^# (\w[\w-]*): (.+)$/.exec(line);
    if (comment) header[comment[1]!] ??= comment[2]!;
    if (!line.startsWith("phase=")) continue;
    const phase = Object.fromEntries(line.split(" ").map((pair) => pair.split("=", 2) as [string, string]));
    phases.set(phase.phase!, phase);
  }
  if (phases.size === 0) throw new Error(`${file}: no phases`);
  return { header, phases };
}

function number(baseline: Baseline, file: string, phase: string, key: string): number {
  const value = Number(baseline.phases.get(phase)?.[key]);
  if (!Number.isFinite(value)) throw new Error(`${file}: no ${key} in phase ${phase}`);
  return value;
}

function headerValue(baseline: Baseline, file: string, key: string): string {
  const value = baseline.header[key];
  if (!value) throw new Error(`${file}: no "# ${key}:" line`);
  return value;
}

/** Bytes of each program, by `program platform`. */
export function parseBinsize(text: string, file: string): Map<string, number> {
  const sizes = new Map<string, number>();
  for (const line of text.split("\n")) {
    const match = /^(\S+) (\S+\/\S+) (\d+)$/.exec(line);
    if (match) sizes.set(`${match[1]} ${match[2]}`, Number(match[3]));
  }
  if (sizes.size === 0) throw new Error(`${file}: no sizes`);
  return sizes;
}

export interface FramesRow {
  label: string;
  perMinute: number;
}

export interface Measurements {
  /** Footprint in MB. */
  desktopIdleMB: number;
  daemonIdleMB: number;
  daemonPlayingMB: number;
  /** Idle wake-ups of a paused ytmd over its phase. */
  daemonPausedWakeups: number;
  daemonPausedSecs: number;
  /** Frames a minute the Desktop draws, by what it is doing. */
  frames: FramesRow[];
  /** Bytes on darwin/arm64. */
  sizes: { program: string; bytes: number }[];
  machine: string;
  date: string;
}

const framePhases: [phase: string, label: string][] = [
  ["idle", "Idle"],
  ["paused", "Paused"],
  ["playing-focused", "Playing, focused"],
  ["playing-unfocused", "Playing, in the background"],
  ["playing-minimized", "Playing, minimized"],
];

const sizePlatform = "darwin/arm64";

export function measurements(desktopText: string, daemonText: string, sizeText: string): Measurements {
  const desktop = parseFootprint(desktopText, perfFiles.desktop);
  const daemon = parseFootprint(daemonText, perfFiles.daemon);
  const sizes = parseBinsize(sizeText, perfFiles.size);
  const d = (phase: string, key: string) => number(desktop, perfFiles.desktop, phase, key);
  const y = (phase: string, key: string) => number(daemon, perfFiles.daemon, phase, key);
  return {
    desktopIdleMB: d("idle", "MB-mean"),
    daemonIdleMB: y("ytmd-idle", "MB-mean"),
    daemonPlayingMB: y("ytmd-playing", "MB-mean"),
    daemonPausedWakeups: y("ytmd-paused", "idle-wakeups"),
    daemonPausedSecs: y("ytmd-paused", "secs"),
    // footprint.sh measures seconds, not a minute: 1799.6 reads as 1800.
    frames: framePhases.map(([phase, label]) => ({ label, perMinute: Math.round(d(phase, "frames/min")) })),
    sizes: ["desktop", "ytmd", "ytm"].map((program) => {
      const bytes = sizes.get(`${program} ${sizePlatform}`);
      if (bytes === undefined) throw new Error(`${perfFiles.size}: no ${program} ${sizePlatform}`);
      return { program, bytes };
    }),
    machine: headerValue(desktop, perfFiles.desktop, "cpu"),
    date: headerValue(desktop, perfFiles.desktop, "date").slice(0, 10),
  };
}

/** `17.4 MB`: decimal, as binsize.sh's bytes. */
export function formatMB(bytes: number): string {
  return `${(bytes / 1e6).toFixed(1)} MB`;
}
