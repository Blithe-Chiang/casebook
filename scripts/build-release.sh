#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

export GOPROXY="${GOPROXY:-https://proxy.golang.org,direct}"
VERSION="${VERSION:-$(python3 -c 'import json;print(json.load(open("mygo.json"))["version"])')}"
MAIN_VERSION="$(sed -n 's/^var version = "\(.*\)"/\1/p' main.go)"
BUNDLE_VERSION="$(python3 -c 'import json;print(json.load(open("mygo.json"))["version"])')"
if [[ "$VERSION" != "$MAIN_VERSION" || "$VERSION" != "$BUNDLE_VERSION" ]]; then
  echo "版本不一致：requested=$VERSION main.go=$MAIN_VERSION mygo.json=$BUNDLE_VERSION" >&2
  exit 1
fi

OUT="${OUT:-$ROOT/dist}"
STAGE="$OUT/.mygo-build"
APP_NAME="Casebook"
if [[ -d "$OUT" ]]; then
  find "$OUT" -mindepth 1 -delete
else
  mkdir -p "$OUT"
fi
mkdir -p "$STAGE"

echo "==> Building macOS arm64 and Windows amd64 ($VERSION)"
MYGO_LDFLAGS="-X main.version=$VERSION" \
  GOFLAGS="-tags=mygo_nowebview" \
  go tool mygo build -o "$STAGE" -platform darwin/arm64,windows/amd64 \
  -skip-installer -skip-dmg

APP="$STAGE/darwin-arm64/$APP_NAME.app"
EXE="$STAGE/windows-amd64/$APP_NAME.exe"
if [[ ! -d "$APP" || ! -f "$EXE" ]]; then
  echo "MyGo 构建产物缺失：$APP 或 $EXE" >&2
  exit 1
fi
if [[ "$(lipo -archs "$APP/Contents/MacOS/$APP_NAME")" != "arm64" ]]; then
  echo "macOS 产物不是 arm64-only：$(lipo -archs "$APP/Contents/MacOS/$APP_NAME")" >&2
  exit 1
fi

WEBVIEW2_MARKERS='WebView2Loader\.dll|msedgewebview2\.exe|CreateCoreWebView2EnvironmentWithOptions|WEBVIEW2_USER_DATA_FOLDER|internal/webview2'
if strings -a "$EXE" | grep -Eq "$WEBVIEW2_MARKERS"; then
  echo "Windows 产物仍包含 WebView2 代码或字符串" >&2
  exit 1
fi

plutil -extract CFBundleShortVersionString raw -o - "$APP/Contents/Info.plist" | grep -qx "$VERSION"
codesign --verify --deep --strict "$APP"

echo "==> Running packaged acceptance loop"
go run ./tools/acceptance -binary "$APP/Contents/MacOS/$APP_NAME"

echo "==> Packaging"
ditto -c -k --norsrc --noextattr --keepParent "$APP" \
  "$OUT/$APP_NAME-$VERSION-macos-arm64.zip"
(
  cd "$STAGE/windows-amd64"
  zip -q -X "$OUT/$APP_NAME-$VERSION-windows-amd64.zip" "$APP_NAME.exe"
)
(
  cd "$OUT"
  shasum -a 256 ./Casebook-*.zip > SHA256SUMS.txt
)

find "$STAGE" -mindepth 1 -delete
rmdir "$STAGE"

echo
echo "Artifacts:"
ls -lh "$OUT"
cat "$OUT/SHA256SUMS.txt"
