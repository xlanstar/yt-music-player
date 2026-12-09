import { createFileRoute } from "@tanstack/react-router";
import { createServerFn } from "@tanstack/react-start";
import { staticFunctionMiddleware } from "@tanstack/start-static-server-functions";
import { ArrowUpRightIcon } from "lucide-react";
import type { ReactNode } from "react";

import appTerminal from "@/assets/app-terminal.webp";
import appWindow from "@/assets/app-window.webp";
import { Horizon } from "@/components/home/horizon";
import { HeroActions, InstallGrid } from "@/components/home/install";
import { formatMB, type Measurements } from "@/lib/perf";
import { pageHead } from "@/lib/seo";
import { essence, githubBlob, released, repoUrl, tagline, version } from "@/lib/site";
import { textLinkClass } from "@/lib/utils";

const getMeasurements = createServerFn({ method: "GET" })
  .middleware([staticFunctionMiddleware])
  .handler(async (): Promise<Measurements> => {
    const [{ readFile }, path, { repoRoot }, { measurements, perfFiles }] = await Promise.all([
      import("node:fs/promises"),
      import("node:path"),
      import("@/lib/project"),
      import("@/lib/perf"),
    ]);
    const read = (file: string) => readFile(path.join(repoRoot, file), "utf8");
    return measurements(await read(perfFiles.desktop), await read(perfFiles.daemon), await read(perfFiles.size));
  });

export const Route = createFileRoute("/")({
  loader: () => getMeasurements(),
  head: () =>
    pageHead({
      description: `${tagline} Native and drawn on the GPU, no webview; songs play on in the background when the window closes.`,
      path: "/",
    }),
  component: Home,
});

function SectionHeading({
  id,
  index,
  eyebrow,
  title,
  children,
}: {
  id: string;
  index: number;
  eyebrow: string;
  title: string;
  children?: ReactNode;
}) {
  return (
    <div className="max-w-2xl">
      <p className="label">
        {String(index).padStart(2, "0")}
        <span className="ms-4">{eyebrow}</span>
      </p>
      <h2 id={id} className="mt-4 text-3xl font-semibold tracking-tight text-balance sm:text-4xl">
        {title}
      </h2>
      {children && <p className="text-muted-foreground mt-3 text-pretty">{children}</p>}
    </div>
  );
}

function ExternalLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" className={textLinkClass}>
      {children}
    </a>
  );
}

const doors: { name: string; body: ReactNode; commands?: string[]; link: { href: string; label: string } }[] = [
  {
    name: "The Desktop",
    body: "Home, Explore, search, albums, playlists, your library and liked songs; queue, shuffle, repeat and media keys. Native and drawn on the GPU with MyGo: no webview, no Electron.",
    link: { href: githubBlob("docs/theme.md"), label: "Themes, or your own" },
  },
  {
    name: "ytm",
    body: "The player in a terminal, with covers where the terminal shows images, and a command line for scripts.",
    commands: ["ytm status --json", "ytm play | pause | next | prev", "ytm volume 50"],
    link: { href: `${repoUrl}#background-player-and-ytm`, label: "Using ytm" },
  },
  {
    name: "ytmd",
    body: "The background player both of them control. It plays on when the window closes or the app quits, answers the media keys, and, paused, wakes nothing.",
    link: { href: githubBlob("docs/daemon.md"), label: "How it works" },
  },
];

