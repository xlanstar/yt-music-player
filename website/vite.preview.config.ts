import { cloudflare } from "@cloudflare/vite-plugin";
import { defineConfig } from "vite";

// Serves what `cf deploy --dry-run` wrote (docs/website.md#hosting); vite.config.ts builds without the plugin.
export default defineConfig({ plugins: [cloudflare()] });
