#!/usr/bin/env bash
set -euo pipefail

MODE="${1:-}"
DATA_DIR="${RESONARE_DATA_DIR:-./resonare-data}"

if [ -z "$MODE" ]; then
  echo "Resonare 一键启动脚本"
  echo "  1) 启动中继台 (resonare-server)"
  echo "  2) 启动电台服务器 (resonare-leaf，纯后端)"
  echo "  3) Docker Compose 一键启动（中继台 + 电台服务器）"
  read -r -p "请选择 [1/2/3]: " CHOICE
  case "$CHOICE" in
    1) MODE="server" ;;
    2) MODE="leaf" ;;
    3) MODE="docker" ;;
    *) echo "无效选项"; exit 1 ;;
  esac
fi

case "$MODE" in
  server)
    BIN="${RESONARE_SERVER_BIN:-./resonare-server}"
    if [ ! -x "$BIN" ] && [ -x "./build/resonare-server" ]; then
      BIN="./build/resonare-server"
    fi
    if [ ! -x "$BIN" ]; then
      echo "未找到 resonare-server 可执行文件，请先下载发行包或运行 make server-build"
      exit 1
    fi
    HOST="${RESONARE_HOST:-localhost}"
    ADDR="${RESONARE_ADDR:-:8443}"
    mkdir -p "$DATA_DIR/server"
    echo "启动中继台: addr=$ADDR host=$HOST data=$DATA_DIR/server"
    echo "首次运行将自动生成密钥与初始 Admin Token 并保存在 $DATA_DIR/server/server-secrets.json"
    exec "$BIN" -data-dir "$DATA_DIR/server" -addr "$ADDR" -host "$HOST"
    ;;
  leaf)
    BIN="${RESONARE_LEAF_BIN:-./resonare-leaf}"
    if [ ! -x "$BIN" ] && [ -x "./build/resonare-leaf" ]; then
      BIN="./build/resonare-leaf"
    fi
    if [ ! -x "$BIN" ]; then
      echo "未找到 resonare-leaf 可执行文件，请先下载发行包或运行 make leaf-build"
      exit 1
    fi
    ADDR="${RESONARE_LEAF_ADDR:-127.0.0.1:8080}"
    mkdir -p "$DATA_DIR/leaf"
    echo "启动电台服务器（纯后端）: addr=$ADDR data=$DATA_DIR/leaf"
    echo "首次运行将自动生成 vault.key 与 station.json（可在 Web/客户端应用内管理跨域与媒体白名单）"
    exec "$BIN" -data-dir "$DATA_DIR/leaf" -addr "$ADDR"
    ;;
  docker)
    SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
    echo "使用 Docker Compose 启动中继台与电台服务器（首次运行自动初始化密钥）..."
    docker compose -f "$SCRIPT_DIR/compose.example.yml" up -d --build
    echo "查看初始 Admin Token: docker compose -f $SCRIPT_DIR/compose.example.yml logs resonare-server | grep 'admin token'"
    ;;
  *)
    echo "用法: $0 [server|leaf|docker]"
    exit 1
    ;;
esac
