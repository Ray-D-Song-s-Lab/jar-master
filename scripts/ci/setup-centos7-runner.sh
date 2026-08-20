#!/usr/bin/env bash
set -euo pipefail

# Idempotent CentOS 7 self-hosted runner setup for jar-master headless-test.
# Usage (on the runner host as root, after copying this script):
#   REGISTRATION_TOKEN=... bash setup-centos7-runner.sh
#
# Or from a workstation with gh authenticated:
#   bash setup-centos7-runner.sh --register-via-gh Ray-D-Song-s-Lab/jar-master

REPO="${REPO:-Ray-D-Song-s-Lab/jar-master}"
NAME="${NAME:-centos7-kernel310-jarmaster}"
SOURCE="${SOURCE:-/opt/actions-runner-mysql}"
DIR="${DIR:-/opt/actions-runner-jarmaster}"
RUNNER_USER="${RUNNER_USER:-github-runner}"

register_via_gh=false
if [[ "${1:-}" == "--register-via-gh" ]]; then
  register_via_gh=true
  REPO="${2:?usage: setup-centos7-runner.sh --register-via-gh OWNER/REPO}"
fi

[[ $EUID -eq 0 ]] || { echo 'run as root' >&2; exit 1; }
[[ -d "$SOURCE" ]] || { echo "source runner missing: $SOURCE" >&2; exit 1; }

echo '== ensuring JDK 8 is installed =='
if ! rpm -q java-1.8.0-openjdk-devel >/dev/null 2>&1; then
  yum install -y java-1.8.0-openjdk-devel
fi
command -v java >/dev/null || { echo 'java is unavailable after JDK installation' >&2; exit 1; }
command -v jar >/dev/null || { echo 'jar is unavailable after JDK installation' >&2; exit 1; }
java -version
jar --help >/dev/null

if [[ -z "${REGISTRATION_TOKEN:-}" ]]; then
  if $register_via_gh; then
    REGISTRATION_TOKEN="$(gh api --method POST "/repos/$REPO/actions/runners/registration-token" --jq .token)"
  else
    echo 'set REGISTRATION_TOKEN or pass --register-via-gh OWNER/REPO' >&2
    exit 2
  fi
fi

if [[ -d "$DIR" ]]; then
  unit_glob="/etc/systemd/system/actions.runner."*
  for unit in $unit_glob; do
    [[ -e "$unit" ]] || continue
    if grep -q "$DIR" "$unit" 2>/dev/null || grep -q "$NAME" "$unit" 2>/dev/null; then
      (cd "$DIR" && ./svc.sh stop || true; ./svc.sh uninstall || true)
    fi
  done
  rm -rf "$DIR"
fi

echo "== cloning runner tree to $DIR =="
cp -a "$SOURCE" "$DIR"
cd "$DIR"
rm -rf _work _diag .runner .runner_migrated .credentials .credentials_rsaparams .service .path
cat > .env <<EOF
LANG=C.UTF-8
LD_LIBRARY_PATH=$DIR/compat/lib
EOF
chown -R "$RUNNER_USER:$RUNNER_USER" "$DIR"

echo "== node versions =="
"$DIR/externals/node20/bin/node" --version
"$DIR/externals/node24/bin/node" --version

echo "== configuring runner $NAME for $REPO =="
sudo -u "$RUNNER_USER" env LD_LIBRARY_PATH="$DIR/compat/lib" ./config.sh \
  --unattended --replace \
  --url "https://github.com/$REPO" \
  --token "$REGISTRATION_TOKEN" \
  --name "$NAME" \
  --labels "$NAME" \
  --work _work

echo "== installing service =="
./svc.sh install "$RUNNER_USER"
UNIT="$(basename "$(ls /etc/systemd/system/actions.runner.*"$NAME"*.service | head -1)")"
mkdir -p "/etc/systemd/system/$UNIT.d"
cat > "/etc/systemd/system/$UNIT.d/compat.conf" <<EOF
[Service]
Environment=LD_LIBRARY_PATH=$DIR/compat/lib
EOF
systemctl daemon-reload
systemctl restart "$UNIT"
sleep 5
systemctl is-active "$UNIT"
./svc.sh status | head -15

echo "runner $NAME ready for $REPO"
