import { cn } from "cn";

// Written by scripts/brandkit.py (docs/brand.md#mark).
import mark from "../../../../assets/brand/mark.json";

/** The mark: rows in the text color, the one playing in Amber. */
export function Mark({ className }: { className?: string }) {
  return (
    <svg aria-hidden="true" className={cn("size-5", className)} viewBox={mark.viewBox}>
      <g fill="none" strokeWidth={mark.width} strokeLinecap="round">
        {mark.rows.map((row) => (
          <line
            key={row.y}
            x1={row.x1}
            x2={row.x2}
            y1={row.y}
            y2={row.y}
            className={row.playing ? "stroke-amber" : "stroke-current"}
          />
        ))}
      </g>
    </svg>
  );
}

/** The lockup: the mark, then the wordmark, about a third of the mark's width apart. */
export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2 text-base font-semibold tracking-[-0.02em]", className)}>
      <Mark />
      YT Music Player
    </span>
  );
}
