#!/usr/bin/env bash
# Install Kodo from an extracted Linux release archive for the current user.
# PREFIX defaults to ~/.local; set PREFIX=/usr/local for a system-wide install.
set -euo pipefail

SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEFAULT_PREFIX="$HOME/.local"
PREFIX="${PREFIX:-$DEFAULT_PREFIX}"
# The symlink and desktop launcher need paths independent of the working directory.
if [[ "$PREFIX" != /* ]]; then
  PREFIX="$PWD/$PREFIX"
fi
APP_DIR="$PREFIX/opt/kodo"
BIN_DIR="$PREFIX/bin"
if [[ "$PREFIX" == "$DEFAULT_PREFIX" ]]; then
  DATA_DIR="${XDG_DATA_HOME:-$PREFIX/share}"
else
  DATA_DIR="$PREFIX/share"
fi
APPS_DIR="$DATA_DIR/applications"
ICON_ROOT="$DATA_DIR/icons/hicolor"

if [[ ! -f "$SRC_DIR/kodo" ]]; then
  echo "install-linux: kodo binary not found in $SRC_DIR" >&2
  exit 1
fi

# Keep the binary and libghostty side by side: auto-update replaces both in place.
mkdir -p "$APP_DIR" "$BIN_DIR" "$APPS_DIR"
install -m 0755 "$SRC_DIR/kodo" "$APP_DIR/kodo"
shopt -s nullglob
for lib in "$SRC_DIR"/libghostty-vt.so*; do
  install -m 0755 "$lib" "$APP_DIR/"
done
shopt -u nullglob
ln -sfn "$APP_DIR/kodo" "$BIN_DIR/kodo"

# Freedesktop icon theme entries so launchers resolve the "kodo" icon name.
if [[ -d "$SRC_DIR/icons" ]]; then
  for icon in "$SRC_DIR"/icons/*.png; do
    size="$(basename "$icon" .png)"
    install -d "$ICON_ROOT/${size}x${size}/apps"
    install -m 0644 "$icon" "$ICON_ROOT/${size}x${size}/apps/kodo.png"
  done
elif [[ -f "$SRC_DIR/icon-1024.png" ]]; then
  install -d "$ICON_ROOT/1024x1024/apps"
  install -m 0644 "$SRC_DIR/icon-1024.png" "$ICON_ROOT/1024x1024/apps/kodo.png"
fi

# Point the desktop entry at the installed binary and icon name without sed delimiter fragility.
awk -v exec_path="$APP_DIR/kodo" '/^Exec=/ { print "Exec=\"" exec_path "\""; next } { print }' \
  "$SRC_DIR/kodo.desktop" > "$APPS_DIR/kodo.desktop"
chmod 0644 "$APPS_DIR/kodo.desktop"

if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$APPS_DIR" >/dev/null 2>&1 || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -f -t "$ICON_ROOT" >/dev/null 2>&1 || true
fi

echo "Installed Kodo to $APP_DIR"
echo "Launcher entry: $APPS_DIR/kodo.desktop"
echo "Icons: $ICON_ROOT/*/apps/kodo.png"
