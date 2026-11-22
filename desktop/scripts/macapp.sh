#!/bin/sh
# Wraps the desktop binary into "Dot VPN.app" and zips it for release.
#   macapp.sh <binary> <version> <out.zip>
# Signs with $MACOS_SIGN_IDENTITY (Developer ID) when set, else ad-hoc.
# Notarizes and staples when $NOTARY_APPLE_ID, $NOTARY_PASSWORD and
# $NOTARY_TEAM_ID are also set.
set -eu

bin=$1 ver=$2 out=$3
here=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
app="$work/Dot VPN.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp "$bin" "$app/Contents/MacOS/dotvpn-desktop"
chmod 755 "$app/Contents/MacOS/dotvpn-desktop"

# .icns from the 512px app icon.
iconset="$work/app.iconset"
mkdir "$iconset"
for s in 16 32 128 256 512; do
  sips -z "$s" "$s" "$here/icons/app.png" --out "$iconset/icon_${s}x${s}.png" >/dev/null
  sips -z $((s * 2)) $((s * 2)) "$here/icons/app.png" --out "$iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o "$app/Contents/Resources/app.icns"

# Version must be numeric dotted for CFBundleVersion.
cat >"$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Dot VPN</string>
  <key>CFBundleDisplayName</key><string>Dot VPN</string>
  <key>CFBundleIdentifier</key><string>org.dotvpn.desktop</string>
  <key>CFBundleExecutable</key><string>dotvpn-desktop</string>
  <key>CFBundleIconFile</key><string>app</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$ver</string>
  <key>CFBundleVersion</key><string>$ver</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSPrincipalClass</key><string>NSApplication</string>
  <key>CFBundleURLTypes</key>
  <array>
    <dict>
      <key>CFBundleURLName</key><string>Dot VPN invite</string>
      <key>CFBundleURLSchemes</key><array><string>dv</string></array>
    </dict>
  </array>
</dict>
</plist>
EOF

id=${MACOS_SIGN_IDENTITY:--}
if [ "$id" = - ]; then
  codesign --force --deep --sign - "$app"
else
  codesign --force --deep --options runtime --timestamp --sign "$id" "$app"
fi
codesign --verify --deep --strict "$app"

zip="$work/app.zip"
ditto -c -k --keepParent "$app" "$zip"
if [ -n "${NOTARY_APPLE_ID:-}" ] && [ "$id" != - ]; then
  xcrun notarytool submit "$zip" --apple-id "$NOTARY_APPLE_ID" --password "$NOTARY_PASSWORD" \
    --team-id "$NOTARY_TEAM_ID" --wait
  xcrun stapler staple "$app"
  zip="$work/app-stapled.zip"
  ditto -c -k --keepParent "$app" "$zip"
fi
mv "$zip" "$out"
