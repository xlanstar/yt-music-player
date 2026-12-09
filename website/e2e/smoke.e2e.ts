// Smoke tests of the built site (docs/website.md#checks): pages render without errors, and the headers are as set.
import { type Browser, expect, type Page, test } from "@playwright/test";

import { readVersion } from "../src/lib/project";
import { downloadUrl, siteUrl, systems } from "../src/lib/site";

/** Paths of `sitemap.xml`, which lists every HTML page. */
async function sitemapPaths(page: Page): Promise<string[]> {
  const xml = await (await page.request.get("/sitemap.xml")).text();
  return [...xml.matchAll(/<loc>([^<]+)<\/loc>/g)].map(([, loc]) => loc!.slice(siteUrl.length) || "/");
}

/** Console errors, CSP violations among them, and uncaught exceptions of `page`. */
function collectErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on("console", (message) => {
    if (message.type() === "error") errors.push(message.text());
  });
  page.on("pageerror", (error) => errors.push(String(error)));
  return errors;
}

test("every page renders without errors", async ({ page }) => {
  const errors = collectErrors(page);
  for (const path of await sitemapPaths(page)) {
    await test.step(path, async () => {
      const response = await page.goto(path, { waitUntil: "networkidle" });
      expect(response?.status()).toBe(200);
      await expect(page.locator("h1").first()).toBeVisible();
      // The lazy images load, under the CSP.
      for (const image of await page.locator("main img").all()) {
        await image.scrollIntoViewIfNeeded();
        await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
      }
      expect(errors, `console errors on ${path}`).toEqual([]);
    });
  }
});

/** A page whose user agent and `userAgentData` are those of another system and CPU (Chromium only). */
async function visitAs(browser: Browser, userAgent: string, platform: string, architecture: string): Promise<Page> {
  const page = await (await browser.newContext({ userAgent })).newPage();
  await (
    await page.context().newCDPSession(page)
  ).send("Emulation.setUserAgentOverride", {
    userAgent,
    userAgentMetadata: { platform, platformVersion: "", architecture, model: "", mobile: false, bitness: "64" },
  });
  await page.goto("/");
  return page;
}

const chromeWindows =
  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36";

test("the Hero offers the visitor's system and CPU", async ({ browser }) => {
  // Outside Vite, site.ts has no version.
  const version = readVersion();
  const [, linux, windows] = systems(version);
  const file = (name: string) => downloadUrl(`YT-Music-Player-${version}-${name}`, version);
  for (const [architecture, name] of [
    ["x86", "windows-amd64-setup.exe"],
    // Chromium on Windows on Arm still says x64 in its user agent.
    ["arm", "windows-arm64-setup.exe"],
  ]) {
    const page = await visitAs(browser, chromeWindows, "Windows", architecture!);
    const download = page.getByRole("link", { name: "Download for Windows" });
    await expect(download).toHaveAttribute("href", file(name!));
    await expect(download.locator("xpath=..").getByText(windows!.command!)).toBeVisible();
    await page.context().close();
  }
  // Firefox names the CPU in its user agent alone.
  const page = await visitAs(
    browser,
    "Mozilla/5.0 (X11; Linux aarch64; rv:140.0) Gecko/20100101 Firefox/140.0",
    "Linux",
    "",
  );
  const download = page.getByRole("link", { name: "Download for Linux" });
  await expect(download).toHaveAttribute("href", file("linux-arm64.deb"));
  await expect(download.locator("xpath=..").getByText(linux!.command!)).toBeVisible();
  await page.context().close();
});

test("the theme toggle cycles and is remembered", async ({ page, colorScheme }) => {
  await page.goto("/");
  const html = page.locator("html");
  const toggle = page.getByRole("button", { name: /^Theme: system/ });
  await toggle.click();
  await expect(html).not.toHaveClass(/dark/);
  await page.getByRole("button", { name: /^Theme: light/ }).click();
  await expect(html).toHaveClass(/dark/);
  await page.reload();
  await expect(html).toHaveClass(/dark/);
  await page.getByRole("button", { name: /^Theme: dark/ }).click();
  await expect(html).toHaveClass(colorScheme === "dark" ? /dark/ : /^(?!.*dark)/);
});

test("404 page", async ({ page }) => {
  const response = await page.goto("/no-such-page");
  expect(response?.status()).toBe(404);
  await expect(page.locator("h1").first()).toBeVisible();
});

test.describe("HTTP", () => {
  // Response checks only; one theme is enough.
  test.skip(({ colorScheme }) => colorScheme === "dark");

  test("text files have their content types", async ({ request }) => {
    expect((await request.get("/robots.txt")).headers()["content-type"]).toBe("text/plain; charset=utf-8");
    expect((await request.get("/sitemap.xml")).headers()["content-type"]).toMatch(/^application\/xml/);
  });

  test("caching and security headers", async ({ request, page }) => {
    await page.goto("/");
    const script = await page.locator('script[type="module"][src^="/assets/"]').first().getAttribute("src");
    const asset = await request.get(script!);
    expect(asset.headers()["cache-control"]).toBe("public, max-age=31536000, immutable");

    for (const path of ["/", "/favicon.svg"]) {
      const headers = (await request.get(path)).headers();
      expect(headers["cache-control"], path).not.toContain("immutable");
      expect(headers["x-content-type-options"], path).toBe("nosniff");
      expect(headers["content-security-policy"], path).toContain("frame-ancestors 'none'");
    }
  });
});
