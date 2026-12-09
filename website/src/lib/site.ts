export const siteName = "YT Music Player";
export const siteUrl = "https://yt-music-player.lanstar.dev";
/** docs/brand.md#essence */
export const essence = "Plays on.";
export const tagline = "A lightweight YouTube Music player for macOS, Linux and Windows.";
export const repo = "xlanstar/yt-music-player";
export const repoUrl = `https://github.com/${repo}`;

// `typeof` keeps modules loadable outside Vite (bun test, config files).
export const version = typeof __APP_VERSION__ === "string" ? __APP_VERSION__ : "0.0.0";
export const released = version !== "0.0.0";
export const gitRef = released ? `v${version}` : "main";
export const releaseUrl = released ? `${repoUrl}/releases/tag/v${version}` : `${repoUrl}/releases`;

/** A file of the repo on GitHub, at the version the site was built for. */
export function githubBlob(path: string): string {
  return `${repoUrl}/blob/${gitRef}/${path}`;
}

export type SystemId = "macos" | "linux" | "windows";

export interface Download {
  label: string;
  file: string;
}

export interface System {
  id: SystemId;
  name: string;
  requires: string;
  command?: string;
  downloads: Download[];
  notes: string[];
}

/** The files people install from, named as `downloads` of scripts/release.sh (checked by site.test.ts). */
export function systems(v = version): System[] {
  const file = (name: string) => `YT-Music-Player-${v}-${name}`;
  return [
    {
      id: "macos",
      name: "macOS",
      requires: "macOS 12 or later, Apple silicon or Intel",
      command: "brew install --cask xlanstar/tap/yt-music-player",
      downloads: [{ label: "Universal", file: file("macos-universal.dmg") }],
      notes: ["Signed and notarized."],
    },
    {
      id: "linux",
      name: "Linux",
      requires: "amd64 or arm64, GTK 3, and PulseAudio, PipeWire or ALSA",
      command: `curl -fsSL ${repoUrl}/releases/latest/download/install.sh | sh`,
      downloads: [
        { label: "amd64 .deb", file: file("linux-amd64.deb") },
        { label: "arm64 .deb", file: file("linux-arm64.deb") },
        { label: "amd64 .rpm", file: file("linux-amd64.rpm") },
        { label: "arm64 .rpm", file: file("linux-arm64.rpm") },
      ],
      notes: ["The .deb and .rpm update through apt and dnf."],
    },
    {
      id: "windows",
      name: "Windows",
      requires: "Windows 10 or later, x64 or Arm",
      command: "winget install xlanstar.YTMusicPlayer",
      downloads: [
        { label: "x64", file: file("windows-amd64-setup.exe") },
        { label: "Arm", file: file("windows-arm64-setup.exe") },
      ],
      notes: ["Not code-signed: in SmartScreen, choose More info, then Run anyway.", "No media keys yet."],
    },
  ];
}

export function downloadUrl(file: string, v = version): string {
  return `${repoUrl}/releases/download/v${v}/${file}`;
}
