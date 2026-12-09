import tailwindcss from "@tailwindcss/vite";
import { tanstackStart } from "@tanstack/react-start/plugin/vite";
import { redact } from "@tanstack/redact/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

import { readVersion, repoRoot } from "./src/lib/project.ts";
import { measurementsModule } from "./src/lib/vite-measurements.ts";

// Prerender finds pages through links only; nothing links to these.
const extraPages = ["/sitemap.xml", "/robots.txt", "/404"].map((page) => ({ path: page }));

export default defineConfig({
  define: {
    __APP_VERSION__: JSON.stringify(readVersion()),
  },
  resolve: { tsconfigPaths: true },
  server: {
    port: 3000,
    // The mark, mygo.json and perf/ live outside website/.
    fs: { allow: [repoRoot] },
  },
  // Fonts stay files: the CSP's font-src allows no data: URLs.
  build: { assetsInlineLimit: (file) => (file.endsWith(".woff2") ? false : undefined) },
  // Redact also has to redirect the react imports of server dependencies.
  ssr: { noExternal: true },
  plugins: [
    measurementsModule(repoRoot),
    tailwindcss(),
    tanstackStart({
      prerender: {
        enabled: true,
        crawlLinks: true,
        failOnError: true,
        // `<path>.html` and `404.html`; `<path>/index.html` makes Workers redirect to a trailing slash.
        autoSubfolderIndex: false,
        // Links to `/#install` are the home page again.
        filter: (page) => !page.path.includes("#"),
      },
      pages: extraPages,
    }),
    react(),
    redact(),
  ],
});
