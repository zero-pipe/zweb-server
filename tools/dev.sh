#!/usr/bin/env bash
# zweb-server dev orchestrator (Linux / macOS)
# Usage:
#   ./tools/dev.sh                  # 一键起前后端（go build 后端 + Vite 前端）
#   ./tools/dev.sh start --docker   # 可选：先 docker compose up MySQL/Redis
#   ./tools/dev.sh start --skip-build --no-browser
#   ./tools/dev.sh check            # 探测 MySQL/Redis/Docker
#   ./tools/dev.sh stop | status | restart
#
# 说明：
#   - 后端 :18091（go build -> bin/zws-server，读取 configs/config.yaml）
#   - 前端 :18092（Vite，/api 代理到 :18091）
#   - ZMS 媒体服务器不由此脚本托管，请另行启动。
#   - 日志：.dev/logs/*.log；进程状态：.dev/state.json

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEV_DIR="$ROOT/.dev"
STATE_FILE="$DEV_DIR/state.json"
LOG_DIR="$DEV_DIR/logs"
BACKEND_PORT=18091
FRONTEND_PORT=18092
CONFIG="${CONFIG:-configs/config.yaml}"
export GOTOOLCHAIN=local

ACTION="${1:-start}"
shift || true

DOCKER=0; DETACH=0; NO_BROWSER=0; QUIET=0
REQUIRE_DEPS=0; SKIP_DEPS=0; SKIP_BUILD=0
while [[ $# -gt 0 ]]; do
    case "$1" in
        --docker) DOCKER=1 ;;
        --detach) DETACH=1 ;;
        --no-browser) NO_BROWSER=1 ;;
        --quiet) QUIET=1 ;;
        --require-deps) REQUIRE_DEPS=1 ;;
        --skip-deps-check) SKIP_DEPS=1 ;;
        --skip-build) SKIP_BUILD=1 ;;
        *) echo "Unknown option: $1"; exit 1 ;;
    esac
    shift
done

declare -A LOG_OFFSETS=()

cyan() { printf '\033[36m%s\033[0m\n' "$*"; }
green() { printf '\033[32m%s\033[0m\n' "$*"; }
yellow() { printf '\033[33m%s\033[0m\n' "$*"; }
red() { printf '\033[31m%s\033[0m\n' "$*"; }

ensure_dirs() { mkdir -p "$DEV_DIR" "$LOG_DIR"; }

port_open() {
    (echo >/dev/tcp/127.0.0.1/"$1") 2>/dev/null && return 0
    (echo >/dev/tcp/::1/"$1") 2>/dev/null && return 0
    return 1
}

wait_port() {
    local port=$1 timeout=${2:-90} i=0
    while [[ $i -lt $timeout ]]; do port_open "$port" && return 0; sleep 1; i=$((i + 1)); done
    return 1
}

docker_available() { command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; }

show_deps_hints() {
    echo ""
    yellow "  MySQL/Redis 未就绪？"
    echo "    A) 本地安装 —— 启动 MySQL(:3306) + Redis(:6379)，确认 configs/config.yaml"
    echo "    B) 有 Docker ——  ./tools/dev.sh start --docker"
    echo "    C) 仅检查  ——  ./tools/dev.sh check"
}

check_local_deps() {
    local quiet=${1:-0} mysql=0 redis=0
    port_open 3306 && mysql=1
    port_open 6379 && redis=1
    if [[ "$quiet" -eq 0 ]]; then
        cyan "== Dependencies (MySQL / Redis) =="
        [[ "$mysql" -eq 1 ]] && green "  MySQL :3306  OK" || yellow "  MySQL :3306  not reachable"
        [[ "$redis" -eq 1 ]] && green "  Redis :6379  OK" || yellow "  Redis :6379  not reachable"
    fi
    [[ "$mysql" -eq 1 && "$redis" -eq 1 ]]
}

ensure_local_deps() {
    [[ "$SKIP_DEPS" -eq 1 ]] && return 0
    check_local_deps 0 && return 0
    show_deps_hints
    [[ "$REQUIRE_DEPS" -eq 1 ]] && { red "MySQL/Redis 必需（--require-deps）"; exit 1; }
    echo ""
    echo "  继续启动（DB 未就绪时后端可能起不来）..."
    if [[ "$DETACH" -eq 0 && -t 0 ]]; then
        read -r -p "继续? [y/N]: " ans
        [[ "$ans" =~ ^[yY] ]] || exit 0
    fi
}

stop_pid() {
    local pid=$1 label=$2
    [[ "${pid:-0}" -gt 0 ]] 2>/dev/null || return 0
    if kill -0 "$pid" 2>/dev/null; then
        kill "$pid" 2>/dev/null || true
        pkill -P "$pid" 2>/dev/null || true
        echo "  stopped $label (pid $pid)"
    fi
}

