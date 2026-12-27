import { defineConfig } from "cf/config";

// Static only, no entrypoint: no Worker runs.
export default defineConfig({
  worker: {
    name: "yt-music-player-website",
    compatibilityDate: "2026-11-02",
    assets: { htmlHandling: "auto-trailing-slash", notFoundHandling: "404-page" },
    domains: ["yt-music-player.lanstar.dev"],
  },
});
