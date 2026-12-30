#!/bin/bash
# Builds NabuClean.exe on any computer with Go and Node:  ./build.sh
# ./build.sh release  also makes the installer (needs makensis from NSIS) and a portable copy (.zip)
set -e
cd "$(dirname "$0")"
(cd ui && { [ -d node_modules ] || npm ci; } && node build.mjs)
which go-winres > /dev/null || go install github.com/tc-hib/go-winres@latest
go-winres make --arch amd64 --in winres/winres.json
mkdir -p out
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags desktop,production -ldflags "-w -s -H windowsgui" -o out/NabuClean.exe .

if [ "$1" = release ]; then
  version=$(sed -n 's/^var Version = "\(.*\)".*/\1/p' internal/engine/engine.go)
  [ -n "$version" ]
  LC_ALL=en_US.UTF-8 makensis -V2 -INPUTCHARSET UTF8 -DVERSION="$version" installer/windows.nsi
  box=$(mktemp -d)
  mkdir -p "$box/NabuClean/NabuClean-data"
  cp out/NabuClean.exe "$box/NabuClean/"
  cp installer/portable.txt "$box/NabuClean/NabuClean-data/README.txt"
  zip="$PWD/out/NabuClean-$version-windows-portable.zip"
  rm -f "$zip"
  (cd "$box" && zip -q -r -X "$zip" NabuClean)
  rm -r "$box"
fi
ls -la out
