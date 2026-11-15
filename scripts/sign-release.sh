#!/bin/sh
# 下書きのリリースに署名して公開する。release.yml がタグから作った下書きに対して、
# 管理者の手元で実行する（秘密鍵は GitHub に置かない）。
#
# 使い方: scripts/sign-release.sh v1.2.3
#   ARTEX_RELEASE_KEY  秘密鍵（既定: ~/.config/artex-release/release.pem）
#
# 必要なもの: gh（ログイン済み）、openssl 3 以降。
set -eu

tag=${1:?使い方: scripts/sign-release.sh vMAJOR.MINOR.PATCH}
repo=Elysia20220909/artex-JP-plus
key=${ARTEX_RELEASE_KEY:-$HOME/.config/artex-release/release.pem}
[ -r "$key" ] || { echo "秘密鍵を読めません: $key" >&2; exit 1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

gh release download "$tag" --repo "$repo" --pattern SHA256SUMS --dir "$tmp"
echo "署名する SHA256SUMS:"
cat "$tmp/SHA256SUMS"

openssl pkeyutl -sign -rawin -inkey "$key" -in "$tmp/SHA256SUMS" -out "$tmp/sig.bin"
# 上げる前に、自分の署名を自分の公開鍵で確かめる。
openssl pkey -in "$key" -pubout -out "$tmp/pub.pem"
openssl pkeyutl -verify -rawin -pubin -inkey "$tmp/pub.pem" -in "$tmp/SHA256SUMS" -sigfile "$tmp/sig.bin" >/dev/null
openssl base64 -A -in "$tmp/sig.bin" > "$tmp/SHA256SUMS.sig"

gh release upload "$tag" "$tmp/SHA256SUMS.sig" --repo "$repo"
# ここで初めて /releases/latest に出て、利用者の更新確認に届く。
gh release edit "$tag" --repo "$repo" --draft=false
echo "公開しました: $tag"
