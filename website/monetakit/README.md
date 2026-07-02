# monetakit.dev

The [MonetaKit](https://monetakit.dev) product docs — a [Kura](https://github.com/kurajs/kura)
site (docs for humans *and* agents).

The prose lives in the repo's [`docs/monetakit/`](../../docs/monetakit) and is pulled in
via `content.sources` in [`kura.config.ts`](kura.config.ts) — **docs-as-code**, so the docs
can't drift from the CLI/SDK they describe. Edit the Markdown there, not here.

```bash
npm install
npm run gen    # freeze content + build the search index
npm run dev    # http://localhost:3000
npm run deploy # -> monetakit.dev (Cloudflare Worker)
```

Every page is also served as `.md` / `.json`, with a `/llms.txt` index and a `/mcp`
endpoint — so an agent integrating MonetaKit can query these docs on demand.
