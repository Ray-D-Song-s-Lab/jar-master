#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mysql_source="${1:?pass the chroot-mysql source directory}"
pg_source="${2:?pass the chroot-pg source directory}"
out="${3:-$root/build/backup-services}"
mkdir -p "$out/helpers"
out="$(cd "$out" && pwd)"
cd "$root"
task build:web
for target in windows-amd64 linux-amd64 linux-arm64; do
  build_task="build:$target"
  suffix=''
  if [[ "$target" == windows-amd64 ]]; then
    build_task=build:windows
    suffix=.exe
  fi
  task "$build_task"
  cp "$root/build/jarmaster-$target$suffix" "$out/"
done
install -m 0755 "$mysql_source/bin/chroot-mysql-pxb" "$out/helpers/chroot-mysql-pxb"
install -m 0755 "$pg_source/bin/chroot-pg-backup" "$out/helpers/chroot-pg-backup"
cd "$out"
sha256sum jarmaster-* helpers/* > SHA256SUMS
