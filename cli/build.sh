#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
VERSION="${VERSION:-}"
OUT_DIR="${OUT_DIR:-$SCRIPT_DIR/dist}"

while [ "$#" -gt 0 ]; do
  case "$1" in
    --version)
      [ "$#" -ge 2 ] || { echo "build.sh: --version requires a value" >&2; exit 2; }
      VERSION="$2"
      shift 2
      ;;
    --out)
      [ "$#" -ge 2 ] || { echo "build.sh: --out requires a value" >&2; exit 2; }
      OUT_DIR="$2"
      shift 2
      ;;
    *)
      echo "build.sh: unknown argument: $1" >&2
      exit 2
      ;;
  esac
done

if [ -z "$VERSION" ]; then
  MANIFEST="$SCRIPT_DIR/../.codex-plugin/plugin.json"
  if [ -f "$MANIFEST" ]; then
    VERSION="$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$MANIFEST" | head -n 1)"
  fi
fi
VERSION="${VERSION:-dev}"

mkdir -p "$OUT_DIR"
OUT_DIR="$(cd "$OUT_DIR" && pwd)"

PKG="github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/cli"
LDFLAGS="-s -w -X ${PKG}.Version=${VERSION}"

TARGETS=(
  "darwin arm64 ssotctl-darwin-arm64"
  "darwin amd64 ssotctl-darwin-amd64"
  "linux amd64 ssotctl-linux-amd64"
  "linux arm64 ssotctl-linux-arm64"
  "windows amd64 ssotctl-windows-amd64.exe"
  "windows arm64 ssotctl-windows-arm64.exe"
)

ARTIFACTS=()
cd "$SCRIPT_DIR"
for entry in "${TARGETS[@]}"; do
  read -r goos goarch name <<< "$entry"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags "$LDFLAGS" -o "$OUT_DIR/$name" ./cmd/ssotctl
  ARTIFACTS+=("$name")
done

(
  cd "$OUT_DIR"
  {
    if command -v sha256sum >/dev/null 2>&1; then
      sha256sum "${ARTIFACTS[@]}"
    else
      shasum -a 256 "${ARTIFACTS[@]}"
    fi
  } | sed 's/^\([0-9a-fA-F]\{64\}\) \*/\1  /' > SHA256SUMS
)

echo "Built ssotctl ${VERSION} (${#ARTIFACTS[@]} binaries + SHA256SUMS) in ${OUT_DIR}"
