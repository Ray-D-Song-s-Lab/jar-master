#!/usr/bin/env bash
# Offline removal of the legacy /data executable and /opt/chroot-* installation.
# Only the explicitly listed systemd services and verified paths are eligible.
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C SYSTEMD_PAGER=cat
readonly manager=/data/jarmaster-linux-amd64
readonly rabbit=/opt/chroot-rabbitmq/rootfs
readonly unit_dir=/etc/systemd/system
readonly -a candidates=(jarmaster jarmaster-backup-mysql jarmaster-backup-postgres
                        chroot-nginx chroot-rabbitmq chroot-redis chroot-pg)
declare -a units=() paths=() mounts=()
declare -A identity=()
apply=0
purge=0

die() { printf '终止：%s\n' "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
bash uninstall-legacy-linux.sh --check            仅检查并显示计划（默认）
bash uninstall-legacy-linux.sh --apply            卸载旧服务及 /opt 下的四个组件运行环境
bash uninstall-legacy-linux.sh --check --purge    预览彻底卸载
bash uninstall-legacy-linux.sh --apply --purge    另删已确认的旧数据、配置、日志、凭据、/data/run 和旧程序
不创建备份。仅适用于旧程序在 /data、组件使用 /opt 默认路径的 Linux 主机。
EOF
}

# A missing unit is normal on a host without backup workers or on a repeat run.
# Other systemctl failures must not be mistaken for missing services.
read_unit() {
  local name=$1 output key value
  state='' active='' fragment='' working='' start='' id='' reload=''
  if ! output=$(systemctl show "$name.service" --no-pager \
      -p Id -p LoadState -p ActiveState -p FragmentPath -p WorkingDirectory \
      -p ExecStart -p NeedDaemonReload); then
    [[ $'\n'$output$'\n' == *$'\nLoadState=not-found\n'* ]] || die "无法查询 $name.service"
  fi
  while IFS='=' read -r key value; do
    case "$key" in
      Id) id=$value ;;
      LoadState) state=$value ;;
      ActiveState) active=$value ;;
      FragmentPath) fragment=$value ;;
      WorkingDirectory) working=$value ;;
      ExecStart) start=$value ;;
      NeedDaemonReload) reload=$value ;;
    esac
  done <<< "$output"
  [[ -n $state ]] || die "无法确认 $name.service 的状态"
}

check_path() {
  local resolved
  resolved=$(realpath -m -- "$1") || die "无法解析 $1"
  [[ $resolved == "$1" && ! -L $1 ]] || die "发现符号链接或路径变化 $1"
}

check_launch() {
  local name=$1 start=$2 working=$3 exe arg path
  [[ $start == *'path='* ]] || die "无法读取 $name 的 ExecStart"
  exe=${start#*path=}
  exe=${exe%% *}
  check_path "$exe"
  case "$name" in
    jarmaster)
      [[ $exe == "$manager" && $working == /data ]] || die "JarMaster 位于其他目录，拒绝卸载 $exe"
      ;;
    jarmaster-backup-*)
      [[ $working == /data && $exe =~ ^/data/run/backup-worker/releases/[a-f0-9]+/backup-worker$ &&
         $start == *' --root /data '* ]] ||
        die "备份服务不属于 /data 下的旧安装 $exe"
      ;;
    chroot-*)
      [[ $exe == "/opt/$name/bin/$name-run" ]] || die "组件使用了其他安装目录 $exe"
      [[ $start == *" --rootfs /opt/$name/rootfs "* ]] || die "无法确认 $name 的 rootfs"
      for arg in rootfs data-dir conf-dir certs-dir www-dir log-dir; do
        case "$arg" in
          rootfs)    path="/opt/$name/rootfs" ;;
          data-dir)  path="/var/lib/$name/data" ;;
          conf-dir)  path="/etc/$name/conf"; [[ $name != chroot-nginx ]] || path+=.d ;;
          certs-dir) path="/etc/$name/certs" ;;
          www-dir)   path="/var/lib/$name/www" ;;
          log-dir)   path="/var/log/$name" ;;
        esac
        if [[ $start == *" --$arg="* || ( $start == *" --$arg "* && $start != *" --$arg $path "* ) ]]; then
          die "$name 的 --$arg 不是默认路径 $path"
        fi
      done
      ;;
  esac
}

check_owner() {
  local name=$1 expected="$unit_dir/$1.service"
  [[ $state == loaded && $id == "$name.service" && $fragment == "$expected" ]] ||
    die "$name.service 来源不符，检查 systemctl show $name -p FragmentPath"
  [[ -f $expected && ! -L $expected && $(stat -c %u -- "$expected") == 0 ]] ||
    die "服务文件异常 $expected"
  [[ $reload != yes ]] || die "$name.service 已在磁盘上修改，请核对并执行 systemctl daemon-reload 后重试"
  check_launch "$name" "$start" "$working"
}

