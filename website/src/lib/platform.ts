// The visitor's system and CPU, for the Hero's download (docs/website.md#home-page).
import type { Download, SystemId } from "./site";

export type Arch = "x64" | "arm64";

export function systemFromUserAgent(userAgent: string, platform = ""): SystemId {
  const text = `${platform} ${userAgent}`;
  if (/win/i.test(text)) return "windows";
  if (/linux|x11|cros/i.test(text) && !/android/i.test(text)) return "linux";
  return "macos";
}

/**
 * Arm when either source says so. Firefox on Linux names the CPU in its user agent (`Linux aarch64`); Chromium freezes
 * it to x86_64 and on Windows to x64, but tells the truth in `userAgentData`'s `architecture` (`arm`), which Firefox
 * and Safari lack.
 */
export function archFrom(userAgent: string, architecture?: string): Arch {
  return architecture === "arm" || /aarch64|arm64|armv8/i.test(userAgent) ? "arm64" : "x64";
}

/** The CPU a file is built for, from its name: `-arm64` or `-amd64`; none for universal ones. */
export function downloadArch(file: string): Arch | undefined {
  const match = /-(amd64|arm64)[-.]/.exec(file);
  if (!match) return undefined;
  return match[1] === "arm64" ? "arm64" : "x64";
}

/** The first download for `arch`, else the first, such as macOS's universal one. */
export function pickDownload(downloads: readonly Download[], arch: Arch): Download | undefined {
  return downloads.find((download) => downloadArch(download.file) === arch) ?? downloads[0];
}

interface UserAgentData {
  platform: string;
  getHighEntropyValues?(hints: string[]): Promise<{ architecture?: string }>;
}

function userAgentData(): UserAgentData | undefined {
  return (navigator as Navigator & { userAgentData?: UserAgentData }).userAgentData;
}

export function detectSystem(): SystemId {
  return systemFromUserAgent(navigator.userAgent, userAgentData()?.platform);
}

export async function detectArch(): Promise<Arch> {
  const architecture = await userAgentData()
    ?.getHighEntropyValues?.(["architecture"])
    .then((values) => values.architecture)
    .catch(() => undefined);
  return archFrom(navigator.userAgent, architecture);
}
