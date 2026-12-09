import { createFileRoute } from "@tanstack/react-router";

import { textResponse } from "@/lib/http";
import { siteUrl } from "@/lib/site";

/** Every HTML page but 404; e2e/smoke.e2e.ts visits them all. */
const sitemapPaths = ["/"];

export const Route = createFileRoute("/sitemap.xml")({
  server: {
    handlers: {
      GET: () => {
        const urls = sitemapPaths.map((path) => `  <url><loc>${siteUrl}${path === "/" ? "" : path}</loc></url>`);
        return textResponse(
          `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls.join("\n")}\n</urlset>\n`,
          "application/xml; charset=utf-8",
        );
      },
    },
  },
});