plan_unit() {
  local name=$1
  read_unit "$name"
  if [[ $state == not-found ]]; then
    [[ $active == inactive && ! -e $unit_dir/$name.service && ! -L $unit_dir/$name.service ]] ||
      die "$name 的状态与服务文件不一致"
    printf '跳过未安装的 %s\n' "$name"
    return
  fi
  check_owner "$name"
  units+=("$name")
  printf '卸载服务  %s.service (%s)\n' "$name" "$active"
  case "$name" in
    jarmaster)
      if ((purge)); then
        check_path /data/run/database/manage.db
        check_path /data/run/resources/application.yml
        [[ -f /data/run/database/manage.db && -f /data/run/resources/application.yml && -f $manager ]] ||
          die '无法确认 /data/run 和旧程序的归属，请使用不带 --purge 的模式'
        paths+=(/data/run "$manager")
      fi
      ;;
    chroot-*)
      paths+=("/opt/$name")
      if ((purge)); then
        paths+=("/var/lib/$name" "/etc/$name")
        if [[ $name == chroot-nginx || $name == chroot-rabbitmq ]]; then
          paths+=("/var/log/$name")
        fi
      fi
      ;;
  esac
}

# Compare the live mount's device and inode with the expected bind source.
# A same-filesystem bind mount can otherwise survive --one-file-system.
check_rabbit_mount() {
  local target=$1 source
  check_path "$target"
  case "$target" in
    "$rabbit/var/lib/rabbitmq") source=/var/lib/chroot-rabbitmq/data ;;
    "$rabbit/etc/rabbitmq") source=/etc/chroot-rabbitmq/conf ;;
    "$rabbit/var/log/rabbitmq") source=/var/log/chroot-rabbitmq ;;
    "$rabbit/proc")
      [[ $(findmnt -rn -o FSTYPE --mountpoint "$target") == proc ]] || die "未知挂载 $target"
      return ;;
    *) die "未知挂载 $target" ;;
  esac
  check_path "$source"
  [[ -d $source && $source -ef $target ]] || die "挂载来源与 $source 不一致 $target"
}

check_tree() {
  local path=$1 mode=$2 target list current=absent
  check_path "$path"
  if [[ -e $path ]]; then
    current=$(stat -c '%d:%i' -- "$path") || die "无法检查 $path"
  fi
  if [[ $mode == plan ]]; then
    identity[$path]=$current
  elif [[ $current != "${identity[$path]}" ]]; then
    die "路径在检查后发生变化 $path"
  fi
  list=$(findmnt -rn -o TARGET) || die '无法读取挂载表'
  [[ -n $list ]] || die '挂载表为空'
  while IFS= read -r target; do
    [[ $target == "$path" || $target == "$path/"* ]] || continue
    [[ $mode == plan && $path == /opt/chroot-rabbitmq ]] || die "仍有挂载，拒绝删除 $target"
    check_rabbit_mount "$target"
    mounts+=("$target")
    printf '解除挂载  %s\n' "$target"
  done <<< "$list"
}

main() {
  case "$*" in
    ''|--check) ;;
    --apply) apply=1 ;;
    '--check --purge') purge=1 ;;
    '--apply --purge') apply=1; purge=1 ;;
    -h|--help) usage; return ;;
    *) usage >&2; exit 2 ;;
  esac
  ((EUID == 0)) || die '请使用 root 运行'
  cd /
  findmnt -rn --mountpoint /data -o SOURCE,TARGET || die '/data 没有独立挂载'
  [[ ! -e /data/run/install-layout.json && ! -L /data/run/install-layout.json ]] ||
    die '/data 已有集中存储布局，拒绝运行旧版卸载脚本'

  local name path target
  for name in "${candidates[@]}"; do plan_unit "$name"; done
  if ((${#units[@]} == 0)); then echo '未找到旧服务，没有执行删除。'; return; fi
  for path in "${paths[@]}"; do
    check_tree "$path" plan
    if [[ -e $path ]]; then printf '删除路径  %s\n' "$path"; fi
  done
  if ((!apply)); then echo '检查通过，尚未停服或删除文件。'; return; fi

  for name in "${units[@]}"; do
    printf '停止服务  %s\n' "$name"
    systemctl stop "$name.service"
  done
  for target in "${mounts[@]}"; do
    if findmnt -rn --mountpoint "$target" >/dev/null; then
      check_rabbit_mount "$target"
      umount -- "$target"
    fi
  done
  for path in "${paths[@]}"; do check_tree "$path" stopped; done
  for name in "${units[@]}"; do
    read_unit "$name"
    check_owner "$name"
    [[ $active == inactive ]] || die "$name 未完全停止"
    systemctl disable "$name.service"
    unlink "$unit_dir/$name.service"
  done
  systemctl daemon-reload
  for name in "${units[@]}"; do
    read_unit "$name"
    [[ $state == not-found && $active == inactive ]] || die "$name 仍存在，已保留目录"
  done
  for path in "${paths[@]}"; do
    check_tree "$path" stopped
    if [[ -e $path ]]; then
      printf '正在删除  %s\n' "$path"
      rm -r --one-file-system --preserve-root=all -- "$path"
    fi
  done
  echo '旧服务已卸载。可将正式版安装到 /data/jarmaster。'
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then main "$@"; fi
