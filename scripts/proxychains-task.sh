#!/bin/sh
# RFC 0004（3b）：コマンドの TCP 接続を、タスクの SOCKS5 の待ち受け経由にする。
# イメージの中では proxychains / proxychains4 の名前で置く。使い方は本物と同じ：
#   proxychains nmap -sT -Pn -n 192.0.2.10
# タスクの認証情報は、サーバーがコマンドに渡す HTTP_PROXY（http://task-N:秘密@127.0.0.1:8788）
# から取る。接続先は、タスクの許可ルールで判定される。タスクに属さないチャットの HTTP_PROXY は
# http://chat:…@… で、タスクの認証情報ではない（SOCKS5 の待ち受けも断る）。
set -eu

rest=${HTTP_PROXY:-}
rest=${rest#*://}
cred=${rest%@*}
if [ -z "$rest" ] || [ "$cred" = "$rest" ] || [ "${cred#task-}" = "$cred" ]; then
  echo '【ARTEX】proxychains: タスクの認証情報（HTTP_PROXY）がありません。タスクのコマンドからだけ使えます。' >&2
  exit 126
fi

conf=$(mktemp)
trap 'rm -f "$conf"' EXIT
# proxy_dns：名前は SOCKS5 の待ち受けに渡し、サーバーの側で引く（ランナーからは外の名前を引けない）。
printf 'strict_chain\nproxy_dns\ntcp_connect_time_out 8000\ntcp_read_time_out 15000\n[ProxyList]\nsocks5 127.0.0.1 %s %s %s\n' \
  "${ARTEX_SOCKS_PORT:-8789}" "${cred%%:*}" "${cred#*:}" >"$conf"
/usr/bin/proxychains4 -q -f "$conf" "$@"
