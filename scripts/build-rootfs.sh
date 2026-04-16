#!/bin/sh
set -e
cd "$(dirname "$0")/.."

mkdir -p rootfs/bin
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o rootfs/bin/hello ./rootfs/hello.go
chmod +x rootfs/bin/hello

echo "rootfs/bin/hello built successfully"
