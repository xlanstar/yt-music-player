import { expect, test } from "bun:test";

import { archFrom, downloadArch, pickDownload, systemFromUserAgent } from "./platform";
import { systems } from "./site";

const firefoxLinuxArm = "Mozilla/5.0 (X11; Linux aarch64; rv:140.0) Gecko/20100101 Firefox/140.0";
const chromeWindows =
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36";

test("the system, from the user agent and userAgentData's platform", () => {
  expect(systemFromUserAgent(firefoxLinuxArm)).toBe("linux");
  expect(systemFromUserAgent(chromeWindows, "Windows")).toBe("windows");
  expect(systemFromUserAgent("Mozilla/5.0 (Linux; Android 15)")).toBe("macos");
});

test("Arm, from Firefox's user agent or Chromium's architecture", () => {
  expect(archFrom(firefoxLinuxArm)).toBe("arm64");
  // Chromium on Windows on Arm says x64 in its user agent.
  expect(archFrom(chromeWindows, "arm")).toBe("arm64");
  expect(archFrom(chromeWindows, "x86")).toBe("x64");
  expect(archFrom(chromeWindows)).toBe("x64");
});

test("each system's download for each CPU", () => {
  const [macos, linux, windows] = systems("1.2.3");
  for (const arch of ["x64", "arm64"] as const) {
    expect(pickDownload(macos!.downloads, arch)?.file).toBe("YT-Music-Player-1.2.3-macos-universal.dmg");
  }
  expect(pickDownload(linux!.downloads, "x64")?.file).toBe("YT-Music-Player-1.2.3-linux-amd64.deb");
  expect(pickDownload(linux!.downloads, "arm64")?.file).toBe("YT-Music-Player-1.2.3-linux-arm64.deb");
  expect(pickDownload(windows!.downloads, "x64")?.file).toBe("YT-Music-Player-1.2.3-windows-amd64-setup.exe");
  expect(pickDownload(windows!.downloads, "arm64")?.file).toBe("YT-Music-Player-1.2.3-windows-arm64-setup.exe");
});

test("every file but universal ones names its CPU", () => {
  for (const system of systems("1.2.3")) {
    for (const { file } of system.downloads) {
      expect(downloadArch(file) !== undefined || file.includes("universal"), file).toBe(true);
    }
  }
});
