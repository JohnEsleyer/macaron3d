#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
EXT_SRC="$ROOT_DIR/editors/vscode-macaron"
EXT_ID="macaron.macaron-lang"
EXT_VERSION="0.1.0"
EXT_DIR_NAME="$EXT_ID-$EXT_VERSION"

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
go install ./cmd/macaron ./cmd/macaron-view ./cmd/macaron-code ./cmd/macaron-uv

GOPATH_BIN="$(go env GOPATH)/bin"
echo "    Installed:"
echo "      $GOPATH_BIN/macaron"
echo "      $GOPATH_BIN/macaron-view"
echo "      $GOPATH_BIN/macaron-code"
echo "      $GOPATH_BIN/macaron-uv"

# VS Code records deleted extension folders in .obsolete and caches installed
# extensions in extensions.json. Copying a folder is not enough on its own:
# both files must be repaired or the extension stays hidden from the UI.
register_vscode_ext() {
    local target_base="$1"
    local target_dir="$target_base/$EXT_DIR_NAME"

    if ! command -v python3 >/dev/null 2>&1; then
        echo "    warning: python3 not found; VS Code may need a full restart to notice the extension" >&2
        return
    fi

    python3 - "$target_base" "$target_dir" "$EXT_ID" "$EXT_VERSION" <<'PY'
import json
import os
import sys

base, target_dir, ext_id, ext_version = sys.argv[1:5]

# 1. Clear any stale "this extension was deleted" marker.
obsolete_path = os.path.join(base, ".obsolete")
if os.path.exists(obsolete_path):
    try:
        with open(obsolete_path, "r", encoding="utf-8") as fh:
            obsolete = json.load(fh)
        if isinstance(obsolete, dict):
            obsolete = {
                key: value
                for key, value in obsolete.items()
                if key != ext_id and not key.startswith(ext_id + "-")
            }
            with open(obsolete_path, "w", encoding="utf-8") as fh:
                json.dump(obsolete, fh, separators=(",", ":"))
    except Exception as exc:
        print(f"    warning: could not update {obsolete_path}: {exc}", file=sys.stderr)

# 2. Register the copied folder in VS Code's extension cache.
index_path = os.path.join(base, "extensions.json")
if os.path.exists(index_path):
    try:
        with open(index_path, "r", encoding="utf-8") as fh:
            index = json.load(fh)
        if isinstance(index, list):
            index = [
                entry
                for entry in index
                if entry.get("identifier", {}).get("id") != ext_id
            ]
            index.append({
                "identifier": {"id": ext_id},
                "version": ext_version,
                "location": {
                    "$mid": 1,
                    "path": target_dir,
                    "scheme": "file",
                },
                "relativeLocation": os.path.basename(target_dir),
            })
            with open(index_path, "w", encoding="utf-8") as fh:
                json.dump(index, fh, separators=(",", ":"))
    except Exception as exc:
        print(f"    warning: could not update {index_path}: {exc}", file=sys.stderr)
PY
}

install_vscode_ext() {
    local target_base="$1"
    local target_dir="$target_base/$EXT_DIR_NAME"
    mkdir -p "$target_base" "$target_dir"
    # Overwrite in place instead of deleting the folder: deleting a folder
    # while VS Code is running makes VS Code mark the extension obsolete.
    cp -a "$EXT_SRC/." "$target_dir/"
    register_vscode_ext "$target_base"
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
    echo "    VS Code detected. Fully quit and reopen VS Code so it rescans extensions."
fi

echo ""
echo "Done."
echo ""
echo "Next steps:"
echo "  1. Make sure Go's bin directory is on PATH:"
echo "       export PATH=\"\$PATH:$GOPATH_BIN\""
echo "     Add that line to ~/.bashrc to make it permanent."
echo "  2. Fully quit VS Code and reopen it (a reload may not rescan extension folders)."
echo "  3. Create and preview a scene:"
echo "       macaron init demo"
echo "       code demo/scene.mac"
echo "       macaron-view demo"
echo ""
echo "The .mac file icon appears automatically once VS Code reloads the extension."
echo "Optional: Ctrl+K Ctrl+T -> 'Macaron Vivid' for the bundled color theme."
