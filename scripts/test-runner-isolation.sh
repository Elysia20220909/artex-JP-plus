#!/bin/sh
# RFC 0004 の構成のテスト：ランナーのコンテナから、記録プロキシのほかへは出られないこと。
# 攻撃シミュレーションのビルドを起動して確かめる（イメージのビルドに数分かかる）。
set -eu
cd "$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"

ARTEX_OFFENSIVE=1 ./scripts/local-start.sh

compose() { docker compose --env-file .env.local -f docker-compose.local.yml -f docker-compose.runner.yml "$@"; }
in_runner() { compose exec -T runner "$@"; }
in_artex() { compose exec -T artex "$@"; }

fail=0
ok() { printf 'ok    %s\n' "$1"; }
bad() { printf 'FAIL  %s\n' "$1"; fail=1; }
# expect <説明> <成功するはずか: yes|no> <コマンド...>
expect() {
  desc=$1 want=$2
  shift 2
  if "$@" >/dev/null 2>&1; then got=yes; else got=no; fi
  if [ "$got" = "$want" ]; then ok "$desc"; else bad "$desc"; fi
}
status() { "$@" curl --silent --output /dev/null --max-time 10 --write-out '%{http_code}' "${url:?}" ${proxy:+--proxy "$proxy"} || true; }

pg_ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$(compose ps -q postgres)")

# 7. 許可の外への生の TCP 接続。artex からは届くことを先に確かめ、テストが空振りしないようにする。
expect 'artex から外へ TCP で届く（比較の基準）' yes in_artex nc -z -w 5 1.1.1.1 443
expect 'runner から外へ TCP で届かない' no in_runner nc -z -w 3 1.1.1.1 443

# 8. データベース。
expect 'artex から postgres に届く（比較の基準）' yes in_artex nc -z -w 5 "$pg_ip" 5432
expect 'runner から postgres に届かない' no in_runner nc -z -w 3 "$pg_ip" 5432

# 9. 記録プロキシには届き、タスクの認証情報がなければ断られる。API は断られる。
#    （許可した対象へ、タスクの認証情報付きで届くことは、Go のテストで確かめている。）
url=http://example.com/ proxy=http://127.0.0.1:8788
code=$(status in_runner)
# 407 で認証を求める（RFC 0004 の 3d。ブラウザーは、求められてから認証情報を送る）。
if [ "$code" = 407 ]; then ok 'runner から記録プロキシに届き、認証情報なしは 407'; else bad "runner から認証情報なしで記録プロキシ: $code（407 のはず）"; fi
# 名前ではなくアドレスで呼ぶ。名前だと Host の検査が先に断り、このテストが空振りする。
artex_ip=$(in_runner getent hosts artex | awk '{print $1; exit}')
url=http://$artex_ip:8787/api/health proxy=
code=$(status in_runner)
if [ "$code" = 403 ]; then ok 'runner から API は 403'; else bad "runner から API: $code（403 のはず）"; fi

# 3b：SOCKS5 の待ち受け。届くが、タスクの認証情報がなければ、どこにもつながない。
#     （許可した対象へ、タスクの認証情報付きで届くことは、Go のテストで確かめている。）
expect 'runner から SOCKS5 の待ち受けに届く（比較の基準）' yes in_runner nc -z -w 3 127.0.0.1 8789
expect 'runner から認証情報なしの SOCKS5 では外へ届かない' no in_runner curl --silent --max-time 10 --socks5-hostname 127.0.0.1:8789 http://example.com/
expect 'runner に本物の proxychains4 がある' yes in_runner test -x /usr/bin/proxychains4
expect 'runner の proxychains は、タスクの認証情報がなければ理由を示して断る' yes in_runner sh -c 'proxychains nc -z -w 3 1.1.1.1 443 2>&1 | grep -q ARTEX'

# サーバーの側の bash は中継で、コマンドは runner で動く。
mkdir -p data/tasks/relay-check
where=$(in_artex sh -c 'mkdir -p /tmp/relay-check && ln -sf /app/artex /tmp/relay-check/bash && cd /app/data/tasks/relay-check && /tmp/relay-check/bash -c "hostname; pwd"' | tr '\n' ' ')
want="$(in_runner hostname) /app/data/tasks/relay-check "
if [ "$where" = "$want" ]; then ok '中継したコマンドは runner で、同じ作業用フォルダーで動く'; else bad "中継したコマンドの実行場所: '$where'（'$want' のはず）"; fi
rmdir data/tasks/relay-check

# 大きい道具の出力は artex が cmd-output に書く。ランナーはそこを読めるが、リンクを置けない。
expect 'artex は cmd-output に書ける（比較の基準）' yes in_artex sh -c 'touch /app/data/cmd-output/.write-check && rm /app/data/cmd-output/.write-check'
expect 'runner は cmd-output を読める' yes in_runner test -r /app/data/cmd-output -a -x /app/data/cmd-output
expect 'runner は cmd-output にリンクを置けない' no in_runner ln -s /app/data/jwt.key /app/data/cmd-output/planted

# 10. 外の名前を引けるか。止める対象ではないので、結果を記録するだけ（RFC 0004「確かめていないこと」の 2）。
if in_runner getent hosts example.com >/dev/null 2>&1; then
  printf 'note  runner から外の名前を引ける（名前の問い合わせによる持ち出しが残る）\n'
else
  printf 'note  runner から外の名前は引けない\n'
fi

if [ "$fail" -ne 0 ]; then
  compose logs --tail 80 artex runner >&2
  exit 1
fi
