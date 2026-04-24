#!/usr/bin/env bash
# Static linux/amd64 upi-datagen (CGO_ENABLED=0).
set -euo pipefail
cd "$(dirname "$0")/../datagen"
mkdir -p bin
go mod tidy
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" \
  -o bin/upi-datagen-linux-amd64 ./cmd/datagen
ls -lh bin/upi-datagen-linux-amd64
