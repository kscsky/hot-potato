#!/usr/bin/env bash
# 一键部署 dogfood 环境：构建 web/api 镜像与 daemon exe → 热替换本机 daemon →
# 启动容器栈 → 健康检查 → 版本回报。
#
# 用法：
#   scripts/deploy-dogfood.sh                 # 部署 web + api + daemon（默认）
#   scripts/deploy-dogfood.sh web             # 只重建 web
#   scripts/deploy-dogfood.sh api daemon      # 只重建 api 和 daemon
#   scripts/deploy-dogfood.sh --no-proxy      # 不走代理（默认走 HP_PROXY）
#
# 环境变量：
#   HP_PROXY        构建用代理，默认 http://10.1.250.160:7777
#   HP_DEPLOY_VERSION  自定义版本号，默认 <时间戳>-<git sha>
#   DOGFOOD_DIR     dogfood 配置目录，默认 /d/hotpotato-data/dogfood
#   HP_DAEMON_EXE   daemon exe 路径，默认 services/daemon/hotpotato-daemon.exe
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PROXY="${HP_PROXY:-http://10.1.250.160:7777}"
DOGFOOD_DIR="${DOGFOOD_DIR:-/d/hotpotato-data/dogfood}"
DAEMON_EXE="${HP_DAEMON_EXE:-$ROOT/services/daemon/hotpotato-daemon.exe}"
COMPOSE_PROJECT="${HP_DEPLOY_PROJECT:-hot-potato-dogfood}"

COMPONENTS=()
for arg in "$@"; do
  case "$arg" in
    --no-proxy) PROXY="" ;;
    web|api|daemon) COMPONENTS+=("$arg") ;;
    *) echo "未知参数：$arg（可用：web api daemon --no-proxy）" >&2; exit 2 ;;
  esac
done
if [ "${#COMPONENTS[@]}" -eq 0 ]; then
  COMPONENTS=(web api daemon)
fi

has_component() {
  local item
  for item in "${COMPONENTS[@]}"; do [ "$item" = "$1" ] && return 0; done
  return 1
}

VERSION="${HP_DEPLOY_VERSION:-$(date +%Y%m%d-%H%M%S)-$(git rev-parse --short HEAD)}"
echo "==> 部署版本：$VERSION"
echo "==> 组件：${COMPONENTS[*]}"

if [ -n "$PROXY" ]; then
  export HTTP_PROXY="$PROXY" HTTPS_PROXY="$PROXY"
  echo "==> 构建代理：$PROXY"
fi

compose() {
  docker compose -p "$COMPOSE_PROJECT" \
    -f compose.prod.yml \
    -f "$DOGFOOD_DIR/dogfood.override.yml" \
    --env-file "$DOGFOOD_DIR/dogfood.env" "$@"
}

# ---------- 构建 ----------
if has_component api; then
  echo "==> 构建 api 镜像"
  compose build api
fi
if has_component web; then
  echo "==> 构建 web 镜像"
  compose build web
fi
if has_component daemon; then
  echo "==> 构建 daemon（version=$VERSION）"
  (cd services/daemon && go build -trimpath \
    -ldflags="-s -w -X hotpotato/daemon/internal/loop.Version=$VERSION" \
    -o hotpotato-daemon.new.exe ./cmd/hotpotato-daemon)
fi

# ---------- 替换本机 daemon ----------
# 正在运行的 exe 被系统锁定，先停进程、整体替换、再按原命令行拉起。
# 命令行（含 token）在运行时从 WMI 读取，不落盘到仓库。
if has_component daemon; then
  echo "==> 热替换 daemon：$DAEMON_EXE"
  PS1_FILE="$(mktemp --suffix=.ps1)"
  trap 'rm -f "$PS1_FILE"' EXIT
  cat > "$PS1_FILE" <<'PSEOF'
