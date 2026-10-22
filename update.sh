#!/usr/bin/env bash
# ARTEX 更新スクリプト: ① Docker 更新（新しいイメージを取得して再構成）  ② ローカルコンパイル更新（バイナリを再ビルド）
# install.sh と対です。install は初回インストール、update は新しい版へのアップグレードを担当します。
# DB マイグレーションを別に実行する必要はありません。artex は起動のたびに schema.sql を冪等に再適用するので
# （ADD COLUMN/CREATE INDEX IF NOT EXISTS を含む）、「再起動がそのままマイグレーション」です。
# データ（pgdata ボリューム、./data、./skills）は影響を受けません。
set -euo pipefail
cd "$(cd "$(dirname "$0")" && pwd)"

info(){ printf '\033[36m[*]\033[0m %s\n' "$*"; }
ok(){   printf '\033[32m[+]\033[0m %s\n' "$*"; }
warn(){ printf '\033[33m[!]\033[0m %s\n' "$*"; }
die(){  printf '\033[31m[x]\033[0m %s\n' "$*" >&2; exit 1; }
ask(){  local p="$1" d="${2:-}" a; read -rp "$p${d:+ [$d]}: " a; echo "${a:-$d}"; }

# ── 任意: リポジトリを最新コードへ同期する（compose・スクリプト・ローカルコンパイルのソースがこれで更新される） ───────
sync_repo(){
  [ -d .git ] && command -v git >/dev/null 2>&1 || { warn "git 作業コピーではないため git pull をスキップします"; return; }
  [ "$(ask '最新コードを取得しますか (git pull --ff-only)? (y/n)' y)" = y ] || return
  if ! git pull --ff-only; then
    warn "git pull を早送りで進められませんでした（ローカル変更があるか、ブランチが分岐しています）。自分で解決してから再試行してください。今回は現在のコードをそのまま使います"
  fi
}

# ── ① Docker 更新 ───────────────────────────────
update_docker(){
  command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1 \
    || die "docker / docker compose が見つかりません。先に ./install.sh でインストール・デプロイしてください"
  [ -f .env ] || die ".env が見つかりません。先に ./install.sh で初回デプロイを完了してください"

  # 任意: 指定したバージョン tag へ上げる（空なら .env の ARTEX_TAG、既定は latest）
  local tag; tag="$(ask '対象イメージの tag（Enter で .env / latest を使用）' '')"
  if [ -n "$tag" ]; then
    if grep -q '^ARTEX_TAG=' .env; then
      sed -i.bak "s|^ARTEX_TAG=.*|ARTEX_TAG=${tag}|" .env && rm -f .env.bak
    else
      printf '\nARTEX_TAG=%s\n' "$tag" >> .env
    fi
    ok "ARTEX_TAG を ${tag} に設定しました"
  fi

  # artex だけを更新する。postgres は 16-alpine 固定なので追従しない（取得しても帯域の無駄で、
  # メジャー版が変わると互換性のリスクもある）。artex は depends_on postgres を宣言しているので、
  # サービス名を付けて up すると、pg が止まっていれば自動で起動し、既に動いていれば再構成しない。
  info "新しいイメージを取得します（artex のみ）…"
  if ! docker compose pull artex; then
    warn "上流イメージ autumn27/artex を Docker Hub から取得できません（現在、上流で公開が止まっているため pull が拒否されます）"
    die "Docker イメージの更新経路は現在使えません。日本語版は「2) ローカル更新（go で再コンパイル）」でビルドしてください"
  fi
  info "再構成して起動します（artex は再起動時に schema を自動でマイグレーションします）…"
  docker compose up -d artex
  ok "更新完了 → http://localhost:8787"
  info "ログ: docker compose logs -f artex"
  info "古いイメージの整理（任意）: docker image prune -f"
}

# ── ② ローカルコンパイル更新 ──────────────────────────────
update_local(){
  command -v go >/dev/null 2>&1 || die "Go が見つかりません（>=1.26）: https://go.dev/dl/"
  [ -f config.json ] || warn "config.json が見つかりません。初回デプロイなら ./install.sh を使ってください"
  ok "Go: $(go version)"

  if command -v npm >/dev/null 2>&1; then
    info "フロントエンドの静的成果物を再ビルドします…"
    ( cd web && npm ci && npm run build:static )
    rm -rf server/webui/dist && cp -r web/out server/webui/dist
    info "フロントエンドを埋め込んだ単一バイナリを再コンパイルします…"
    CGO_ENABLED=0 go build -tags embedui -trimpath -o artex ./cmd/artex
  else
    warn "npm が見つかりません。フロントエンドを埋め込まないバックエンドだけをコンパイルします（フロントエンドは npm run dev で別途実行してください）"
    CGO_ENABLED=0 go build -o artex ./cmd/artex
  fi
  ok "コンパイル完了 → ./artex"
  warn "変更を適用するには、実行中の artex プロセスを再起動してください（再起動時に schema を自動でマイグレーションします）"
}

echo "=============================="
echo "  ARTEX 更新"
echo "  1) Docker 更新（新しいイメージを取得して再構成）"
echo "  2) ローカル更新（go で再コンパイル）"
echo "=============================="
case "$(ask '選択' 1)" in
  1) sync_repo; update_docker ;;
  2) sync_repo; update_local ;;
  *) die "無効な選択です" ;;
esac
