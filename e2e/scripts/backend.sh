#!/usr/bin/env bash
# 端到端测试用的后端：每次用一个新建的空库，开发模式（模拟支付、模拟短信、模拟打款）加演示数据。
set -euo pipefail
cd "$(dirname "$0")/../../server"
DB="${E2E_DB:-gameplatform_e2e}"
MYSQL_HOST="${E2E_MYSQL_HOST:-127.0.0.1}"
MYSQL_PW="${E2E_MYSQL_ROOT_PASSWORD:-root}"
mysql -h"$MYSQL_HOST" -uroot -p"$MYSQL_PW" -e "DROP DATABASE IF EXISTS \`$DB\`; CREATE DATABASE \`$DB\`" 2>/dev/null
BIN="$(mktemp -d)/gpserver"
go build -o "$BIN" ./cmd/server
export DATABASE_DSN="root:${MYSQL_PW}@tcp(${MYSQL_HOST}:3306)/${DB}"
export JWT_SECRET=e2e-jwt-secret-0123456789abcdef0123
export CREDENTIAL_KEY=000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f
export DEV_MODE=1 DEV_SEED=1
export BOOTSTRAP_ADMIN_PHONE=13900000000 BOOTSTRAP_ADMIN_PASSWORD=adminpass1
export PUBLIC_BASE_URL=http://127.0.0.1:5173
export UPLOAD_DIR="$(mktemp -d)"
export ADDR=127.0.0.1:8080
# 演示用的假备案号，测网页底部的备案号显示
export ICP_NO='京ICP备00000000号-1' POLICE_NO='京公网安备11010502000001号'
exec "$BIN"
