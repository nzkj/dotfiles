#!/bin/sh
# Build Water.app — a double-clickable menu bar app. No Xcode needed.
# A .app is just a folder: a compiled binary + an Info.plist describing it.
#
#   ./build.sh        rebuild after editing water.swift
#   open Water.app    launch it (or double-click in Finder)
set -e
cd "$(dirname "$0")"

APP="Water.app"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS"

swiftc water.swift -o "$APP/Contents/MacOS/water"

cat > "$APP/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleName</key>                 <string>Water</string>
    <key>CFBundleIdentifier</key>           <string>com.keegan.water</string>
    <key>CFBundleExecutable</key>           <string>water</string>
    <key>CFBundlePackageType</key>          <string>APPL</string>
    <key>CFBundleVersion</key>              <string>1</string>
    <key>CFBundleShortVersionString</key>   <string>1.0</string>
    <key>LSUIElement</key>                  <true/>
</dict>
</plist>
PLIST

echo "Built $APP"
