#!/bin/bash
# Builds NabuClean.app on a Mac with Go, Node and Apple's command line tools:  ./build-mac.sh
# ./build-mac.sh release  makes it for Intel and Apple processors, with an installer (.pkg) and a portable copy (.zip)
# It is signed for this computer only. To give it to others it needs a Developer ID and Apple's notarization.
set -e
cd "$(dirname "$0")"
version=$(sed -n 's/^var Version = "\(.*\)".*/\1/p' internal/engine/engine.go)
[ -n "$version" ]
(cd ui && { [ -d node_modules ] || npm ci; } && node build.mjs --mac)

app=out/NabuClean.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1 CGO_LDFLAGS="-framework UniformTypeIdentifiers"
program="$app/Contents/MacOS/NabuClean"
make() { go build -trimpath -tags desktop,production,mac -ldflags "-w -s" -o "$1" .; }
if [ "$1" = release ]; then
  GOARCH=arm64 make "$program.arm"
  GOARCH=amd64 make "$program.intel"
  lipo -create "$program.arm" "$program.intel" -output "$program"
  rm "$program.arm" "$program.intel"
else
  make "$program"
fi

set=$(mktemp -d)/icon.iconset
mkdir "$set"
for s in 16 32 128 256 512; do
  sips -z $s $s art/icon-512.png --out "$set/icon_${s}x$s.png" > /dev/null
  [ $s = 512 ] || sips -z $((s * 2)) $((s * 2)) art/icon-512.png --out "$set/icon_${s}x$s@2x.png" > /dev/null
done
iconutil -c icns "$set" -o "$app/Contents/Resources/icon.icns"
rm -r "$(dirname "$set")"

why="NabuClean looks here for what takes up space. Nothing is removed before you choose it."
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>NabuClean</string>
  <key>CFBundleDisplayName</key><string>NabuClean</string>
  <key>CFBundleIdentifier</key><string>com.nabuxai.nabuclean</string>
  <key>CFBundleExecutable</key><string>NabuClean</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$version</string>
  <key>CFBundleVersion</key><string>$version</string>
  <key>CFBundleDevelopmentRegion</key><string>en</string>
  <key>CFBundleLocalizations</key><array><string>en</string><string>fa</string></array>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.utilities</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSDesktopFolderUsageDescription</key><string>$why</string>
  <key>NSDocumentsFolderUsageDescription</key><string>$why</string>
  <key>NSDownloadsFolderUsageDescription</key><string>$why</string>
  <key>NSRemovableVolumesUsageDescription</key><string>$why</string>
  <key>NSNetworkVolumesUsageDescription</key><string>$why</string>
  <key>NSFileProviderDomainUsageDescription</key><string>$why</string>
  <key>NSAppleEventsUsageDescription</key><string>NabuClean asks the Finder to move what you chose to the Trash.</string>
</dict></plist>
PLIST
codesign --force --sign - "$app"
codesign --verify --strict "$app"
du -sh "$app"

if [ "$1" = release ]; then
  box=$(mktemp -d)
  mkdir "$box/root" "$box/NabuClean"
  ditto "$app" "$box/root/NabuClean.app"
  # without this the installer would follow another copy of the app instead of going to Applications
  pkgbuild --quiet --analyze --root "$box/root" "$box/parts.plist"
  plutil -replace 0.BundleIsRelocatable -bool NO "$box/parts.plist"
  pkgbuild --quiet --root "$box/root" --component-plist "$box/parts.plist" --install-location /Applications \
    --identifier com.nabuxai.nabuclean --version "$version" "$box/app.pkg"
  sed "s/VERSION/$version/" installer/mac.xml > "$box/mac.xml"
  productbuild --quiet --distribution "$box/mac.xml" --package-path "$box" "out/NabuClean-$version-mac-installer.pkg"

  ditto "$app" "$box/NabuClean/NabuClean.app"
  mkdir "$box/NabuClean/NabuClean-data"
  cp installer/portable.txt "$box/NabuClean/NabuClean-data/README.txt"
  rm -f "out/NabuClean-$version-mac-portable.zip"
  ditto -c -k --norsrc --noextattr --noacl --keepParent "$box/NabuClean" "out/NabuClean-$version-mac-portable.zip"
  rm -r "$box"
  (cd out && shasum -a 256 NabuClean-$version-mac-*)
fi
