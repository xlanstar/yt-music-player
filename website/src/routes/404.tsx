import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/site/not-found";
import { pageHead } from "@/lib/seo";

// Prerendered as 404.html, which Workers Static Assets serves for unknown paths.
export const Route = createFileRoute("/404")({
  head: () => {
    const head = pageHead({ title: "Not found", path: "/404" });
    return { ...head, meta: [...head.meta, { name: "robots", content: "noindex" }] };
  },
  component: NotFound,
});
