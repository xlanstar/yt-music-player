import { expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import path from "node:path";

import { repoRoot } from "./project";
import { systems } from "./site";

/** The files `downloads` of scripts/release.sh prints for a version. */
function releaseDownloads(version: string): string[] {
  const script = readFileSync(path.join(repoRoot, "scripts", "release.sh"), "utf8");
  const body = /^downloads\(\) \{\n([\s\S]*?)\n\}/m.exec(script)?.[1];
  if (!body) throw new Error("scripts/release.sh has no downloads()");
  const arches = /for arch in ([\w ]+); do/.exec(body)?.[1]?.split(" ") ?? [];
  return [...body.matchAll(/echo "?([^"\n]+)"?/g)].flatMap(([, name]) => {
    const named = name!.replaceAll("$1", version);
    return named.includes("$arch") ? arches.map((arch) => named.replaceAll("$arch", arch)) : [named];
  });
}

test("every download is a file the release publishes", () => {
  const published = releaseDownloads("1.2.3");
  expect(published).toContain("YT-Music-Player-1.2.3-macos-universal.dmg");
  const offered = systems("1.2.3").flatMap((system) => system.downloads.map((download) => download.file));
  // install.sh is offered through the Linux command.
  expect(offered.toSorted()).toEqual(published.filter((file) => file !== "install.sh").toSorted());
});
