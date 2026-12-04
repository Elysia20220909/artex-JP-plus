#!/usr/bin/env bash
# ARTEX 更新スクリプト: ① Docker 更新（新しいイメージを取得して再構成）  ② ローカルコンパイル更新（バイナリを再ビルド）
# install.sh と対です。install は初回インストール、update は新しい版へのアップグレードを担当します。
# DB マイグレーションを別に実行する必要はありません。artex は起動のたびに schema.sql を冪等に再適用するので
# （ADD COLUMN/CREATE INDEX IF NOT EXISTS を含む）、「再起動がそのままマイグレーション」です。
# データ（pgdata ボリューム、./data、jwt.key の artex-keys ボリューム、./skills）は影響を受けません。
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

# ── jwt.key を、鍵のボリュームへ引き継ぐ（RFC 0006） ───────────────────────────────
# jwt.key は、保存した API キーなどの暗号化に使う。以前の構成では、鍵はコンテナの中（/app/jwt.key）だけに
# あり、コンテナを作り直すと消えた。作り直す前に、動いているコンテナから鍵のボリューム（artex-keys）へ写す。
# 鍵はホストのディスクに置かず、パイプで渡す。写せなかったときは、作り直す前に止まる。
carry_jwt_key(){
  # 動いているコンテナがなければ、引き継ぐ鍵もない（初回、または止めてある）。
  [ -n "$(docker compose ps -q --status running artex 2>/dev/null)" ] || { warn "動いている artex のコンテナがないため、jwt.key の引き継ぎをスキップします"; return 0; }
  # すでに鍵のボリュームを使っているなら、何もしない。
  if docker compose exec -T artex test -s /app/keys/jwt.key 2>/dev/null; then return 0; fi
  if ! docker compose exec -T artex test -s /app/jwt.key 2>/dev/null; then
    warn "コンテナの中に jwt.key がないため、引き継ぎをスキップします"
    return 0
  fi
  info "jwt.key を、鍵のボリューム（artex-keys）へ引き継ぎます…"
  # ボリュームにすでに鍵があるとき（前回、写したあとで作り直しに失敗したなど）は、上書きしない。
  # 同じ鍵なら引き継ぎ済みとして進み、違う鍵なら止まる。
  local put='umask 077; if [ -e /app/keys/jwt.key ]; then cmp -s - /app/keys/jwt.key; else cat > /app/keys/jwt.key.tmp && [ -s /app/keys/jwt.key.tmp ] && mv /app/keys/jwt.key.tmp /app/keys/jwt.key; fi'
  if ! docker compose exec -T artex cat /app/jwt.key | docker compose run --rm --no-deps -T --entrypoint sh artex -c "$put"; then
    die "jwt.key を鍵のボリュームへ引き継げませんでした。コンテナは作り直していません。docs/rfcs/0006-secrets-at-rest.md の「コンテナで動かすとき」を見て、手で引き継いでから、もう一度実行してください"
  fi
  ok "jwt.key を引き継ぎました"
}

# ── ① Docker 更新 ───────────────────────────────
update_docker(){
  command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1 \
    || die "docker / docker compose が見つかりません。先に ./install.sh でインストール・デプロイしてください"
  [ -f .env ] || die ".env が見つかりません。先に ./install.sh で初回デプロイを完了してください"
  # 上流のイメージは第三者が配るもので、DB の接続情報と LLM の API キーを受け取る。
  # 既定では取得しない。運用者が名前をダイジェスト付きで指定したときだけ使う（.env でもよい）。
  if [ -z "${ARTEX_IMAGE:-}" ] && ! grep -qs '^ARTEX_IMAGE=.' .env; then
    die "上流の Docker イメージは既定では取得しません。日本語版は ./scripts/local-start.sh で起動してください。上流のイメージを使う場合は、ARTEX_IMAGE に名前とダイジェスト（name@sha256:…）を指定してください"
  fi

  # artex だけを更新する。postgres は 16-alpine 固定なので追従しない（取得しても帯域の無駄で、
  # メジャー版が変わると互換性のリスクもある）。artex は depends_on postgres を宣言しているので、
  # サービス名を付けて up すると、pg が止まっていれば自動で起動し、既に動いていれば再構成しない。
  info "新しいイメージを取得します（artex のみ）…"
  if ! docker compose pull artex; then
    die "指定したイメージを取得できません。日本語版は「2) ローカル更新（go で再コンパイル）」でビルドしてください"
  fi
  carry_jwt_key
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

# 読み込まれた（source）ときは、ここで戻る。試験は関数だけを使う（scripts/tests/test_update_sh.py）。
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0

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
