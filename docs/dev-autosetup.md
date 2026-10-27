# Docker を使わない開発セットアップ

`bash scripts/dev-autosetup.sh` は Linux / WSL の通常ユーザー向けです。
Python 3.10 以降、PostgreSQL 16 以降のサーバー・クライアント一式、npm、および
`go.mod` が要求する Go が必要です。依存ツールのインストールや sudo は行いません。
標準の Docker 経路は引き続き `./scripts/local-start.sh` です。

```sh
bash scripts/dev-autosetup.sh
# PostgreSQL の自動検出に失敗する場合:
PGBIN=/usr/lib/postgresql/16/bin bash scripts/dev-autosetup.sh
```

初回は npm ci、静的UIビルド、埋め込みバックエンドビルド、DB作成、管理者設定、ログイン確認を行います。
同じ専用バックエンドが起動済みの場合は停止・再ビルドしません。ソース変更後の再ビルドは、
保存された `server.json` の PID・開始時刻・実行ファイル・引数を確認してそのプロセスを停止してから再実行してください。
同じ名前の別プロセスを検索して停止する処理はありません。

## 保存先と認証

- 保存先は `.local-runtime/dev-autosetup/` に固定しています。ディレクトリは700、資格情報は600で新規作成します。
  既存の所有者・権限を再帰的に変更しません。危険な権限、シンボリックリンク、秘密ファイルのハードリンクは拒否します。
- PostgreSQL はループバックのみで待ち受け、TCPと専用Unixソケットの両方でSCRAM認証を要求します。
  管理用・アプリ用の両ロールについて、パスワードなし・誤ったパスワードを拒否し、正しいパスワードで
  接続できることを確認します。成功側の検査にはlibpq 16以降の `PGREQUIREAUTH=scram-sha-256` を使います。
  検査用パスワードは700の一時ディレクトリ内の600ファイルに置き、引数や環境変数には含めません。
- DB管理用とアプリ用に別のランダムパスワードを生成します。アプリはDB所有者の `artex` ロールを使い、
  PostgreSQLのスーパーユーザー権限・ロール作成権限・DB作成権限は与えません。
  再実行時も過剰権限・他ロールへの所属・DB所有者の不一致を拒否します。既存ロールの権限は自動変更しません。
- 管理者の初回設定には専用の `ARTEX_BOOTSTRAP_TOKEN` と `X-Artex-Bootstrap-Token` ヘッダーを使います。
  同じホストの別OSユーザーによる初期化の横取りを防ぐためです。トークン未設定時は既存の対話型セットアップを維持します。
- `ARTEX_ADMIN_PASSWORD` が未指定なら初回だけ生成します。`admin-credentials.json` に保存してから初期化するため、
  HTTP通信が中断しても同じ資格情報で再試行できます。パスワード・JWT・HTTP応答本文を標準出力へ表示しません。
  指定するパスワードは空でない72バイト以内です。シェルの履歴に平文を残さない方法で渡してください。
- 再実行時は保存済み資格情報を使います。既に設定済みで資格情報がない場合は初期化せず、ログイン未検証と明示します。
  保存済みパスワードが無効な場合は失敗として終了し、自動で上書きしません。
- バックエンドのJWT・データ・ログ・設定もこの専用ディレクトリ内に置き、Docker用の
  `.local-runtime/jwt.key`、`.env.local`、`data/` と分離します。記録プロキシは自動セットアップでは無効です。
  バックエンドが直接読む `jwt.key`、旧配置の `data/jwt.key`、実行データのディレクトリも起動前に検査します。
  不正なキー、リンク、不適切な権限は自動修復・キー再生成せず拒否します。
- 同じOSユーザーの別プロセス、管理者/root、および実行するリポジトリのコードは信頼境界内です。
  同一アカウントを信頼できない利用者と共有する環境には使わないでください。

`PGPORT`（既定55432）と `HTTP_ADDR`（既定127.0.0.1:8787）は初回に選べます。
保存済み設定と異なる値や、ループバック以外のHTTPアドレスは拒否します。
外部 `PGDATA` 指定は既存ディレクトリを保護するため廃止しました。
専用データディレクトリ以外を採用・上書きしません。

## 既存環境と中断からの復旧

旧版の `/tmp/pgtest/data` や外部指定のPGDATAを自動で移行・削除・再設定しません。
旧版が起動した trust 認証のDBやバックエンドも自動停止しません。
既存データが必要なら、元の所有者でバックアップと復元確認を行い、旧プロセスの識別と停止、
新しい専用DBへの復元、認証とログイン確認を別途実施してください。
新環境を作成するだけでは旧DBの trust 認証は是正されません。
旧版が出力したパスワードが共有ログ等に残っている場合は、移行後に管理者パスワードを変更してください。

- ビルド・起動・HTTP通信が失敗したら、今回起動したプロセスだけを停止します。既存プロセスは停止しません。
  DBデータ・設定・資格情報は保持します。ログ本文は自動表示しません。
- DB初期化が途中の場合は自動で再初期化しません。`postgres.log` とデータを確認し、
  バックアップ後に修復または専用保存先を退避して新規作成してください。
