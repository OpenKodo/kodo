#!/usr/bin/env bash
set -euo pipefail

VERSION="${VERSION:-0.5.1}"
TARGET_ARCH="${GOARCH:-$(go env GOARCH)}"
HOST_ARCH="$(go env GOHOSTARCH)"
APP_NAME="Kodo"
BUNDLE_DIR="${BUNDLE_DIR:-dist/${APP_NAME}.app}"
CONTENTS="${BUNDLE_DIR}/Contents"
MACOS_DIR="${CONTENTS}/MacOS"
RES_DIR="${CONTENTS}/Resources"

echo "==> Building ${APP_NAME} ${VERSION} (darwin/${TARGET_ARCH} · Pure Go · CGO_ENABLED=0 · Metal GPU)..."
rm -rf "${BUNDLE_DIR}"
mkdir -p "${MACOS_DIR}" "${RES_DIR}"

CGO_ENABLED=0 GOOS=darwin GOARCH="${TARGET_ARCH}" go build -ldflags="-s -w -X github.com/OpenKodo/kodo/internal/update.Version=${VERSION}" -o "${MACOS_DIR}/kodo" ./cmd/kodo

# Bundle Ghostty native VT dylib (libghostty-vt.dylib) when building for the native host architecture
if [[ "${TARGET_ARCH}" == "${HOST_ARCH}" ]]; then
  GHOSTTY_LIB="$(CGO_ENABLED=0 go run ./scripts/resolve-ghostty-lib.go 2>/dev/null || true)"
  if [[ -n "${GHOSTTY_LIB}" && -f "${GHOSTTY_LIB}" ]]; then
    cp -f "${GHOSTTY_LIB}" "${RES_DIR}/$(basename "${GHOSTTY_LIB}")"
    echo "==> Bundled Ghostty VT engine: $(basename "${GHOSTTY_LIB}")"
  fi
fi

# Generate macOS .icns from bundled 1024px brand tile
ICON_SRC="./assets/icon-1024.png"
if [[ -f "${ICON_SRC}" ]] && command -v sips >/dev/null && command -v iconutil >/dev/null; then
  ICONSET="$(mktemp -d)/Kodo.iconset"
  mkdir -p "${ICONSET}"
  for sz in 16 32 64 128 256 512; do
    sips -z $sz $sz "${ICON_SRC}" --out "${ICONSET}/icon_${sz}x${sz}.png" >/dev/null
    sz2=$((sz * 2))
    sips -z $sz2 $sz2 "${ICON_SRC}" --out "${ICONSET}/icon_${sz}x${sz}@2x.png" >/dev/null
  done
  iconutil -c icns "${ICONSET}" -o "${RES_DIR}/Kodo.icns"
  rm -rf "$(dirname "${ICONSET}")"
fi

cat > "${CONTENTS}/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>${APP_NAME}</string>
  <key>CFBundleDisplayName</key>
  <string>${APP_NAME}</string>
  <key>CFBundleIdentifier</key>
  <string>ai.openkodo.kodo</string>
  <key>CFBundleVersion</key>
  <string>${VERSION}</string>
  <key>CFBundleShortVersionString</key>
  <string>${VERSION}</string>
  <key>CFBundleExecutable</key>
  <string>kodo</string>
  <key>CFBundleIconFile</key>
  <string>Kodo</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>LSMinimumSystemVersion</key>
  <string>13.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>CFBundleURLTypes</key>
  <array>
    <dict>
      <key>CFBundleURLName</key>
      <string>ai.openkodo.kodo</string>
      <key>CFBundleURLSchemes</key>
      <array>
        <string>openkodo</string>
        <string>kodo</string>
      </array>
    </dict>
  </array>
</dict>
</plist>
EOF

# Ad-hoc sign so local launch runs cleanly
if command -v codesign >/dev/null; then
  codesign --force --deep --sign - "${BUNDLE_DIR}" >/dev/null 2>&1 || true
fi

echo "==> Packaged ${BUNDLE_DIR}"
du -sh "${BUNDLE_DIR}" "${MACOS_DIR}/kodo"
