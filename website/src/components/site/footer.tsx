import { githubBlob, releaseUrl, repoUrl } from "@/lib/site";

import { Mark } from "./logo";

// WCAG 2.5.8: 24px targets once links wrap on phones.
const linkClass =
  "inline-flex min-h-6 items-center rounded-sm text-muted-foreground transition-colors hover:text-foreground";

const links = [
  { label: "GitHub", href: repoUrl },
  { label: "Releases", href: releaseUrl },
  { label: "Changelog", href: githubBlob("CHANGELOG.md") },
  { label: "License", href: githubBlob("LICENSE") },
];

export function Footer() {
  return (
    <footer className="border-t">
      <div className="mx-auto flex max-w-6xl flex-col gap-4 px-6 py-8 text-sm sm:flex-row sm:items-center sm:justify-between">
        <div className="text-muted-foreground flex flex-col gap-1">
          <p className="flex items-center gap-2">
            <Mark className="text-foreground size-4" />
            YT Music Player · MIT
          </p>
          <p>Not affiliated with YouTube or Google.</p>
        </div>
        <nav aria-label="Footer" className="flex flex-wrap gap-x-5 gap-y-1">
          {links.map(({ label, href }) => (
            <a key={label} href={href} className={linkClass} target="_blank" rel="noopener noreferrer">
              {label}
            </a>
          ))}
        </nav>
      </div>
    </footer>
  );
}
