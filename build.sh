#!/bin/sh
# Local build: dist/witcher3-ua is the archive for lbk-launcher (same as CI).
set -e
cd "$(dirname "$0")"
rm -rf dist && mkdir -p dist/witcher3-ua
export CGO_ENABLED=0
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/witcher3-ua/patcher.exe ./cmd/patcher
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/witcher3-ua/patcher ./cmd/patcher
cp -r _witcher3_ua install.bat install.sh dist/witcher3-ua/