read_state_pid() {
    local key=$1
    grep -o "\"$key\":[0-9]*" "$STATE_FILE" 2>/dev/null | head -1 | cut -d: -f2 || echo 0
}

stop_port_listeners() {
    local port=$1
    if command -v fuser >/dev/null 2>&1; then
        fuser -k "${port}/tcp" 2>/dev/null && echo "  stopped port:$port (fuser)" || true
        return
    fi
    if command -v lsof >/dev/null 2>&1; then
        local pids; pids=$(lsof -ti ":$port" 2>/dev/null || true)
        [[ -n "$pids" ]] && { echo "$pids" | xargs -r kill -9 2>/dev/null || true; echo "  stopped port:$port (lsof)"; }
    fi
}

stop_all() {
    if [[ -f "$STATE_FILE" ]]; then
        stop_pid "$(read_state_pid frontend)" frontend
        stop_pid "$(read_state_pid backend)" backend
    fi
    stop_port_listeners "$BACKEND_PORT"
    stop_port_listeners "$FRONTEND_PORT"
    rm -f "$STATE_FILE"
}

ensure_config() {
    [[ -f "$ROOT/$CONFIG" ]] || { red "缺少 $CONFIG —— 请 cp configs/config.example.yaml configs/config.yaml 并填好数据库密码"; exit 1; }
}

