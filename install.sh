#!/usr/bin/env bash
# ARTEX インストールスクリプト: ① すべて Docker  ② ローカルコンパイルで実行
set -euo pipefail
cd "$(cd "$(dirname "$0")" && pwd)"

info(){ printf '\033[36m[*]\033[0m %s\n' "$*"; }
ok(){   printf '\033[32m[+]\033[0m %s\n' "$*"; }
warn(){ printf '\033[33m[!]\033[0m %s\n' "$*"; }
die(){  printf '\033[31m[x]\033[0m %s\n' "$*" >&2; exit 1; }
ask(){  local p="$1" d="${2:-}" a; read -rp "$p${d:+ [$d]}: " a; echo "${a:-$d}"; }
rand(){ head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 24; }

# ── docker 環境の検出 / 自動インストール ──────────────────
ensure_docker(){
  if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
    ok "docker と docker compose を確認しました"; return
  fi
  warn "docker / docker compose が見つかりません"
  case "$(uname -s)" in
    Linux)
      if [ "$(ask 'Docker を自動でインストールしますか? (y/n)' y)" = y ]; then
        curl -fsSL https://get.docker.com | sh
        sudo usermod -aG docker "$USER" || true
        ok "Docker のインストールが完了しました（ユーザーグループの変更は、再ログインするまで sudo なしでは適用されません）"
      else
        die "docker を自分でインストールしてから、もう一度実行してください"
      fi ;;
    Darwin) die "macOS では Docker Desktop をインストールしてください: https://www.docker.com/products/docker-desktop/" ;;
    *)      die "docker を自分でインストールしてから、もう一度実行してください" ;;
  esac
}

# ── ① すべて Docker ──────────────────────────────
install_docker(){
  ensure_docker
  if [ ! -f .env ]; then
    cp .env.example .env 2>/dev/null || true
    local pw key
    pw="$(ask 'Postgres のパスワード（Enter でランダム生成）' "$(rand)")"
    key="$(ask 'ANTHROPIC_API_KEY（空欄でもよく、あとから UI で設定できます）' '')"
    sed -i.bak "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=${pw}|" .env
    sed -i.bak "s|^ANTHROPIC_API_KEY=.*|ANTHROPIC_API_KEY=${key}|" .env
    rm -f .env.bak
    ok ".env ファイルを作成しました（POSTGRES_PASSWORD を設定済み）"
  else
    info "既にある .env ファイルをそのまま使います"
  fi
  info "イメージを取得して起動します…"
  docker compose pull || true
  if ! docker compose up -d; then
    warn "上流イメージ autumn27/artex を Docker Hub から取得できず、起動に失敗しました（現在、上流で公開が止まっているため pull が拒否されます）"
    warn "日本語の画面・出力は、このスクリプトを再実行して「2) ローカル実行 (go コンパイル)」を選ぶか、README の「ソースから単一バイナリをコンパイル」の手順でビルドしてください"
    die "Docker Compose（すべて Docker）の経路は、現在、上流イメージを取得できないため使えません"
  fi
  ok "起動が完了しました → http://localhost:8787"
  info "ログの確認: docker compose logs -f artex"
}

# ── ② ローカルコンパイルで実行 ────────────────────────────
install_local(){
  echo "データベースのインストール方法:"
  echo "  1) 既存の PostgreSQL に接続"
  echo "  2) Docker で PostgreSQL を 1 つ起動（docker が必要）"
  case "$(ask '選択' 1)" in
    2)
      ensure_docker
      local pw; pw="$(ask 'Postgres のパスワード（Enter でランダム）' "$(rand)")"
      docker run -d --name artex-pg -p 5432:5432 \
        -e POSTGRES_USER=artex -e POSTGRES_PASSWORD="$pw" -e POSTGRES_DB=artex \
        -v artex-pg:/var/lib/postgresql/data postgres:16-alpine
      DB_HOST=127.0.0.1 DB_PORT=5432 DB_USER=artex DB_PASS="$pw" DB_NAME=artex DB_SSL=disable ;;
    *)
      DB_HOST="$(ask 'データベースのアドレス' 127.0.0.1)"
      DB_PORT="$(ask 'ポート' 5432)"
      DB_USER="$(ask 'アカウント' artex)"
      DB_PASS="$(ask 'パスワード' '')"
      DB_NAME="$(ask 'データベース名' artex)"
      DB_SSL="$(ask 'sslmode (disable/require)' disable)" ;;
  esac

  # config.json を作成
  cat > config.json <<JSON
{
  "database": {
    "host": "${DB_HOST}",
    "port": ${DB_PORT},
    "user": "${DB_USER}",
    "password": "${DB_PASS}",
    "dbname": "${DB_NAME}",
    "sslmode": "${DB_SSL}"
  }
}
JSON
  ok "config.json ファイルを作成しました"

  # go 環境の確認
  command -v go >/dev/null 2>&1 || die "Go が見つかりません。先に Go (>=1.26) をインストールしてください: https://go.dev/dl/"
  ok "Go: $(go version)"

  # フロントエンドを埋め込むには、node で静的成果物を作る
  if command -v npm >/dev/null 2>&1; then
    info "フロントエンドの静的成果物をビルドします…"
    ( cd web && npm ci && npm run build:static )
    rm -rf server/webui/dist && mkdir -p server/webui && cp -r web/out server/webui/dist
    info "フロントエンドを埋め込んだ単一バイナリをコンパイルします…"
    CGO_ENABLED=0 go build -tags embedui -trimpath -o artex ./cmd/artex
  else
    warn "npm が見つかりません: フロントエンドを埋め込まないバックエンドだけをコンパイルします（フロントエンドは npm run dev で別途実行）"
    CGO_ENABLED=0 go build -o artex ./cmd/artex
  fi
  ok "コンパイルが完了しました → ./artex"

  info "起動します…（Ctrl-C で終了）"
  ./artex
}

echo "=============================="
echo "  ARTEX インストール"
echo "  1) すべて Docker でインストール"
echo "  2) ローカル実行 (go コンパイル)"
echo "=============================="
case "$(ask '選択' 1)" in
  1) install_docker ;;
  2) install_local ;;
  *) die "無効な選択です" ;;
esac
