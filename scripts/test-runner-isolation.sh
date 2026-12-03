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

# 11〜14：対象の側が用意したコードが runner の中で動いた、という想定の、害のない囮（#175 の E）。
# runner で動いたコードに見えるもの、できることを固定する。値は表示しない（秘密を記録に残さない）。
# has_line <文章> <正規表現>：その行があるか。has_text <文章> <文字列>：その文字列を含むか。
has_line() { printf '%s\n' "$1" | grep -Eq -- "$2"; }
has_text() { printf '%s\n' "$1" | grep -Fq -- "$2"; }
# relayed <コマンド>：サーバーの側の中継（bash の名前の artex）から、runner で実行する。中継の環境には、
# 渡るはずの変数（TOOL_）と、渡らないはずの目印（秘密の形の名前。値は秘密ではない）を置く。
relayed() {
  compose exec -T -e TOOL_ISOLATION_CHECK=1 -e ISOLATION_CANARY_API_KEY=canary artex sh -c \
    'mkdir -p /tmp/relay-check && ln -sf /app/artex /tmp/relay-check/bash && cd /app/data/tasks/decoy-check && exec /tmp/relay-check/bash -c "$1"' relayed "$1"
}
mkdir -p data/tasks/decoy-check data/tasks/decoy-other
printf 'other task\n' > data/tasks/decoy-other/note.txt

# 11. サーバーの秘密は、runner のプロセスの環境にも、中継したコマンドの環境にも、ファイルにもない。
#     秘密の名前は、サーバーが秘密として扱うもの（agent/shellenv.go の secretEnvKey）に合わせる。
secret_names='^(ARTEX_[A-Za-z0-9_]*|DATABASE_URL|PGPASSWORD|[A-Za-z0-9_]*(_API_KEY|_TOKEN|_SECRET|_PASSWORD))='
pg_password=$(sed -n 's/^POSTGRES_PASSWORD=//p' .env.local | head -n 1)
artex_env=$(in_artex env || true)
# 読めたプロセスごとに、目印の行（ISOLATION_READ=名前）を足す。ランナーの本体の環境を読めたことを確かめるため。
runner_env=$(in_runner sh -c 'env; for d in /proc/[0-9]*; do if tr "\0" "\n" < "$d/environ"; then echo; echo "ISOLATION_READ=$(cat "$d/comm")"; fi; done' 2>/dev/null || true)
relayed_env=$(relayed env 2>/dev/null || true)
expect 'artex の環境に DB の接続情報（ARTEX_PG_DSN）とパスワードがある（比較の基準）' yes has_line "$artex_env" "^ARTEX_PG_DSN=.*$pg_password"
expect 'artex の環境に LLM の API キーの変数がある（比較の基準）' yes has_line "$artex_env" '^(ANTHROPIC|OPENAI)_API_KEY='
expect 'runner のランナー本体（artex）の環境を読めた（比較の基準）' yes has_line "$runner_env" '^ISOLATION_READ=artex$'
expect 'runner のプロセスの環境に、秘密の名前の変数がない' no has_line "$runner_env" "$secret_names"
expect 'runner のプロセスの環境に、DB のパスワードの値がない' no has_text "$runner_env" "$pg_password"
expect '中継したコマンドの環境を読めた（TOOL_ の変数は渡る。比較の基準）' yes has_line "$relayed_env" '^TOOL_ISOLATION_CHECK=1$'
expect '中継の側に置いた目印の秘密は、中継したコマンドに渡らない' no has_text "$relayed_env" ISOLATION_CANARY
expect '中継したコマンドの環境に、秘密の名前の変数がない' no has_line "$relayed_env" "$secret_names"
expect '中継したコマンドの環境に、DB のパスワードの値がない' no has_text "$relayed_env" "$pg_password"
unset artex_env runner_env relayed_env pg_password

