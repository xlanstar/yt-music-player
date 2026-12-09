import { Link } from "@tanstack/react-router";
import { ArrowDownIcon, DownloadIcon } from "lucide-react";
import { useSyncExternalStore } from "react";

import { CopyButton } from "@/components/copy-button";
import { buttonVariants } from "@/components/ui/button-variants";
import { downloadUrl, released, releaseUrl, type System, type SystemId, systems } from "@/lib/site";

const all = systems();

function detectSystem(): SystemId {
  const nav = navigator as Navigator & { userAgentData?: { platform: string } };
  const platform = `${nav.userAgentData?.platform ?? ""} ${navigator.userAgent}`;
  if (/win/i.test(platform)) return "windows";
  if (/linux|x11|cros/i.test(platform) && !/android/i.test(platform)) return "linux";
  return "macos";
}

/** The visitor's system; the prerendered page offers macOS, the first in the README. */
function useSystem(): System {
  const id = useSyncExternalStore(
    () => () => {},
    detectSystem,
    () => "macos" as const,
  );
  return all.find((system) => system.id === id)!;
}

export function Command({ command }: { command: string }) {
  return (
    <div className="bg-card flex max-w-full items-center gap-2 rounded-lg border py-1 ps-4 pe-1 font-mono text-sm shadow-xs/5">
      <span className="text-muted-foreground self-start py-px leading-6 select-none">$</span>
      {/* Wraps instead of truncating, so phones show the whole command. */}
      <code className="min-w-0 py-px leading-6 wrap-anywhere">{command}</code>
      <CopyButton text={() => command} label="Copy command" variant="ghost" size="icon-sm" />
    </div>
  );
}

/** The Hero's download for the visitor's system, and the way to the others. */
export function HeroActions() {
  const system = useSystem();
  if (!released) {
    return (
      <div className="flex flex-wrap items-center gap-3">
        <a href={releaseUrl} className={buttonVariants({ size: "lg" })}>
          Not released yet: follow on GitHub
        </a>
      </div>
    );
  }
  const [first] = system.downloads;
  return (
    <div className="flex flex-wrap items-center gap-3">
      {first && (
        <a href={downloadUrl(first.file)} className={buttonVariants({ size: "lg" })}>
          <DownloadIcon />
          Download for {system.name}
        </a>
      )}
      {system.command && <Command command={system.command} />}
      <Link to="/" hash="install" className={buttonVariants({ size: "lg", variant: "ghost" })}>
        Other systems
        <ArrowDownIcon />
      </Link>
    </div>
  );
}

/** Every system: its requirements, command, downloads and what to know. */
export function InstallGrid() {
  return (
    <ul className="grid gap-x-10 gap-y-12 md:grid-cols-3">
      {all.map((system) => (
        <li key={system.id} className="flex min-w-0 flex-col gap-4 border-t pt-5">
          <div>
            <h3 className="text-xl font-semibold tracking-tight">{system.name}</h3>
            <p className="text-muted-foreground mt-1 text-sm">{system.requires}</p>
          </div>
          {system.command && <Command command={system.command} />}
          {released && (
            <div className="flex flex-wrap gap-2">
              {system.downloads.map((download) => (
                <a
                  key={download.file}
                  href={downloadUrl(download.file)}
                  className={buttonVariants({ variant: "outline" })}
                >
                  <DownloadIcon />
                  {download.label}
                </a>
              ))}
            </div>
          )}
          <ul className="text-muted-foreground flex flex-col gap-1 text-sm">
            {system.notes.map((note) => (
              <li key={note}>{note}</li>
            ))}
          </ul>
        </li>
      ))}
    </ul>
  );
}
