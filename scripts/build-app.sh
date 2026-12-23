#!/bin/sh
# Builds the desktop app for this system into build/release.
set -eu
cd "$(dirname "$0")/.."
version=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' marketplace/plugins/session-migrator/.claude-plugin/plugin.json)
out=build/release
mkdir -p "$out"

case "$(uname -s)" in
MINGW* | MSYS* | CYGWIN*)
  go build -trimpath -tags desktop,production -ldflags "-s -w -H windowsgui" -o "$out/SessionMigrator.exe" ./cmd/app
  ;;
Darwin)
  app=build/SessionMigrator.app
  export CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=13.0
  export CGO_LDFLAGS="-framework UniformTypeIdentifiers"
  rm -rf build/SessionMigrator.app
  mkdir -p "$app/Contents/MacOS"
  for arch in arm64 amd64; do
    GOOS=darwin GOARCH=$arch go build -trimpath -tags desktop,production -ldflags "-s -w" -o "build/app-$arch" ./cmd/app
  done
  lipo -create -output "$app/Contents/MacOS/SessionMigrator" build/app-arm64 build/app-amd64
  cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleExecutable</key><string>SessionMigrator</string>
  <key>CFBundleIdentifier</key><string>io.github.avaryclan.session-migrator</string>
  <key>CFBundleName</key><string>Session Migrator</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$version</string>
  <key>CFBundleVersion</key><string>$version</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>NSHighResolutionCapable</key><true/>
</dict></plist>
EOF
  plutil -lint "$app/Contents/Info.plist"
  # Not a developer signature: it only lets the app start on Apple silicon.
  codesign --force --sign - "$app"
  codesign --verify --strict "$app"
  ditto -c -k --keepParent "$app" "$out/SessionMigrator-macos.zip"
  ;;
*)
  echo "Поддерживаются только Windows и macOS." >&2
  exit 1
  ;;
esac
echo "Готово: $out"