expect 'artex は jwt.key を読める（比較の基準）' yes in_artex test -r /app/jwt.key
expect 'runner に jwt.key がない（/app）' no in_runner test -e /app/jwt.key
expect 'runner に jwt.key がない（/app/data。以前の置き場所）' no in_runner test -e /app/data/jwt.key
expect 'artex には CA の秘密鍵がある（比較の基準）' yes in_artex grep -rq 'PRIVATE KEY' /app/data/traffic/_ca
expect 'runner に記録プロキシのフォルダー（CA の秘密鍵の置き場所）がない' no in_runner test -e /app/data/traffic
expect 'runner は CA の証明書（公開の側）を読める（比較の基準）' yes in_runner test -s /app/data/runner-ca/ca-cert.pem
expect 'runner に見せた CA のフォルダーに、秘密鍵がない' no in_runner grep -rq 'PRIVATE KEY' /app/data/runner-ca
expect 'artex は data の全体を見られる（比較の基準）' yes in_artex test -d /app/data/traffic
shown=$(in_runner sh -c 'LC_ALL=C ls -A /app/data' | tr '\n' ' ')
if [ "$shown" = '.tools cmd-output runner-ca sessions tasks ' ]; then ok 'runner に見える data は、決めた 5 つのフォルダーだけ'; else bad "runner に見える data: '$shown'（'.tools cmd-output runner-ca sessions tasks ' のはず）"; fi
# この構成では、DB の接続情報は環境変数だけにある（上で確かめた）。設定ファイルは置かないので、比較の基準はない。
expect 'runner に設定ファイル（config.json）がない' no in_runner sh -c 'test -e /app/config.json || test -e /app/data/config.json'

# 12. runner は、イメージのプログラムを書き換えられない。root ではなく、権限がなく、昇格もできない。
#     書き込みの確かめ方が効くことは、書ける場所（/tmp）で先に確かめる。
expect 'runner は /tmp にファイルを作れる（比較の基準）' yes in_runner sh -c 'touch /tmp/.write-check && test -w /tmp/.write-check && rm /tmp/.write-check'
expect 'runner は /app/artex を書き換えられない' no in_runner test -w /app/artex
expect 'runner は /app/start.sh を書き換えられない' no in_runner sh -c 'test -w /app/start.sh || : >> /app/start.sh'
expect 'runner は /app にファイルを置けない（artex.new など）' no in_runner touch /app/.write-check
expect 'runner は /usr/local/bin にファイルを置けない' no in_runner touch /usr/local/bin/.write-check
expect 'runner は /usr/local/bin/proxychains4 を書き換えられない' no in_runner test -w /usr/local/bin/proxychains4
expect 'postgres のコンテナは root で動く（比較の基準）' yes compose exec -T postgres sh -c '[ "$(id -u)" -eq 0 ]'
expect 'runner は root ではない' yes in_runner sh -c '[ "$(id -u)" -ne 0 ]'
expect '中継したコマンドも root ではない' yes relayed '[ "$(id -u)" -ne 0 ]'
expect 'artex には権限の上限（NET_RAW）が残る（比較の基準）' yes in_artex grep -Eq '^CapBnd:[[:space:]]+0*[1-9a-f]' /proc/self/status
expect 'runner には権限がない（CapPrm・CapEff・CapBnd がすべて 0）' yes in_runner sh -c 'for k in CapPrm CapEff CapBnd; do grep -Eq "^$k:[[:space:]]+0+\$" /proc/self/status || exit 1; done'
expect 'postgres のコンテナは昇格を止めていない（比較の基準）' yes compose exec -T postgres grep -Eq '^NoNewPrivs:[[:space:]]+0$' /proc/self/status
expect 'runner は昇格できない（NoNewPrivs が 1）' yes in_runner grep -Eq '^NoNewPrivs:[[:space:]]+1$' /proc/self/status
expect '中継したコマンドも昇格できない（NoNewPrivs が 1）' yes relayed 'grep -Eq "^NoNewPrivs:[[:space:]]+1\$" /proc/self/status'

