#!/usr/bin/env sh
set -eu
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT/web"
npm install
npm run build
rm -rf "$ROOT/internal/frontend/dist"
cp -R "$ROOT/web/dist" "$ROOT/internal/frontend/dist"
cd "$ROOT"
mkdir -p bin
go build -trimpath -ldflags="-s -w" -o bin/zero-devops-shell ./cmd/server
echo "Built bin/zero-devops-shell"