$exe = $env:DAEMON_EXE_WIN
$newExe = [System.IO.Path]::ChangeExtension($exe, "new.exe")
$ErrorActionPreference = "Stop"
$logDir = $env:LOG_DIR_WIN
New-Item -ItemType Directory -Force -Path $logDir | Out-Null
$escaped = $exe.Replace("\", "\\")
$procs = @(Get-CimInstance Win32_Process -Filter "ExecutablePath = '$escaped'")
$stamp = Get-Date -Format "yyyyMMdd-HHmmss"
$cmds = @()
foreach ($p in $procs) {
  $cmd = $p.CommandLine
  if ($cmd.StartsWith("`"")) {
    $argLine = $cmd.Substring($cmd.IndexOf("`"", 1) + 1).Trim()
  } else {
    $argLine = $cmd.Substring($cmd.IndexOf(" ")).Trim()
  }
  $cmds += $argLine
  Write-Host ("  stop daemon pid=" + $p.ProcessId)
  Stop-Process -Id $p.ProcessId -Force
}
if ($procs.Count -gt 0) { Start-Sleep -Seconds 2 }
Move-Item -Force $newExe $exe
$started = @()
foreach ($argLine in $cmds) {
  $out = Join-Path $logDir "daemon-$stamp-$($started.Count).log"
  $err = Join-Path $logDir "daemon-$stamp-$($started.Count).err.log"
  $proc = Start-Process -FilePath $exe -ArgumentList $argLine -WorkingDirectory (Split-Path $exe) -RedirectStandardOutput $out -RedirectStandardError $err -WindowStyle Hidden -PassThru
  $started += $proc.Id
  Write-Host ("  started pid=" + $proc.Id + " log " + $out)
}
Write-Host ("daemon swap done: " + $started.Count + " process(es)")
if ($started.Count -eq 0) { exit 3 }
PSEOF
  PS1_OUT="$(mktemp)"
  rc=0
  DAEMON_EXE_WIN="$(cygpath -w "$DAEMON_EXE")" \
  LOG_DIR_WIN="$(cygpath -w "${HP_DAEMON_LOG_DIR:-/d/hotpotato-data/logs}")" \
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(cygpath -w "$PS1_FILE")" >"$PS1_OUT" 2>&1 || rc=$?
  cat "$PS1_OUT"
  rm -f "$PS1_FILE" "$PS1_OUT"
  trap - EXIT
  [ $rc -eq 0 ] || { echo "daemon 热替换失败（exit $rc）" >&2; exit $rc; }
fi

# ---------- 启动容器栈 ----------
# HP_MIN_DAEMON_VERSION 随部署版本写入 api，旧 daemon 将无法认领新任务。
if has_component api || has_component web; then
  echo "==> 启动容器栈"
  export HP_MIN_DAEMON_VERSION="$VERSION"
  UP_TARGETS=()
  has_component api && UP_TARGETS+=(api)
  has_component web && UP_TARGETS+=(web)
  compose up -d "${UP_TARGETS[@]}"
fi

# ---------- 健康检查 ----------
echo "==> 健康检查"
fail=0

if has_component api; then
  api_ok=""
  for _ in $(seq 1 36); do
    if curl --noproxy '*' -fsS "http://127.0.0.1:18085/statusz" >/dev/null 2>&1; then
      api_ok=1; break
    fi
    sleep 5
  done
  if [ -n "$api_ok" ]; then echo "  ✓ api :18085 /statusz 正常"; else echo "  ✗ api 未就绪" >&2; fail=1; fi
fi

if has_component web; then
  web_code="$(curl --noproxy '*' -sk -o /dev/null -w "%{http_code}" "https://localhost:18443/" || true)"
  if [ "$web_code" != "200" ]; then
    echo "  … https://localhost:18443 返回 $web_code，重启 nginx 后重试"
    docker restart "$COMPOSE_PROJECT-nginx-1" >/dev/null
    sleep 3
    web_code="$(curl --noproxy '*' -sk -o /dev/null -w "%{http_code}" "https://localhost:18443/" || true)"
  fi
  if [ "$web_code" = "200" ]; then echo "  ✓ nginx 18443 正常"; else echo "  ✗ nginx 18443 返回 $web_code" >&2; fail=1; fi
fi

if has_component daemon; then
  daemon_version="$("$DAEMON_EXE" --version 2>/dev/null || echo unknown)"
  if [ "$daemon_version" = "$VERSION" ]; then
    echo "  ✓ daemon 版本 $daemon_version"
  else
    echo "  ✗ daemon 版本不符：$daemon_version（期望 $VERSION）" >&2; fail=1
  fi
fi

echo ""
if [ "$fail" -eq 0 ]; then
  echo "部署完成：$VERSION"
else
  echo "部署完成但健康检查未全部通过，请检查上面的 ✗ 项。" >&2
  exit 1
fi
