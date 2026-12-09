import { createFileRoute } from "@tanstack/react-router";

import { textResponse } from "@/lib/http";
import { siteUrl } from "@/lib/site";

export const Route = createFileRoute("/robots.txt")({
  server: {
    handlers: {
      GET: () => textResponse(`User-agent: *\nAllow: /\n\nSitemap: ${siteUrl}/sitemap.xml\n`),
    },
  },
});
