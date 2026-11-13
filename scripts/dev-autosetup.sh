#!/usr/bin/env bash
# AegisLoop ローカル開発環境 自動セットアップ（Docker 不要の手動経路）
#
# PostgreSQL の起動・DB 作成 → フロントエンド静的ビルド（日本語既定）→
# 日本語 UI 埋め込みでバックエンドをビルド → 起動 → 初回の管理者パスワード設定（/api/auth/init）
# までを一息で行い、「すぐログインできる状態」にする。
#
# 標準の入口は Docker を使う ./scripts/local-start.sh。本スクリプトは Docker を
# 使えない環境向けの自動化で、local-start.sh が内部でやることを素のプロセスで行う。
#
# 環境変数で上書き可能:
#   PGPORT              PostgreSQL ポート            (既定 55432)
#   PGDATA              PostgreSQL データディレクトリ (既定 /tmp/pgtest/data)
#   HTTP_ADDR           バックエンド待受            (既定 127.0.0.1:8787)
#   ARTEX_ADMIN_PASSWORD 管理者パスワード            (既定: 自動生成)
set -euo pipefail

REPO="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$REPO"

PGPORT="${PGPORT:-55432}"
PGDATA="${PGDATA:-/tmp/pgtest/data}"
PGSOCKDIR="$(dirname "$PGDATA")"
HTTP_ADDR="${HTTP_ADDR:-127.0.0.1:8787}"
PGBIN="$(ls -d /usr/lib/postgresql/*/bin 2>/dev/null | sort -V | tail -1)"
BIN="$REPO/.local-runtime/artex"
CREDFILE="$REPO/.local-runtime/admin-credentials.txt"

log() { printf '\033[36m[autosetup]\033[0m %s\n' "$*"; }

# 0) 管理者パスワード（未指定なら生成）
if [ -z "${ARTEX_ADMIN_PASSWORD:-}" ]; then
  ARTEX_ADMIN_PASSWORD="$(head -c18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c20)"
  GENERATED=1
fi

# 1) PostgreSQL 起動（root 不可なので postgres ユーザーで）
log "PostgreSQL を確認/起動 (port=$PGPORT, data=$PGDATA)"
if [ ! -s "$PGDATA/PG_VERSION" ]; then
  log "データディレクトリが無いので initdb"
  mkdir -p "$PGDATA"; chown -R postgres:postgres "$PGSOCKDIR"
  su postgres -c "$PGBIN/initdb -D $PGDATA -A trust -U postgres" >/dev/null
fi
chown -R postgres:postgres "$PGSOCKDIR"
if ! su postgres -c "$PGBIN/pg_ctl -D $PGDATA status" >/dev/null 2>&1; then
  su postgres -c "$PGBIN/pg_ctl -D $PGDATA \
    -o '-k $PGSOCKDIR -p $PGPORT -c listen_addresses=127.0.0.1' \
    -l $PGSOCKDIR/server.log -w start" >/dev/null
fi
su postgres -c "$PGBIN/psql -h $PGSOCKDIR -p $PGPORT -tAc \"SELECT 1 FROM pg_database WHERE datname='artex'\"" \
  | grep -q 1 || su postgres -c "$PGBIN/psql -h $PGSOCKDIR -p $PGPORT -c 'CREATE DATABASE artex;'" >/dev/null
log "PostgreSQL 準備完了（DB: artex）"

# 2) フロントエンド静的ビルド（日本語既定）
log "フロントエンドを静的ビルド（日本語既定）"
( cd web && [ -d node_modules ] || npm ci; npm run build:static ) >/dev/null 2>&1
log "静的ビルド完了: $(find web/out -name '*.html' | wc -l) ページ"

# 3) 埋め込み + バックエンドビルド（-tags embedui 必須）
log "日本語 UI を埋め込んでバックエンドをビルド"
rm -rf server/webui/dist && mkdir -p server/webui/dist && cp -r web/out/. server/webui/dist/
mkdir -p "$REPO/.local-runtime"
go build -tags embedui -o "$BIN" ./cmd/artex
log "ビルド完了: $BIN ($(du -h "$BIN" | cut -f1))"

# 4) サーバー起動（既存プロセスは止める / 外部 LLM env は外す）
pkill -f "$BIN -addr" 2>/dev/null || true; sleep 1
log "バックエンド起動 ($HTTP_ADDR)"
# 初回設定（/api/auth/init）に要るトークン。この起動だけの値で、表示も保存もしない。
SETUP_TOKEN="$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')"
env -u ANTHROPIC_BASE_URL -u ANTHROPIC_API_KEY -u OPENAI_API_KEY -u OPENAI_BASE_URL \
  ARTEX_SETUP_TOKEN="$SETUP_TOKEN" \
  ARTEX_PG_DSN="postgres://postgres@127.0.0.1:$PGPORT/artex?sslmode=disable" \
  ARTEX_SKILL_DIR="$REPO/skills" \
  "$BIN" -addr "$HTTP_ADDR" > "$REPO/.local-runtime/artex.log" 2>&1 &
SERVER_PID=$!

# 5) 起動待ち
BASE="http://$HTTP_ADDR"
for i in $(seq 1 30); do
  curl -sf "$BASE/api/auth/status" >/dev/null 2>&1 && break
  kill -0 "$SERVER_PID" 2>/dev/null || { log "サーバーが起動に失敗。ログ:"; tail -20 "$REPO/.local-runtime/artex.log"; exit 1; }
  sleep 1
done

# 6) 初回の管理者パスワード設定（/setup の自動化）
STATUS="$(curl -s "$BASE/api/auth/status")"
if printf '%s' "$STATUS" | grep -q '"initialized":true'; then
  log "管理者は既に設定済み（初期化スキップ）"
else
  log "管理者パスワードを自動設定（/api/auth/init）"
  RESP="$(curl -s -X POST "$BASE/api/auth/init" -H 'Content-Type: application/json' \
    -d "{\"password\":\"$ARTEX_ADMIN_PASSWORD\",\"setup_token\":\"$SETUP_TOKEN\"}")"
  printf '%s' "$RESP" | grep -q '"token"' || { log "初期化に失敗: $RESP"; exit 1; }
  umask 077; printf 'username=ARTEX\npassword=%s\n' "$ARTEX_ADMIN_PASSWORD" > "$CREDFILE"
  log "管理者を作成し、資格情報を $CREDFILE に保存（600・gitignore 済み）"
fi

# 7) ログイン確認
LOGIN="$(curl -s -X POST "$BASE/api/auth/login" -H 'Content-Type: application/json' \
  -d "{\"username\":\"ARTEX\",\"password\":\"$ARTEX_ADMIN_PASSWORD\"}")"
printf '%s' "$LOGIN" | grep -q '"token"' && log "ログイン確認 OK" || log "（ログイン確認はスキップ: パスワード未知の既存セットアップかもしれません）"

echo
log "セットアップ完了 ✅  →  $BASE/  （ユーザー名 ARTEX）"
[ "${GENERATED:-0}" = 1 ] && log "自動生成した管理者パスワード: $ARTEX_ADMIN_PASSWORD"
log "サーバー PID: $SERVER_PID （停止: kill $SERVER_PID / ログ: .local-runtime/artex.log）"
