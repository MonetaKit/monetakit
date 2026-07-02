import { defineKura } from "@kurajs/docs";

export default defineKura({
  site: {
    name: "Planfile",
    brand: "Planfile",
    titleTemplate: "%s · Planfile",
    description: "Pricing & subscriptions as code — the Planfile format.",
  },
  // Docs-as-code: the format prose lives in the MonetaKit repo's docs/planfile/,
  // edited alongside the compiler that enforces it. Kura pulls it in directly via
  // content.sources — no copy, no sync step, so the docs can't drift from the code.
  content: {
    sources: [{ dir: "../../docs/planfile" }],
  },
  // The whole site is the format spec, so mount docs at the root.
  basePath: "",
  // Cloudflare Worker name (deploys to planfile.dev).
  deploy: { target: "workers", name: "planfile-dev" },
  // No embedder -> zero-dependency lexical search, deploys to Workers out of the box.
  // Every page is also served as .md / .json with a /llms.txt index and a /mcp
  // endpoint, so an agent authoring a Planfile can query this spec on demand.
});
