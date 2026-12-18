#!/bin/sh
# Public zero-compile installer for TDLE prebuilt binaries (ssotctl and optional ssot-lint).
# Verifies SHA-256 digests against SHA256SUMS published on GitHub Releases before installing.
set -eu

REPO="${TDLE_REPO:-HugoSkylight/truth-driven-lifecycle-engineering}"
VERSION="${TDLE_VERSION:-latest}"
BIN_DIR="${TDLE_BIN_DIR:-}"
PROXY="${TDLE_PROXY:-${SSOTCTL_PROXY:-}}"
INSTALL_CTL=1
INSTALL_LINT=0

usage() {
  cat <<'EOF'
Usage: install.sh [options]

Options:
  --version <ver>   Release tag to install (e.g. 1.0.4 or v1.0.4; default: latest)
  --bin-dir <dir>   Target directory for installed binaries (default: ~/.local/bin)
  --proxy <proxy>   HTTP/SOCKS proxy URL or host:port (also honors TDLE_PROXY / HTTPS_PROXY)
  --with-lint       Install both ssotctl and ssot-lint
  --only-lint       Install only ssot-lint (for standalone Tier 3 CI pipelines)
  -h, --help        Show this help message
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --version)
      [ "$#" -ge 2 ] || { echo "install.sh: --version requires a value" >&2; exit 2; }
      VERSION="$2"
      shift 2
      ;;
    --bin-dir)
      [ "$#" -ge 2 ] || { echo "install.sh: --bin-dir requires a value" >&2; exit 2; }
      BIN_DIR="$2"
      shift 2
      ;;
    --proxy)
      [ "$#" -ge 2 ] || { echo "install.sh: --proxy requires a value" >&2; exit 2; }
      PROXY="$2"
      shift 2
      ;;
    --with-lint)
      INSTALL_CTL=1
      INSTALL_LINT=1
      shift
      ;;
    --only-lint)
      INSTALL_CTL=0
      INSTALL_LINT=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "install.sh: unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

OS_RAW="$(uname -s)"
case "$OS_RAW" in
  Darwin) GOOS="darwin" ;;
  Linux)  GOOS="linux" ;;
  *)
    echo "install.sh: unsupported operating system '${OS_RAW}' (use scripts/install.ps1 on Windows)" >&2
    exit 2
    ;;
esac

ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64)  GOARCH="amd64" ;;
  arm64|aarch64) GOARCH="arm64" ;;
  *)
    echo "install.sh: unsupported CPU architecture '${ARCH_RAW}'" >&2
    exit 2
    ;;
esac

if [ -z "$BIN_DIR" ]; then
  if [ -z "${HOME:-}" ]; then
    echo "install.sh: HOME is not set; pass --bin-dir <dir>" >&2
    exit 2
  fi
  BIN_DIR="${HOME}/.local/bin"
fi

if [ -n "${TDLE_RELEASE_BASE_URL:-}" ]; then
  BASE_URL="${TDLE_RELEASE_BASE_URL%/}"
  if [ "$VERSION" = "latest" ]; then
    DOWNLOAD_PREFIX="${BASE_URL}/latest/download"
  else
    TAG="v${VERSION#v}"
    DOWNLOAD_PREFIX="${BASE_URL}/download/${TAG}"
  fi
else
  if [ "$VERSION" = "latest" ]; then
    DOWNLOAD_PREFIX="https://github.com/${REPO}/releases/latest/download"
  else
    TAG="v${VERSION#v}"
    DOWNLOAD_PREFIX="https://github.com/${REPO}/releases/download/${TAG}"
  fi
fi

normalize_proxy() {
  raw="$1"
  [ -n "$raw" ] || return 0
  case "$raw" in
    *"://"*) printf '%s' "$raw" ;;
    *" "*)   printf 'http://%s' "$(printf '%s' "$raw" | awk '{print $1 ":" $2}')" ;;
    *)       printf 'http://%s' "$raw" ;;
  esac
}

PROXY_URL="$(normalize_proxy "$PROXY")"

download_file() {
  url="$1"
  dest="$2"
  if command -v curl >/dev/null 2>&1; then
    if [ -n "$PROXY_URL" ]; then
      curl -fsSL --proxy "$PROXY_URL" "$url" -o "$dest"
    else
      curl -fsSL "$url" -o "$dest"
    fi
  elif command -v wget >/dev/null 2>&1; then
    if [ -n "$PROXY_URL" ]; then
      https_proxy="$PROXY_URL" http_proxy="$PROXY_URL" wget -qO "$dest" "$url"
    else
      wget -qO "$dest" "$url"
    fi
  else
    echo "install.sh: curl or wget is required" >&2
    exit 2
  fi
}

sha256_file() {
  target="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$target" | awk '{print tolower($1)}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$target" | awk '{print tolower($1)}'
  elif command -v openssl >/dev/null 2>&1; then
    openssl dgst -sha256 "$target" | awk '{print tolower($NF)}'
  else
    echo "install.sh: sha256sum, shasum, or openssl is required for checksum verification" >&2
    exit 2
  fi
}

expected_sha256() {
  sums_file="$1"
  asset_name="$2"
  awk -v want="$asset_name" '
    /^[ \t]*#/ || NF < 2 { next }
    {
      file = $2
      sub(/^\*/, "", file)
      sub(/^\.\//, "", file)
      if (file == want) {
        print tolower($1)
        exit
      }
    }
  ' "$sums_file"
}

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/tdle-install.XXXXXX")"
cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT INT TERM

SUMS_PATH="${TMP_DIR}/SHA256SUMS"
download_file "${DOWNLOAD_PREFIX}/SHA256SUMS" "$SUMS_PATH"

mkdir -p "$BIN_DIR"

install_asset() {
  bin_name="$1"
  asset="${bin_name}-${GOOS}-${GOARCH}"
  expected="$(expected_sha256 "$SUMS_PATH" "$asset")"
  case "$expected" in
    [0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]) ;;
    *)
      echo "install.sh: SHA256SUMS missing valid digest for ${asset}" >&2
      exit 2
      ;;
  esac

  staged="${TMP_DIR}/${asset}"
  download_file "${DOWNLOAD_PREFIX}/${asset}" "$staged"
  actual="$(sha256_file "$staged")"
  if [ "$actual" != "$expected" ]; then
    echo "install.sh: checksum mismatch for ${asset} (expected ${expected}, got ${actual})" >&2
    exit 2
  fi

  chmod 0755 "$staged"
  target_tmp="${BIN_DIR}/.${bin_name}.tmp.$$"
  cp "$staged" "$target_tmp"
  chmod 0755 "$target_tmp"
  mv -f "$target_tmp" "${BIN_DIR}/${bin_name}"
  echo "Installed ${bin_name} -> ${BIN_DIR}/${bin_name}"
}

if [ "$INSTALL_CTL" -eq 1 ]; then
  install_asset "ssotctl"
fi
if [ "$INSTALL_LINT" -eq 1 ]; then
  install_asset "ssot-lint"
fi

case ":${PATH:-}:" in
  *":${BIN_DIR}:"*) ;;
  *)
    echo "Add ${BIN_DIR} to PATH:"
    echo "  export PATH=\"${BIN_DIR}:\$PATH\""
    ;;
esac
