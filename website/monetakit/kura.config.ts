import { defineKura } from "@kurajs/docs";

export default defineKura({
  site: {
    name: "MonetaKit",
    brand: "MonetaKit",
    titleTemplate: "%s · MonetaKit",
    description: "Pricing & subscriptions as code, PSP-agnostic.",
  },
  // Docs-as-code: the product docs live in the repo's docs/monetakit/, edited
  // alongside the CLI/SDK they describe. Pulled in directly — no copy, no sync.
  content: {
    sources: [{ dir: "../../docs/monetakit" }],
  },
  basePath: "",
  deploy: { target: "workers", name: "monetakit-dev" },
  // Zero-dependency lexical search; every page is also .md/.json with /llms.txt
  // and a /mcp endpoint, so agents can query the docs on demand.
});
