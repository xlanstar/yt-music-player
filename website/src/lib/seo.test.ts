import { expect, test } from "bun:test";
import { readFileSync } from "node:fs";

import { pageHead } from "./seo";
import { siteUrl } from "./site";

const meta = (key: string) => {
  const tags = pageHead({ title: "Not found", description: "Gone.", path: "/404" });
  return tags.meta.find((tag) => ("property" in tag && tag.property === key) || ("name" in tag && tag.name === key));
};

test("X card mirrors Open Graph", () => {
  expect(meta("twitter:card")?.content).toBe("summary_large_image");
  for (const key of ["title", "description", "image", "image:alt"]) {
    expect(meta(`twitter:${key}`)?.content).toBe(meta(`og:${key}`)!.content);
  }
  expect(meta("twitter:title")?.content).toBe("Not found · YT Music Player");
  expect(meta("twitter:image")?.content).toBe(`${siteUrl}/og.jpg`);
});

/** Width and height of a JPEG, from its start-of-frame segment. */
function jpegSize(bytes: Uint8Array): [number, number] {
  for (let i = 2; i < bytes.length;) {
    const marker = bytes[i + 1]!;
    const length = (bytes[i + 2]! << 8) | bytes[i + 3]!;
    if (marker >= 0xc0 && marker <= 0xc3) {
      return [(bytes[i + 7]! << 8) | bytes[i + 8]!, (bytes[i + 5]! << 8) | bytes[i + 6]!];
    }
    i += 2 + length;
  }
  throw new Error("no start of frame");
}

test("og:image declares the size of public/og.jpg", () => {
  const [width, height] = jpegSize(readFileSync("public/og.jpg"));
  expect(meta("og:image:width")?.content).toBe(String(width));
  expect(meta("og:image:height")?.content).toBe(String(height));
});

test("the home page's canonical URL has no trailing slash", () => {
  expect(pageHead({ path: "/" }).links[0]?.href).toBe(siteUrl);
});