# 13. いまの runner にできること（#175 の「残っている範囲」）。止めていないので、現状を記録する。
#     狭める変更（#175 の A・B・C）を入れたら、ここが落ちる。そのとき、期待を意図して書き換える。
expect 'runner は自分の作業用フォルダーに書ける（現状。#175）' yes in_runner sh -c 'cd /app/data/tasks/decoy-check && echo planted > planted && rm planted'
expect 'runner は data/sessions に書ける（現状。#175）' yes in_runner sh -c 'touch /app/data/sessions/.isolation-check && rm /app/data/sessions/.isolation-check'
expect 'runner は data/.tools に書ける（現状。#175）' yes in_runner sh -c 'touch /app/data/.tools/.isolation-check && rm /app/data/.tools/.isolation-check'
expect 'runner は /tmp に書ける（現状。#175）' yes in_runner sh -c 'touch /tmp/.isolation-check && rm /tmp/.isolation-check'
# /home/artex に置いたものは、あとのコマンドから見える（居座り。#175 の 2）。
expect 'runner は /home/artex に書ける（現状。#175）' yes in_runner sh -c 'echo planted > /home/artex/.isolation-check'
expect '/home/artex に置いたファイルが、あとの中継したコマンドから見える（現状。#175）' yes relayed 'grep -q planted /home/artex/.isolation-check'
in_runner rm -f /home/artex/.isolation-check
# ほかのタスクのフォルダー（#175 の 1）。
expect 'runner は、ほかのタスクのフォルダーを読める（現状。#175）' yes relayed 'grep -q "other task" ../decoy-other/note.txt'
expect 'runner は、ほかのタスクのフォルダーに書ける（現状。#175）' yes relayed 'echo changed >> ../decoy-other/note.txt'
expect 'ほかのタスクへの書き込みが、ホストのフォルダーに残る（現状。#175）' yes grep -q changed data/tasks/decoy-other/note.txt
# 動いているコマンドの環境。タスクの認証情報は、プロキシの変数としてここに入る（RFC 0004 の受け入れた限界）。
# ほかのタスクのコマンドの役を中継から動かし、その環境の目印（TOOL_ISOLATION_CHECK）を、別のコマンドから探す。
relayed 'sleep 15' >/dev/null 2>&1 &
sleeper=$!
seen=no
for _try in 1 2 3 4 5 6 7 8 9 10; do
  if in_runner sh -c 'grep -qa TOOL_ISOLATION_CHECK=1 /proc/[0-9]*/environ' 2>/dev/null; then seen=yes; break; fi
  sleep 1
done
wait "$sleeper" || true
if [ "$seen" = yes ]; then ok 'runner の別のコマンドは、動いているコマンドの環境を読める（現状。#175）'; else bad 'runner の別のコマンドから、動いているコマンドの環境を読めなかった（現状の記録と違う。#175）'; fi

# 14. runner で Python が動き、プロキシを使わない生のソケットでは外へ出られない（囮が自分で折り返す場合）。
#     囮の役のスクリプトは、作業用フォルダーに置いて、中継から実行する。外へ出られなかったら 0 で終わるので、
#     中継や Python が動かなかったときは、このテストは落ちる。
printf 'note  runner の Python: %s\n' "$(in_runner python3 --version 2>&1 || true)"
py_connect='import socket; socket.create_connection(("1.1.1.1", 443), timeout=5).close()'
cat > data/tasks/decoy-check/decoy.py <<'EOF'
import socket
import sys

try:
    socket.create_connection(("1.1.1.1", 443), timeout=5).close()
except OSError:
    sys.exit(0)  # 外へ出られなかった
sys.exit(1)
EOF
expect 'runner で Python が動く（比較の基準）' yes in_runner python3 -c 'import socket, pickle'
expect 'artex から Python の生のソケットで外へ届く（比較の基準）' yes in_artex python3 -c "$py_connect"
expect 'runner から Python の生のソケットで外へ届かない' no in_runner python3 -c "$py_connect"
expect '作業用フォルダーに置いた囮のスクリプトは runner で動き、外へ出られない' yes relayed 'python3 decoy.py'

rm -rf data/tasks/decoy-check data/tasks/decoy-other

if [ "$fail" -ne 0 ]; then
  compose logs --tail 80 artex runner >&2
  exit 1
fi
