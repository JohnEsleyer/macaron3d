#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
EXT_SRC="$ROOT_DIR/editors/vscode-macaron"
EXT_DIR_NAME="macaron.macaron-lang-0.1.0"

if ! command -v go >/dev/null 2>&1; then
    echo "error: Go is required (https://go.dev/dl/)" >&2
    exit 1
fi

if [ ! -d "$EXT_SRC" ]; then
    echo "error: VS Code extension source not found at $EXT_SRC" >&2
    exit 1
fi

echo "==> Building and installing Macaron binaries..."
cd "$ROOT_DIR"
go install ./cmd/macaron ./cmd/macaron-view

GOPATH_BIN="$(go env GOPATH)/bin"
echo "    Installed:"
echo "      $GOPATH_BIN/macaron"
echo "      $GOPATH_BIN/macaron-view"

install_vscode_ext() {
    local target_base="$1"
    local target_dir="$target_base/$EXT_DIR_NAME"
    mkdir -p "$target_base"
    rm -rf "$target_dir"
    mkdir -p "$target_dir"
    cp -a "$EXT_SRC/." "$target_dir/"
    echo "    Copied VS Code extension to: $target_dir"
}

echo "==> Installing the Macaron VS Code extension (direct copy, no .vsix)..."
install_vscode_ext "$HOME/.vscode/extensions"

# Also install for popular VS Code-compatible editors when present.
if [ -d "$HOME/.vscode-insiders/extensions" ]; then
    install_vscode_ext "$HOME/.vscode-insiders/extensions"
fi
if [ -d "$HOME/.vscode-oss/extensions" ]; then
    install_vscode_ext "$HOME/.vscode-oss/extensions"
fi
if [ -d "$HOME/.vscode-server/extensions" ]; then
    install_vscode_ext "$HOME/.vscode-server/extensions"
fi

if command -v code >/dev/null 2>&1; then
    echo "    VS Code detected. Run: Developer: Reload Window"
fi

echo ""
echo "Done."
echo ""
echo "Next steps:"
echo "  1. Make sure Go's bin directory is on PATH:"
echo "       export PATH=\"\$PATH:$GOPATH_BIN\""
echo "     Add that line to ~/.bashrc to make it permanent."
echo "  2. Reload VS Code: Ctrl+Shift+P -> 'Developer: Reload Window'."
echo "  3. Create and preview a scene:"
echo "       macaron init demo"
echo "       code demo/scene.mac"
echo "       macaron-view demo"
echo ""
echo "Optional: switch to the bundled 'Macaron Vivid' theme (Ctrl+K Ctrl+T)."
