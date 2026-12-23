#!/bin/bash
# Builds NabuClean.exe on any computer with Go and Node:  ./build.sh
set -e
cd "$(dirname "$0")"
(cd ui && { [ -d node_modules ] || npm ci; } && node build.mjs)
which go-winres > /dev/null || go install github.com/tc-hib/go-winres@latest
go-winres make --arch amd64 --in winres/winres.json
mkdir -p out
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -tags desktop,production -ldflags "-w -s -H windowsgui" -o out/NabuClean.exe .
ls -la out
