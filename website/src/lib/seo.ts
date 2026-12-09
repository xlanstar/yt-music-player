import { essence, siteName, siteUrl, tagline } from "./site";

// scripts/repo-images.sh -website writes it; keep the size in sync.
const ogImage = { url: `${siteUrl}/og.jpg`, width: 1280, height: 640, alt: `${siteName}: ${essence}` };

/** `<head>` of a page: title, description, canonical, Open Graph and X card. */
export function pageHead({
  title,
  description = tagline,
  path,
}: {
  title?: string;
  description?: string;
  path: string;
}) {
  const fullTitle = title ? `${title} · ${siteName}` : `${siteName} · ${essence}`;
  const url = `${siteUrl}${path === "/" ? "" : path}`;
  return {
    meta: [
      { title: fullTitle },
      { name: "description", content: description },
      { property: "og:type", content: "website" },
      { property: "og:site_name", content: siteName },
      { property: "og:title", content: fullTitle },
      { property: "og:description", content: description },
      { property: "og:url", content: url },
      { property: "og:locale", content: "en_US" },
      { property: "og:image", content: ogImage.url },
      { property: "og:image:type", content: "image/jpeg" },
      { property: "og:image:width", content: String(ogImage.width) },
      { property: "og:image:height", content: String(ogImage.height) },
      { property: "og:image:alt", content: ogImage.alt },
      // X falls back to og:* but not reliably for every client, so set its tags explicitly.
      { name: "twitter:card", content: "summary_large_image" },
      { name: "twitter:title", content: fullTitle },
      { name: "twitter:description", content: description },
      { name: "twitter:image", content: ogImage.url },
      { name: "twitter:image:alt", content: ogImage.alt },
    ],
    links: [{ rel: "canonical", href: url }],
  };
}
