// The brand's scene (assets/repo-images/philosophy.md), after assets/repo-images/art.js: a halftone sun standing on
// a song's timeline at 1:24 of 3:47, its reflection in rows below. Still and prerendered: idle draws nothing.
import type { CSSProperties } from "react";

const pitch = 8;
const radius = 176;
const reflectionRows = 7;
const song = 227;
const playhead = 84;

const format = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;

interface Row {
  d: string;
  width: number;
  opacity?: number;
}

/** A row of dots or dashes as one path: a zero-length segment with round caps is a dot. */
function sunRows(): Row[] {
  const rows: Row[] = [];
  for (let i = 0; ; i++) {
    const h = pitch / 2 + i * pitch;
    if (h >= radius) break;
    const t = h / radius; // 0 at the horizon, 1 at the top
    const dot = (pitch / 2) * (0.08 + 0.6 * (1 - t) ** 1.2);
    if (dot < 0.32) continue;
    // 0 a round dot, 1 touching its neighbours: the light become a queue.
    const reach = Math.min(1, Math.max(0, (0.3 - t) / 0.22)) * (pitch / 2);
    const n = Math.floor((Math.sqrt(radius ** 2 - h ** 2) - dot) / pitch);
    const segments =
      reach === pitch / 2
        ? [[-n * pitch - reach, 2 * (n * pitch + reach)]]
        : Array.from({ length: 2 * n + 1 }, (_, k) => [(k - n) * pitch - reach, 2 * reach]);
    rows.push({
      d: segments.map(([x, length]) => `M${x!.toFixed(2)} ${-h}h${length!.toFixed(2)}`).join(""),
      width: 2 * dot,
    });
  }
  // The reflection: rows that shorten, thin and fade as they fall, like the mark's.
  for (let i = 0, y = 9; i < reflectionRows; i++) {
    const half = radius * (0.9 - i * 0.125);
    rows.push({
      d: `M${(-half).toFixed(2)} ${y}h${(2 * half).toFixed(2)}`,
      width: 3.2 - i * 0.36,
      opacity: 1 - i * 0.13,
    });
    y += 7 + i * 2.5;
  }
  return rows;
}

const rows = sunRows();
const depth = 96;
const ticks = Array.from({ length: Math.floor((song - 1) / 10) }, (_, i) => (i + 1) * 10);
const at = (s: number) => `${((s / song) * 100).toFixed(3)}%`;

/** The sun's half width with its margin, in px; the timeline parts around it. */
const sunHalf = "var(--sun-half)";
const parted = `linear-gradient(to right, #000 calc(${at(playhead)} - ${sunHalf}), transparent 0 calc(${at(playhead)} + ${sunHalf}), #000 0)`;

export function Horizon() {
  return (
    <figure
      aria-hidden="true"
      className="relative h-[calc(var(--sun-half)+var(--below)+2rem)] select-none [--below:calc(var(--sun-half)*0.56)] [--sun-half:7.5rem] sm:[--sun-half:10rem] lg:[--sun-half:11.5rem]"
    >
      {/* The glow, above the horizon only, so the water reads darker than the sky. */}
      <div
        className="absolute inset-x-0 top-0 bottom-(--below)"
        style={{
          // An ellipse, as the figure is shorter than the glow is wide.
          background: `radial-gradient(calc(${sunHalf} * 2.2) calc(${sunHalf} + 2rem) at ${at(playhead)} 100%, var(--art-glow), transparent)`,
        }}
      />
      {/* The water: a hairline every three pixels, fading toward the viewer. */}
      <div
        className="absolute inset-x-0 bottom-0 h-(--below) bg-[repeating-linear-gradient(to_bottom,transparent_0_2px,var(--art-water)_2px_3px)]"
        style={{ maskImage: "linear-gradient(#000, transparent)" }}
      />
      <svg
        className="absolute bottom-[calc(var(--below)-var(--sun-half)*96/184)] w-[calc(var(--sun-half)*2)] -translate-x-1/2 overflow-visible"
        style={{ left: at(playhead) } as CSSProperties}
        viewBox={`${-radius - pitch} ${-radius} ${2 * (radius + pitch)} ${radius + depth}`}
      >
        <g fill="none" strokeLinecap="round" className="stroke-amber">
          {rows.map((row) => (
            <path key={row.d} d={row.d} strokeWidth={row.width} opacity={row.opacity} />
          ))}
        </g>
      </svg>
      {/* The timeline: played in Amber up to the sun, the rest a hairline; ticks every 10 s, longer each minute. */}
      <div className="absolute inset-x-0 bottom-(--below)">
        <div
          className="bg-amber absolute left-0 h-0.5 -translate-y-1/2"
          style={{ width: `calc(${at(playhead)} - ${sunHalf})` }}
        />
        <div className="bg-art-line absolute inset-x-0 h-px" style={{ maskImage: parted }} />
        <div className="absolute inset-x-0" style={{ maskImage: parted }}>
          {ticks.map((s) => (
            <span
              key={s}
              className={`bg-art-tick absolute top-0 w-px ${s % 60 === 0 ? "h-[7px]" : "h-[3px]"}`}
              style={{ left: at(s) }}
            />
          ))}
        </div>
        <span className="bg-art-tick absolute -top-1 left-0 h-[11px] w-px" />
        <span className="bg-art-tick absolute -top-1 right-0 h-[11px] w-px" />
        <span className="label absolute top-4 left-0">{format(0)}</span>
        <span className="label absolute top-4 right-0 -me-[0.16em]">{format(song)}</span>
      </div>
      <span className="label absolute top-0 right-0 -me-[0.16em]">
        {format(playhead)} <span className="text-foreground">/</span> {format(song)}
      </span>
    </figure>
  );
}
