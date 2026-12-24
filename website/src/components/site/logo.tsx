// Written by scripts/brandkit.py (docs/brand.md#mark).
import mark from "../../../../assets/brand/mark.json";

/** The mark: rows in the text color, the one playing in Amber. `className` replaces the size. */
export function Mark({ className = "size-5" }: Readonly<{ className?: string }>) {
  return (
    <svg aria-hidden="true" className={className} viewBox={mark.viewBox}>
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
export function Logo() {
  return (
    <span className="inline-flex items-center gap-2 text-base font-semibold tracking-[-0.02em]">
      <Mark />
      YT Music Player
    </span>
  );
}
