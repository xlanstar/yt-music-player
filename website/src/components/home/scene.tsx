// The Hero's scene (assets/repo-images/philosophy.md), after assets/repo-images/readme-hero.html: the Desktop and ytm
// on the horizon a halftone sun sets on, each lighting the line sung there. Still and prerendered: idle draws nothing.
import type { CSSProperties } from "react";

import appTerminal from "@/assets/app-terminal.webp";
import appWindow from "@/assets/app-window.webp";

const pitch = 8;
const radius = 212;
const reflectionRows = 12;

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
    const t = i / (reflectionRows - 1); // 0 at the horizon, 1 at the last row
    const half = radius * (0.9 - t * 0.75);
    rows.push({
      d: `M${(-half).toFixed(2)} ${y}h${(2 * half).toFixed(2)}`,
      width: 3.2 - t * 2.16,
      opacity: 1 - t * 0.78,
    });
    y += 7 + i * 2.5;
  }
  return rows;
}

const rows = sunRows();
/** The reflection's depth under the horizon, in the sun's units. */
const depth = 230;

/** How far down a capture its line sung is, in the capture's widths; its class puts that on the horizon. */
const lineAt = (ratio: number, sung: number) => ({ "--line": (ratio * sung).toFixed(4) }) as CSSProperties;

/** Lengths are in cqw, the scene's width, so it scales as one; on a phone, ytm stands over the Desktop. */
export function Scene() {
  return (
    <figure>
      <div className="@container">
        <div className="relative [--horizon:50cqw] [--r:50cqw] [--x:50cqw] max-sm:pt-[104cqw] sm:h-[40.3cqw] sm:[--horizon:21.5cqw] sm:[--r:17.9cqw] sm:[--x:82.1cqw]">
          {/* The glow, above the horizon only, and the water below, a hairline every three pixels, both across the page. */}
          <div
            className="absolute inset-x-[calc(50%-50vw)] top-[calc(var(--horizon)-var(--r)*1.6)] h-[calc(var(--r)*1.6)]"
            style={{
              background:
                "radial-gradient(calc(var(--r) * 2.2) calc(var(--r) * 1.6) at calc(50vw - 50cqw + var(--x)) 100%, var(--art-glow), transparent)",
            }}
          />
          <div className="absolute inset-x-[calc(50%-50vw)] top-(--horizon) -bottom-24 bg-[repeating-linear-gradient(to_bottom,transparent_0_2px,var(--art-water)_2px_3px)] mask-linear-[#000,transparent]" />
          <svg
            aria-hidden="true"
            className="absolute top-[calc(var(--horizon)-var(--r))] left-[calc(var(--x)-var(--r))] w-[calc(var(--r)*2)] overflow-visible"
            viewBox={`${-radius} ${-radius} ${2 * radius} ${radius + depth}`}
          >
            <g fill="none" strokeLinecap="round" className="stroke-amber">
              {rows.map((row) => (
                <path key={row.d} d={row.d} strokeWidth={row.width} opacity={row.opacity} />
              ))}
            </g>
          </svg>
          <img
            src={appWindow}
            width={1600}
            height={1003}
            alt="The Desktop's home page, playing a song, with its lyrics beside it"
            fetchPriority="high"
            className="relative w-(--w) [filter:var(--window-shadow)] [--w:100cqw] sm:absolute sm:top-[calc(var(--horizon)-var(--w)*var(--line))] sm:left-0 sm:[--w:64.2cqw]"
            style={lineAt(852 / 1360, 0.533)}
          />
          <img
            src={appTerminal}
            width={900}
            height={715}
            alt="ytm in a terminal, at the same line of the same song"
            className="absolute top-[calc(var(--horizon)-var(--w)*var(--line))] left-[calc(var(--x)-var(--w)/2)] w-(--w) [filter:var(--window-shadow)] [--w:84cqw] sm:[--w:28.7cqw]"
            style={lineAt(776 / 978, 0.4845)}
          />
        </div>
      </div>
      <figcaption className="label relative mt-8 flex flex-wrap justify-between gap-x-6 gap-y-1">
        <span>
          Fig. 1 <span className="ms-3 tracking-[0.06em] normal-case">one song, two windows, the same line</span>
        </span>
        <span>
          1:24 <span className="text-foreground">/</span> 3:47
        </span>
      </figcaption>
    </figure>
  );
}
