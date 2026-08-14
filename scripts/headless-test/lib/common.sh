#!/usr/bin/env bash
# Shared helpers for headless integration tests.

random_port() {
  echo $((20000 + RANDOM % 20000))
}

test_id() {
  # GITHUB_RUN_ID is retained for workflow re-runs. Include the attempt so a
  # failed self-hosted run cannot reuse its prior chroot data directories.
  echo "${TEST_ID:-${GITHUB_RUN_ID:-local}-${GITHUB_RUN_ATTEMPT:-0}-${RANDOM}}"
}

require_root() {
  [[ ${EUID:-0} -eq 0 ]] || { echo 'headless test requires root' >&2; exit 1; }
}

require_command() {
  local name=$1
  command -v "$name" >/dev/null || { echo "missing command: $name" >&2; exit 1; }
}

dump_service() {
  local service=$1
  {
    echo "--- systemctl status $service ---"
    systemctl status "$service" --no-pager 2>&1 | head -25 || true
    echo "--- journal ---"
    journalctl -u "$service" --no-pager -n 30 2>&1 || true
  } >&2
}

wait_http() {
  local url=$1 attempts=${2:-60}
  for _ in $(seq 1 "$attempts"); do
    if curl -sf -o /dev/null "$url"; then
      return 0
    fi
    sleep 1
  done
  echo "HTTP not ready: $url" >&2
  return 1
}

note_summary() {
  local line=$1
  if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
    echo "$line" >>"$GITHUB_STEP_SUMMARY"
  fi
  echo "$line"
}

unmount_chroot_prefix() {
  local prefix=$1
  grep -F "$prefix/rootfs" /proc/mounts 2>/dev/null | awk '{print $2}' | sort -r | while read -r mp; do
    umount "$mp" 2>/dev/null || umount -l "$mp" 2>/dev/null || true
  done
}