ensure_frontend() {
    [[ -d "$ROOT/frontend/node_modules" ]] || { cyan "== npm install =="; (cd "$ROOT/frontend" && npm install --registry=https://registry.npmmirror.com); }
}

ensure_backend_built() {
    local exe="$ROOT/bin/zws-server"
    if [[ "$SKIP_BUILD" -eq 1 ]]; then
        [[ -x "$exe" || -f "$exe" ]] || exe="$ROOT/bin/zws-server.exe"
        [[ -f "$exe" ]] || { red "bin/zws-server 不存在 —— 去掉 --skip-build"; exit 1; }
        echo "$exe"; return
    fi
    mkdir -p "$ROOT/bin"
    cyan "== Building backend (go build) =="
    (cd "$ROOT" && go build -o "$exe" ./cmd/server) || { red "go build 失败"; exit 1; }
    green "Backend built: $exe"
    echo "$exe"
}

start_docker() {
    if ! docker_available; then
        red "Docker 不可用（未安装或守护进程未启动）。"
        exit 1
    fi
    [[ -d "$ROOT/docker" ]] || { yellow "docker/ 目录不存在，跳过 --docker"; return 0; }
    cyan "== Docker: MySQL + Redis =="
    (cd "$ROOT/docker" && docker compose up -d)
    echo "Waiting for MySQL :3306 ..."
    wait_port 3306 120 && green "MySQL ready" || yellow "MySQL 尚未就绪 —— 检查 docker logs"
    wait_port 6379 30 && green "Redis ready" || yellow "Redis 尚未就绪"
}

start_bg() {
    local tag=$1; shift
    local out="$LOG_DIR/$tag.out.log" err="$LOG_DIR/$tag.err.log"
    : >"$out"; : >"$err"
    ( "$@" >>"$out" 2>>"$err" & echo $! )
}

save_state() {
    local b=$1 f=$2
    ensure_dirs
    printf '{"backend":%s,"frontend":%s,"started":"%s"}\n' \
        "$b" "$f" "$(date -Iseconds 2>/dev/null || date)" >"$STATE_FILE"
}

init_log_offsets_to_end() {
    LOG_OFFSETS=()
    local f size
    for f in "$LOG_DIR"/*.log; do
        [[ -f "$f" ]] || continue
        size=$(wc -c <"$f" | tr -d ' ')
        LOG_OFFSETS[$f]=$size
    done
}

follow_new_logs() {
    local f tag off size
    for f in "$LOG_DIR"/*.log; do
        [[ -f "$f" ]] || continue
        tag=$(basename "$f"); tag=${tag%.out.log}; tag=${tag%.err.log}
        off=${LOG_OFFSETS[$f]:-0}
        size=$(wc -c <"$f" | tr -d ' ')
        [[ "$size" -gt "$off" ]] || continue
        tail -c +"$((off + 1))" "$f" | while IFS= read -r line || [[ -n "$line" ]]; do
            [[ -n "${line//[[:space:]]/}" ]] || continue
            printf '[%s] %s\n' "$tag" "$line"
        done
        LOG_OFFSETS[$f]=$size
    done
}

do_check() {
    check_local_deps 0 || true
    echo ""
    if docker_available; then green "  Docker: available"; else yellow "  Docker: not available"; fi
    check_local_deps 1 || show_deps_hints
}

do_status() {
    cyan "== zweb-server dev status =="
    if [[ ! -f "$STATE_FILE" ]]; then
        echo "  Not started via dev.sh"
    else
        for row in "backend:$BACKEND_PORT" "frontend:$FRONTEND_PORT"; do
            name="${row%%:*}"; port="${row##*:}"
            pid="$(read_state_pid "$name")"
            [[ "${pid:-0}" -gt 0 ]] 2>/dev/null || continue
            kill -0 "$pid" 2>/dev/null && s=running || s=stopped
            printf "  %-10s pid=%-6s %-8s :%s\n" "$name" "$pid" "$s" "$port"
        done
    fi
    echo ""
    echo "  http://127.0.0.1:$FRONTEND_PORT"
    port_open 8080 && green "  ZMS :8080 up (video ok)" || yellow "  ZMS :8080 down (预览不可用，需单独启动媒体服务器)"
}

do_start() {
    [[ -f "$STATE_FILE" ]] && yellow "State 文件存在 —— 建议先 ./tools/dev.sh stop 或用 restart"
    stop_all
    ensure_dirs
    ensure_config
    ensure_frontend
    if [[ "$DOCKER" -eq 1 ]]; then start_docker; else ensure_local_deps; fi

    cyan "== Starting backend :$BACKEND_PORT =="
    local backend_exe backend
    backend_exe=$(ensure_backend_built)
    backend=$(start_bg backend bash -c "cd '$ROOT' && exec '$backend_exe' -config '$CONFIG'")
    if ! wait_port "$BACKEND_PORT" 60; then
        tail -20 "$LOG_DIR/backend.err.log" 2>/dev/null || true
        stop_pid "$backend" backend
        red "后端未能在 :$BACKEND_PORT 启动 —— 见 .dev/logs/backend.err.log"; exit 1
    fi
    green "Backend ready (pid $backend)"

    cyan "== Starting frontend :$FRONTEND_PORT =="
    local frontend
    frontend=$(start_bg frontend bash -c "cd '$ROOT/frontend' && BROWSER=none exec npm run dev -- --host 127.0.0.1")
    if ! wait_port "$FRONTEND_PORT" 120; then
        tail -20 "$LOG_DIR/frontend.err.log" 2>/dev/null || true
        stop_pid "$frontend" frontend; stop_pid "$backend" backend
        red "前端未能在 :$FRONTEND_PORT 启动 —— 见 .dev/logs/frontend.err.log"; exit 1
    fi
    green "Frontend ready (pid $frontend)"

    save_state "$backend" "$frontend"
    cyan "== Dev stack running =="
    echo "  UI:    http://127.0.0.1:$FRONTEND_PORT"
    echo "  API:   http://localhost:$BACKEND_PORT"
    echo "  Logs:  $LOG_DIR"
    echo "  Stop:  ./tools/dev.sh stop"
    echo "  (ZMS 媒体服务器未托管，请另行启动)"
    [[ "$NO_BROWSER" -eq 0 ]] && { command -v xdg-open >/dev/null && xdg-open "http://127.0.0.1:$FRONTEND_PORT" 2>/dev/null || true; } || true

    if [[ "$DETACH" -eq 1 ]]; then echo "Detached —— 后台运行。"; return 0; fi

    trap 'stop_all; exit 0' INT TERM
    if [[ "$QUIET" -eq 1 ]]; then
        echo "Quiet 模式 —— 日志在 $LOG_DIR（Ctrl+C 停止全部）"
    else
        echo "仅显示新增日志（Ctrl+C 停止全部）。--quiet 可静默。"
        init_log_offsets_to_end
    fi
    while kill -0 "$backend" 2>/dev/null && kill -0 "$frontend" 2>/dev/null; do
        [[ "$QUIET" -eq 0 ]] && follow_new_logs
        sleep 1
    done
    yellow "有进程退出"
    stop_all
}

cd "$ROOT"
case "$ACTION" in
    start) do_start ;;
    stop)
        cyan "== Stopping zweb-server (API :$BACKEND_PORT, UI :$FRONTEND_PORT) =="
        stop_all
        if port_open "$BACKEND_PORT" || port_open "$FRONTEND_PORT"; then
            yellow "部分端口仍占用 —— 请手动检查"
        else
            green "Done."
        fi
        port_open 8080 && yellow "  :8080 仍在运行（ZMS）—— 本脚本不管理媒体服务器" || true
        ;;
    status) do_status ;;
    restart) stop_all; do_start ;;
    check) do_check ;;
    *) echo "Usage: $0 {start|stop|status|restart|check} [--docker|--detach|--no-browser|--quiet|--require-deps|--skip-deps-check|--skip-build]"; exit 1 ;;
esac
