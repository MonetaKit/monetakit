#!/usr/bin/env node
// create-monetakit — scaffold a MonetaKit project (pricing & subscriptions as code).
//
//   npm create monetakit <dir>                    # defaults to the worker target
//   npm create monetakit <dir> -- --template worker
//
// Targets pick the deployment shape; more (app, self-host) land behind the same
// entry point, so no new package name per target.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const TEMPLATES = ["worker"]; // app, self-host coming

const CYAN = "\x1b[36m", BOLD = "\x1b[1m", DIM = "\x1b[2m", RESET = "\x1b[0m";

const argv = process.argv.slice(2);
let template = "worker";
let dirArg;
for (let i = 0; i < argv.length; i++) {
  const a = argv[i];
  if (a === "--template" || a === "-t") template = argv[++i];
  else if (!a.startsWith("-")) dirArg ??= a;
}

if (!dirArg) {
  console.error("usage: npm create monetakit <dir> [-- --template " + TEMPLATES.join("|") + "]");
  process.exit(1);
}
if (!TEMPLATES.includes(template)) {
  console.error(`create-monetakit: unknown template "${template}". available: ${TEMPLATES.join(", ")}`);
  process.exit(1);
}

const target = path.resolve(dirArg);
const name = path.basename(target).replace(/[^a-z0-9._-]/gi, "-").toLowerCase();
if (fs.existsSync(target) && fs.readdirSync(target).length > 0) {
  console.error(`create-monetakit: "${dirArg}" exists and is not empty.`);
  process.exit(1);
}

// npm strips leading-dot files from published tarballs, so templates ship dot-less.
const DOTFILES = { gitignore: ".gitignore" };
const templateDir = path.join(here, "templates", template);

function copyDir(src, dst) {
  fs.mkdirSync(dst, { recursive: true });
  for (const entry of fs.readdirSync(src, { withFileTypes: true })) {
    const from = path.join(src, entry.name);
    const to = path.join(dst, DOTFILES[entry.name] ?? entry.name);
    if (entry.isDirectory()) copyDir(from, to);
    else fs.writeFileSync(to, fs.readFileSync(from, "utf8").replaceAll("PROJECT_NAME", name));
  }
}

copyDir(templateDir, target);

console.log(`
${BOLD}${CYAN}MonetaKit${RESET} ${DIM}— pricing & subscriptions as code${RESET}

  Created ${BOLD}${name}${RESET} ${DIM}(${template})${RESET} in ${dirArg}

  Next:
    ${CYAN}cd ${dirArg} && npm install${RESET}
    ${CYAN}npx wrangler d1 create ${name}${RESET}   ${DIM}# paste the id into wrangler.jsonc${RESET}
    ${CYAN}npm run migrate${RESET}                   ${DIM}# create the tables${RESET}
    ${CYAN}npx wrangler secret put STRIPE_API_KEY${RESET}
    ${CYAN}npm run deploy${RESET}
`);
