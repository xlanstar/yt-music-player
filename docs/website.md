# Website

The player's site, `website/`, at `https://yt-music-player.lanstar.dev`: one page that says what the player is and where to download it. In English only; no docs pages yet, no analytics, no server: every file is prerendered and served by Cloudflare Workers Static Assets.

## Stack

Bun (version in `.tool-versions`), TanStack Start and Router, Tailwind CSS v4, coss ui (Base UI) in `src/components/ui/`, oxlint, oxfmt, Playwright and Cloudflare's `cf` CLI; versions in `website/package.json`. TanStack Redact replaces the React runtime at build time for a smaller first load.

```sh
cd website
bun install
bun run dev      # http://localhost:3000; updates when perf/ changes
bun run build    # into dist/client; fails on any page that fails to prerender
bun run preview  # the build, as Cloudflare serves it
bun test         # unit tests
bun run e2e      # smoke tests of the build (bunx playwright install chromium once)
```

## Pages

- `/`: the home page (`src/routes/index.tsx`).
- `/404`, written as `404.html`, which Cloudflare serves for unknown paths; `robots.txt` and `sitemap.xml`.
- Every page has Open Graph and X card tags from `src/lib/seo.ts`, whose image is `public/og.jpg`.

Prerendering writes `<path>.html`, not `<path>/index.html`, which Workers would redirect to a trailing slash; it follows links only, so `vite.config.ts` lists the pages nothing links to.

## Home page

- **Hero**: the essence ([brand.md](brand.md#essence)) over README's top image made of parts (`src/components/home/scene.tsx`): the sun of `assets/repo-images/art.js` as prerendered SVG, and the captures `scripts/repo-images.sh -website` writes, their lines sung on its horizon.
- **The Hero's download** is for the visitor's system and CPU, guessed after hydration (`src/lib/platform.ts`); the prerendered page offers macOS. Firefox names an Arm CPU only on Linux: on Windows on Arm it gets x64, which runs emulated.
- **One player, three doors**: the Desktop, `ytm` and ytmd.
- **Measured**: read at build time from `perf/footprint-baseline.txt`, `perf/footprint-daemon-baseline.txt` and `perf/binsize-baseline.txt` (`src/lib/perf.ts`) into `virtual:measurements` (`src/lib/vite-measurements.ts`), so they move when a baseline does ([performance.md](performance.md), [benchmarks.md](benchmarks.md#binary-size)). A baseline missing a phase or program fails the build.
- **Install**: each system's command, downloads and notes (`systems` in `src/lib/site.ts`, after README's Install). `site.test.ts` checks the files against `downloads` in `scripts/release.sh`.

The version is `mygo.json`'s, read at build time; with `0.0.0` the page offers no downloads. Downloads link to that version's release, so the site deploys after the release is published ([Deploying](#deploying)).

## Look

The identity is [brand.md](brand.md)'s: Bone by day, Ink by night, one Amber thing per view, Inter (its Display cut at large sizes) and JetBrains Mono for labels. Dusk is lightened on Ink and darkened on Bone to keep 4.5 : 1 for text; focus rings use it too, as Amber on Bone is under 3 : 1.

- The theme follows the system until chosen, then is kept in `localStorage`; a script in `<head>` sets it before the first paint.
- The mark is drawn from `assets/brand/mark.json`; the favicon is `public/favicon.svg`, both written by `scripts/brandkit.py`, and `scripts/render-app-icon.sh` renders `apple-touch-icon.png` from it.
- Nothing animates: an idle page draws nothing, as the player.

## Load

What a page loads before it can be used stays small:

- The home page's measurements are data in its chunk, not a server function's: client navigation fetches no JSON, and the entry carries no server-function client.
- Classes are joined, not merged: `cn`'s merging would be 11 KB gzip in every page's entry. So a `className` given to `Button` must not conflict with its variant's; `Mark`'s replaces its size.
- Fonts are not preloaded: a preload made the text wait for Inter, so the first paint came later.

## Hosting

Cloudflare Workers Static Assets (`cloudflare.config.ts`), with no Worker. `cf` takes `dist/client` as Vite built it, so `cf dev` and `cf build` are not used; `vite.preview.config.ts` serves the output `cf` makes of it. `public/_headers` sets:

- `/assets/*`: cached for a year as immutable; their names carry a hash. Other files revalidate.
- Everywhere: HSTS, `nosniff`, a referrer policy, a permissions policy and a Content Security Policy. Its `script-src` needs `'unsafe-inline'`: TanStack Start inlines each page's hydration data. Fonts stay files (`vite.config.ts`), as `font-src` allows no `data:`.

## Checks

- `website/prek.toml` formats, lints, typechecks and tests on commit; `prek` runs it from the root (workspace mode), after `bun install` and a build, which writes `src/routeTree.gen.ts`.
- `e2e/smoke.e2e.ts` serves the build with `bun run preview`, in light and dark: every page renders with no console error or CSP violation, the Hero's download for each system and CPU, the theme, the 404 and the headers.
- CI's `website` job builds, then runs prek on `website/`, `bun test` and the smoke tests, on every push and pull request; the `prek` job skips `website/`.

## Deploying

`.github/workflows/website.yml` builds a ref and runs `cf deploy ./dist/client`. The Release workflow calls it with the tag once `publish` has made it the latest release; an older version's patch never replaces the site. Run it by hand from Actions to deploy `main` or a tag. The Cloudflare token is in the `website` environment ([release.md](release.md#once-on-github)).
