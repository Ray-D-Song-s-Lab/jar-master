#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SRC="$ROOT/scripts/headless-test/fixtures/Hello.java"
OUT="$ROOT/scripts/headless-test/fixtures/hello.jar"
ECJ="$ROOT/resources/waragent/lib/ecj-3.26.0.jar"

[[ -f "$ECJ" ]] || { echo "missing $ECJ; run task fetch-runtime-resources first" >&2; exit 1; }
mkdir -p "$(dirname "$OUT")"
rm -f "$OUT"
java -jar "$ECJ" -source 8 -target 8 -d /tmp/jarmaster-headless-classes "$SRC"
jar --create --file "$OUT" -C /tmp/jarmaster-headless-classes Hello.class
echo "built $OUT"
