# planfile.dev

The [Planfile](https://planfile.dev) format docs — a [Kura](https://github.com/kurajs/kura)
site (docs for humans *and* agents).

The prose lives in the repo's [`docs/planfile/`](../../docs/planfile) and is pulled
in via `content.sources` in [`kura.config.ts`](kura.config.ts) — **docs-as-code**, so
the spec can't drift from the compiler that enforces it. Edit the Markdown there, not here.

```bash
npm install
npm run gen    # freeze content + build the search index
npm run dev    # http://localhost:3000
npm run deploy # -> planfile.dev (Cloudflare Worker)
```

Every page is also served as `.md` / `.json`, with a `/llms.txt` index and a `/mcp`
endpoint — so an agent writing a Planfile can query this spec on demand.
