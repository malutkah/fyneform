#!/bin/sh
# Builds dist/fyneform-<version>.vsix: one package for macOS, Windows and Linux. Needs a Mac, since macOS programs need cgo.
set -e
cd "$(dirname "$0")"
mkdir -p bin dist
pids=
for t in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os=${t%/*} arch=${t#*/} ext= cgo=0
  [ $os = windows ] && ext=.exe
  [ $os = darwin ] && cgo=1
  (cd .. && GOOS=$os GOARCH=$arch CGO_ENABLED=$cgo go build -trimpath -ldflags "-s -w" -o "vscode/bin/fyneform-$os-$arch$ext" ./cmd/fyneform) &
  pids="$pids $!"
done
for p in $pids; do wait $p; done
npx --yes @vscode/vsce@3 package --no-dependencies --allow-missing-repository --skip-license -o dist/