- DB資格情報や設定が欠損・変更している場合は自動でパスワードを回転しません。
  バックアップから復元するか、状態を確認して対処してください。
- `/proc` の権限不足や解析失敗でプロセスを識別できない場合は、PID記録を保持して中断します。
  プロセスが消滅した場合・ゾンビの場合のみ、終了済みとして扱います。
- PostgreSQLはセットアップ成功後も起動したままです。停止するときはアプリ停止後、
  使用した `PGBIN` の `pg_ctl -D "$PWD/.local-runtime/dev-autosetup/postgres" -m fast -w stop` を使います。
  別のデータディレクトリは指定しないでください。

`.gitignore` は既に追跡中のファイルには適用されません。
機密ファイルが追跡中なら内容を表示せずに確認し、必要な鍵の失効・ローテーションと、
追跡解除・履歴への対処を別途判断してください。本修正では履歴や既存データを変更しません。

## 回帰テスト

```sh
python3 -m unittest discover -s scripts/tests -p 'test_dev_autosetup*.py' -v
go test ./server -run 'Test(BootstrapTokenOptIn|AuthInitRejectsMissingBootstrapTokenBeforeDatabaseAccess)$' -count=1
bash -n scripts/dev-autosetup.sh
sh -n scripts/local-start.sh scripts/local-test.sh start.sh
```

Pythonテストは実際の一時ディレクトリ・HTTPサーバー・ローカルソケット・Gitを使い、
DB・ビルドコマンド・Docker CLIを模擬します。prepareのファイル検証テストでは通常ユーザー要求の
ガードのみ模擬し、root拒否は別テストで検証します。Linux `/proc` の識別処理は固定のfixtureで検証します。
Docker互換テストは元の `local-start.sh` を2回実行し、資格情報の保持とComposeへの引数を確認します。
実際のPostgreSQL認証・Go実行・Dockerデーモン起動の代用にはなりません。

実PostgreSQL用の追加テストは、既存DBを使わず一時ディレクトリに専用クラスタを作ります。
通常ユーザー・Linux/WSL・PostgreSQLサーバー/クライアント16以降で、明示的に実行してください。

```sh
ARTEX_RUN_POSTGRES_TESTS=1 PGBIN=/usr/lib/postgresql/16/bin \
  python3 -m unittest discover -s scripts/tests -p test_dev_autosetup_postgres.py -v
```

## 2026-10-26 独立レビューの追加修正

- DB両ロール・両接続経路の認証、既存ロールの過剰権限とDB所有者、バックエンドのJWT/実行データ、
  識別できないプロセスの扱いを強化しました。DockerのCompose・起動スクリプト・Go認証処理は変更していません。
- Pythonは36件成功、実PostgreSQLテスト3件は明示的スキップです。元の27件に加え、独立回帰9件を実行しました。
- 実PostgreSQL・Go・Docker・通常Linux/WSLでのプロセス管理と全体起動は依然未検証です。
- HBAビューはファイル上の設定であり、ロード済み設定の証明にはなりません。
  参照: [pg_hba_file_rules](https://www.postgresql.org/docs/16/view-pg-hba-file-rules.html)、
  [require_auth](https://www.postgresql.org/docs/16/libpq-connect.html#LIBPQ-CONNECT-REQUIRE-AUTH)。

## 2026-10-24 修正時の検証記録

- ベース: PR #9 のマージコミット `8a6a1b0c9216a62dd25694e15537d19aa848e1d3`。
  修正ブランチは `b327387e4a0cbd686b611ee25ed8529643774ef9` を親とし、その間の
  README・ホワイトハット方針の追加も保持します（修正対象との重複なし）。
- 実施: Python回帰テスト27件、Python構文チェック、シェル構文チェック、差分の空白チェック。
  Python回帰には模擬CLIによるDocker起動経路2回実行、実HTTP通信、Git除外確認を含みます。
- GitHubのベースツリーでは `jwt.key`、`.local-runtime/`、`data/`、`.env.local`、`config.json`、
  `server/webui/dist/` 配下に追跡済みファイルはありませんでした。履歴全体の秘密情報スキャンは未実施です。
- 未実施: 新規Goテスト2件、アプリ全体のビルド・起動・実ログイン、実PostgreSQLのTCP/ソケット認証、
  実Docker Composeビルド・起動、通常Linux/WSLでのプロセス識別と中断からの統合復旧。
  検証環境にGo・PostgreSQL・Dockerがなく、通常ユーザーへの切替と実 `/proc/<pid>/exe` の読取もできません。
- Docker関連の既存スクリプト・Composeファイル・Dockerfile・start.shは変更していません。
  Goの初期化トークンは任意指定のため、未指定時の従来フローを維持する設計です。

参照: [initdb](https://www.postgresql.org/docs/16/app-initdb.html)、
[trust認証](https://www.postgresql.org/docs/16/auth-trust.html)、
[pg_hba.conf](https://www.postgresql.org/docs/16/auth-pg-hba-conf.html)。
