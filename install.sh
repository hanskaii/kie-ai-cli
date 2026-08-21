#!/bin/sh
# kie CLI installer.
#
# Installs `kie` — a dependency-free CLI for the kie.ai unified API.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.sh | sh
#   curl -fsSL ... | sh -s -- --prefix=$HOME/.local
#   curl -fsSL ... | sh -s -- --tag v0.2.0
#   curl -fsSL ... | sh -s -- --from-source     # build with the local Go toolchain

set -e

REPO="hanskaii/kie-ai-cli"
BIN="kie"
PREFIX="/usr/local"
TAG=""
FROM_SOURCE=no

while [ "$#" -gt 0 ]; do
  case "$1" in
    --prefix=*)   PREFIX="${1#*=}"; shift ;;
    --prefix)     PREFIX="$2"; shift 2 ;;
    --tag=*)      TAG="${1#*=}"; shift ;;
    --tag)        TAG="$2"; shift 2 ;;
    --from-source) FROM_SOURCE=yes; shift ;;
    -h|--help)
      sed -n '2,12p' "$0" | sed 's/^# \{0,1\}//'
      exit 0 ;;
    *) echo "Unknown arg: $1" >&2; exit 1 ;;
  esac
done

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64)  ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported arch: $ARCH" >&2; exit 1 ;;
esac
case "$OS" in
  darwin|linux) ;;
  mingw*|msys*|cygwin*|windows*)
    echo "This is the POSIX installer. On Windows, run in PowerShell:" >&2
    echo "  irm https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.ps1 | iex" >&2
    exit 1 ;;
  *) echo "Unsupported OS: $OS" >&2; exit 1 ;;
esac

TMPDIR="$(mktemp -d)"
trap 'rm -rf "$TMPDIR"' EXIT

BIN_DIR="$PREFIX/bin"
if [ ! -d "$BIN_DIR" ]; then
  mkdir -p "$BIN_DIR" 2>/dev/null || sudo mkdir -p "$BIN_DIR"
fi

# Write to $BIN_DIR directly when possible; escalate only when it is not writable.
run() {
  if [ -w "$BIN_DIR" ]; then "$@"; else sudo "$@"; fi
}

build_from_source() {
  command -v go >/dev/null 2>&1 || {
    echo "Go toolchain not found - cannot build from source. Install Go 1.21+ from https://go.dev/dl" >&2
    exit 1
  }
  command -v git >/dev/null 2>&1 || { echo "git not found." >&2; exit 1; }
  echo "Building $BIN from source..."
  git clone --depth 1 ${TAG:+--branch "$TAG"} "https://github.com/$REPO.git" "$TMPDIR/src" >/dev/null 2>&1
  VER="${TAG:-dev}"
  ( cd "$TMPDIR/src" && go build -ldflags "-X github.com/hanskaii/kie-ai-cli/internal/cli.Version=${VER#v}" -o "$TMPDIR/$BIN" ./cmd/kie )
}

download_release() {
  if [ -z "$TAG" ]; then
    TAG="$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" \
      | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n 1)"
    [ -n "$TAG" ] || return 1
  fi
  VER_NO_V="${TAG#v}"
  TARBALL="${BIN}_${VER_NO_V}_${OS}_${ARCH}.tar.gz"
  URL="https://github.com/$REPO/releases/download/$TAG/$TARBALL"
  echo "Downloading $URL"
  curl -fsSL -o "$TMPDIR/$TARBALL" "$URL" || return 1

  # Verify when both the checksum file and a hashing tool are available; a
  # missing checksums.txt must not block an otherwise valid install.
  if curl -fsSL -o "$TMPDIR/checksums.txt" \
      "https://github.com/$REPO/releases/download/$TAG/checksums.txt" 2>/dev/null; then
    if command -v shasum >/dev/null 2>&1; then
      EXPECTED="$(grep " $TARBALL\$" "$TMPDIR/checksums.txt" | awk '{print $1}')"
      ACTUAL="$(shasum -a 256 "$TMPDIR/$TARBALL" | awk '{print $1}')"
      if [ -n "$EXPECTED" ] && [ "$EXPECTED" != "$ACTUAL" ]; then
        echo "Checksum mismatch for $TARBALL." >&2
        exit 1
      fi
    fi
  fi

  tar -xzf "$TMPDIR/$TARBALL" -C "$TMPDIR"
  [ -f "$TMPDIR/$BIN" ] || { echo "Archive did not contain $BIN." >&2; exit 1; }
}

if [ "$FROM_SOURCE" = yes ]; then
  build_from_source
elif ! download_release; then
  echo "No matching release asset found - falling back to a source build."
  build_from_source
fi

run install -m 0755 "$TMPDIR/$BIN" "$BIN_DIR/$BIN"
[ "$OS" = "darwin" ] && run xattr -d com.apple.quarantine "$BIN_DIR/$BIN" 2>/dev/null || true

cat > "$TMPDIR/$BIN.install.json" <<JSON
{
  "install_method": "curl",
  "prefix": "$PREFIX",
  "bin": "$BIN_DIR/$BIN",
  "version": "${TAG#v}"
}
JSON
run install -m 0644 "$TMPDIR/$BIN.install.json" "$BIN_DIR/$BIN.install.json"

# Printed here rather than shelling out: `kie version` emits JSON when its
# output is captured, which is right for scripts and wrong for this line.
echo "Installed: $BIN ${VER_NO_V:-dev} -> $BIN_DIR/$BIN"
case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *) echo "Note: $BIN_DIR is not on your PATH. Add it:  export PATH=\"$BIN_DIR:\$PATH\"" ;;
esac
echo
echo "Next:  kie auth set <your key>   # from https://kie.ai/api-key"
