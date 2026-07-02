// Resource route: serves the `moneta` install script at monetakit.dev/install
//
//   curl -fsSL monetakit.dev/install | sh
//
// A June resource route (default export -> raw Response). It lives in app/, and
// June resolves app/ routes over kura's generated .june/routes/ — kura's content
// gen only writes .june/routes/, so this file is never clobbered.
//
// NOTE: `${...}` below is escaped as `\${...}` so it stays literal shell in this
// JS template string (bare `$VAR` and `$(...)` are already inert in a template).

const SCRIPT = `#!/bin/sh
set -e

repo="monetakit/monetakit"
bin="moneta"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) echo "moneta: unsupported architecture: $arch" >&2; exit 1 ;;
esac
case "$os" in
  darwin|linux) ;;
  *) echo "moneta: unsupported OS: $os — install via npm:  npm i -g monetakit" >&2; exit 1 ;;
esac

asset="\${bin}_\${os}_\${arch}"
url="https://github.com/\${repo}/releases/latest/download/$asset"

dest="\${MONETA_INSTALL:-/usr/local/bin}"
[ -w "$dest" ] 2>/dev/null || dest="$HOME/.local/bin"
mkdir -p "$dest"

echo "moneta: downloading $asset …"
if ! curl -fsSL "$url" -o "$dest/$bin" 2>/dev/null; then
  echo "moneta: no release binary available yet ($url)." >&2
  echo "        install via npm instead:  npm i -g monetakit" >&2
  exit 1
fi
chmod +x "$dest/$bin"
echo "moneta: installed to $dest/$bin"
case ":$PATH:" in
  *":$dest:"*) ;;
  *) echo "moneta: add $dest to your PATH to run 'moneta'" ;;
esac
`;

export default function (): Response {
  return new Response(SCRIPT, {
    headers: {
      "content-type": "text/x-shellscript; charset=utf-8",
      "cache-control": "public, max-age=300",
    },
  });
}