function Home() {
  const m = Route.useLoaderData();
  const maxFrames = Math.max(...m.frames.map((row) => row.perMinute));
  return (
    <main>
      <section className="border-b">
        <div className="mx-auto max-w-6xl px-6 pt-10 pb-12 sm:pt-14">
          <div className="label flex flex-wrap justify-between gap-x-6 gap-y-1">
            <span>{released ? `Version ${version}` : "Not released yet"}</span>
            <span>macOS · Linux · Windows</span>
          </div>
          <h1 className="-ms-1 mt-10 text-7xl font-medium tracking-[-0.045em] sm:text-8xl lg:text-9xl">{essence}</h1>
          <p className="mt-5 text-xl font-light text-balance sm:text-2xl">Close the window. The music stays.</p>
          <p className="text-muted-foreground mt-4 max-w-xl text-pretty">
            YT Music Player is a lightweight YouTube Music player for macOS, Linux and Windows. Songs play in a small
            background player, so closing the window never stops the music, and an idle player draws and wakes nothing.
          </p>
          <div className="mt-8">
            <HeroActions />
          </div>
          <div className="mt-14 sm:mt-16">
            <Horizon />
          </div>
        </div>
      </section>

      <section aria-labelledby="doors" className="border-b">
        <div className="mx-auto max-w-6xl px-6 py-20">
          <SectionHeading id="doors" index={1} eyebrow="One player, three doors" title="The window is only a door.">
            The Desktop and ytm, the player in a terminal, both control ytmd, which plays. Open either, close either:
            the same song, the same queue.
          </SectionHeading>
          <figure className="mt-12">
            <div className="relative pe-[12%] pb-[14%]">
              <img
                src={appWindow}
                width={1600}
                height={1012}
                alt="The Desktop's home page, playing a song, with the queue beside it"
                loading="lazy"
                decoding="async"
                className="w-full [filter:var(--window-shadow)]"
              />
              <img
                src={appTerminal}
                width={960}
                height={569}
                alt="ytm in a terminal, showing the same song and queue"
                loading="lazy"
                decoding="async"
                className="absolute right-0 bottom-0 w-[46%] [filter:var(--window-shadow)]"
              />
            </div>
            <figcaption className="label mt-6">
              Fig. 1 <span className="ms-3 tracking-[0.06em] normal-case">the Desktop, and ytm beside it</span>
            </figcaption>
          </figure>
          <ul className="mt-16 grid gap-x-10 gap-y-10 md:grid-cols-3">
            {doors.map(({ name, body, commands, link }) => (
              <li key={name} className="flex flex-col gap-3 border-t pt-5">
                <h3 className={name === "The Desktop" ? "font-semibold" : "font-mono font-medium"}>{name}</h3>
                <p className="text-muted-foreground text-sm leading-6">{body}</p>
                {commands && (
                  <pre className="bg-card rounded-lg border px-4 py-3 font-mono text-xs leading-6">
                    {commands.map((command) => `$ ${command}`).join("\n")}
                  </pre>
                )}
                <a
                  href={link.href}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="-my-2 inline-flex items-center gap-1 self-start rounded-sm py-2 text-sm font-medium underline-offset-4 hover:underline"
                >
                  {link.label}
                  <ArrowUpRightIcon className="size-3.5" aria-hidden="true" />
                </a>
              </li>
            ))}
          </ul>
        </div>
      </section>

      <section aria-labelledby="measured" className="border-b">
        <div className="mx-auto max-w-6xl px-6 py-20">
          <SectionHeading id="measured" index={2} eyebrow="Measured" title="Wakes nothing when idle.">
            Tested on {m.machine.replace(/,.*/, "")}.
          </SectionHeading>
          <dl className="mt-12 grid grid-cols-2 gap-x-10 gap-y-10 lg:grid-cols-4">
            {[
              { value: m.desktopIdleMB, unit: "MB", label: "The Desktop, idle" },
              { value: m.daemonIdleMB, unit: "MB", label: `idle daemon; ${m.daemonPlayingMB} MB playing` },
              {
                value: m.frames.find((row) => row.label === "Idle")!.perMinute,
                unit: "frames",
                label: "A minute, idle",
              },
              {
                value: m.daemonPausedWakeups,
                unit: "wake-ups",
                label: `paused daemon, over ${m.daemonPausedSecs} s`,
              },
            ].map(({ value, unit, label }) => (
              <div key={label} className="flex flex-col-reverse gap-2 border-t pt-5">
                <dt className="text-muted-foreground text-sm">{label}</dt>
                <dd className="flex items-baseline gap-2">
                  <span className="font-mono text-4xl font-medium tracking-tight tabular-nums">{value}</span>
                  <span className="label">{unit}</span>
                </dd>
              </div>
            ))}
          </dl>
          <div className="mt-16 grid gap-x-10 gap-y-12 lg:grid-cols-[2fr_1fr]">
            <div>
              <h3 className="label">Frames the Desktop draws a minute</h3>
              {/* Rows like the mark's; the one playing in Amber. */}
              <ul className="mt-6 flex flex-col gap-4">
                {m.frames.map((row) => (
                  <li key={row.label} className="grid grid-cols-[minmax(0,11rem)_1fr_2.5rem] items-center gap-4">
                    <span className="text-muted-foreground text-sm">{row.label}</span>
                    <span className="h-2.5">
                      <span
                        className={`block h-full min-w-2.5 rounded-full ${row.perMinute === maxFrames ? "bg-amber" : "bg-foreground"}`}
                        style={{ width: `${(row.perMinute / maxFrames) * 100}%` }}
                      />
                    </span>
                    <span className="text-end font-mono text-sm tabular-nums">{row.perMinute}</span>
                  </li>
                ))}
              </ul>
              <p className="text-muted-foreground mt-6 text-sm">
                Playing, it draws one frame for each second the progress bar moves, and none where no one sees it.
              </p>
            </div>
            <div>
              <h3 className="label">Size on macOS, Apple silicon</h3>
              <dl className="mt-6 flex flex-col gap-4">
                {m.sizes.map(({ program, bytes }) => (
                  <div key={program} className="flex items-baseline justify-between gap-4 border-b pb-3">
                    <dt className="font-mono text-sm">{program === "desktop" ? "The Desktop" : program}</dt>
                    <dd className="font-mono text-sm tabular-nums">{formatMB(bytes)}</dd>
                  </div>
                ))}
              </dl>
            </div>
          </div>
        </div>
      </section>

      <section aria-labelledby="install">
        <div className="mx-auto max-w-6xl px-6 py-20">
          <SectionHeading id="install" index={3} eyebrow="Install" title="Free, open source, and updates itself.">
            {released ? (
              <>
                Version {version}; its files and checksums are on{" "}
                <ExternalLink href={`${repoUrl}/releases/tag/v${version}`}>GitHub</ExternalLink>.
              </>
            ) : (
              "Downloads appear with the first release."
            )}
          </SectionHeading>
          <div className="mt-12">
            <InstallGrid />
          </div>
          <div className="bg-card mt-16 max-w-3xl rounded-xl border p-6">
            <h3 className="font-semibold">Sign in</h3>
            <p className="text-muted-foreground mt-2 text-sm leading-6">
              In your browser's developer tools, copy the <code className="font-mono">Cookie</code> header of any{" "}
              <code className="font-mono">music.youtube.com</code> request and paste it into the app's sign-in sheet, or
              pipe it to <code className="font-mono">ytm login</code>. It stays on your computer: in the macOS Keychain,
              or a private file in your config directory elsewhere.
            </p>
          </div>
        </div>
      </section>
    </main>
  );
}
