import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const bin = fileURLToPath(new URL("../index.js", import.meta.url));
const tpl = (p: string) => readFileSync(fileURLToPath(new URL(`../templates/worker/${p}`, import.meta.url)), "utf8");
const example = (p: string) => readFileSync(fileURLToPath(new URL(`../../../examples/workers-engine/${p}`, import.meta.url)), "utf8");

test("scaffolds the worker target: substituted name, published deps, restored dotfile", () => {
  const dir = join(mkdtempSync(join(tmpdir(), "cm-")), "my-billing");
  execFileSync("node", [bin, dir, "--template", "worker"], { stdio: "pipe" });

  assert.ok(existsSync(join(dir, ".gitignore")), ".gitignore restored");
  assert.ok(existsSync(join(dir, "src/index.ts")));

  const pkg = JSON.parse(readFileSync(join(dir, "package.json"), "utf8"));
  assert.equal(pkg.name, "my-billing");
  assert.equal(pkg.dependencies["@monetakit/engine"], "latest"); // published, not workspace:*

  const wrangler = readFileSync(join(dir, "wrangler.jsonc"), "utf8");
  assert.ok(!wrangler.includes("PROJECT_NAME"), "PROJECT_NAME fully substituted");
  assert.ok(wrangler.includes('"name": "my-billing"'));
});

test("the worker template stays in sync with the live-verified example", () => {
  assert.equal(tpl("src/index.ts"), example("src/index.ts"), "worker src drifted from examples/workers-engine");
  assert.equal(tpl("schema.sql"), example("schema.sql"), "schema.sql drifted from examples/workers-engine");
});

test("rejects an unknown template and a missing dir", () => {
  assert.throws(() => execFileSync("node", [bin, "/tmp/cm-x", "--template", "nope"], { stdio: "pipe" }));
  assert.throws(() => execFileSync("node", [bin], { stdio: "pipe" }));
});
