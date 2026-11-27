#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mysql_source="${1:?pass the chroot-mysql source directory}"
pg_source="${2:?pass the chroot-pg source directory}"
out="${3:-$root/build/backup-services}"
mkdir -p "$out/helpers"
cd "$root"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o "$out/backup-worker-linux-amd64" ./cmd/backup-worker
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o "$out/backup-worker-linux-arm64" ./cmd/backup-worker
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o "$out/backup-worker-windows-amd64.exe" ./cmd/backup-worker
install -m 0755 "$mysql_source/bin/chroot-mysql-pxb" "$out/helpers/chroot-mysql-pxb"
install -m 0755 "$pg_source/bin/chroot-pg-backup" "$out/helpers/chroot-pg-backup"
cd "$out"
sha256sum backup-worker-* helpers/* > SHA256SUMS
