#!/usr/bin/env bash
# Read-only regression checks against the release bundles. Never invoke main.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
source scripts/uninstall-legacy-linux.sh

reject() {
  if ( "$@" ) >/dev/null 2>&1; then
    printf 'Expected rejection: %s\n' "$*" >&2
    exit 1
  fi
}

check_launch jarmaster "{ path=$manager ; argv[]=$manager ; }" /data
reject check_launch jarmaster "{ path=$manager ; }" /data/jarmaster
reject check_launch jarmaster '{ path=/data/jarmaster/jarmaster-linux-amd64 ; }' /data/jarmaster
worker=/data/run/backup-worker/releases/0123456789abcdef/backup-worker
check_launch jarmaster-backup-postgres "{ path=$worker ; argv[]=$worker --root /data --engine postgres ; }" /data
reject check_launch jarmaster-backup-postgres "{ path=$worker ; argv[]=$worker --root /srv/other ; }" /data

for component in postgres nginx redis rabbitmq; do
  archive="resources/$component/linux-amd64.tar.gz"
  defaults=$(tar -xzOf "$archive" --wildcards '*/uninstall.sh')
  unit=$(tar -xzOf "$archive" --wildcards '*/systemd/chroot-*.service.in')
  command_line=$(sed -n 's/^ExecStart=//p' <<< "$unit")
  name=''
  while IFS='=' read -r key value; do
    case "$key" in
      SERVICE_NAME) name=$value ;;
      PREFIX|DATA_DIR|CONF_DIR|CERTS_DIR|WWW_DIR|LOG_DIR)
        command_line=${command_line//"@$key@"/$value} ;;
    esac
  done <<< "$defaults"
  [[ $name == chroot-* && -n $command_line ]]
  start="{ path=${command_line%% *} ; argv[]=$command_line ; }"
  check_launch "$name" "$start" ''
  reject check_launch "$name" "${start//\/opt\//\/data\/jarmaster\/run\/components\/}" ''
  reject check_launch "$name" "${start//\/var\/lib\//\/srv\/custom\/}" ''
  printf 'Checked %s.service\n' "$name"
done

reject check_tree /proc stopped
reject check_rabbit_mount /opt/chroot-rabbitmq/rootfs/unexpected
