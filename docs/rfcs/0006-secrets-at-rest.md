# RFC 0006：保存している秘密を暗号化する

- 状態：提案（2026-12-03）。第 1 段階（鍵の分離、LLM の API キー、ログ接続の認証情報の鍵の移行、鍵の置き場所）を実装しました
- 作成：2026-12-03
- 追跡：[#184](https://github.com/Elysia20220909/artex-JP-plus/pull/184)（第 1 段階の実装）
- 対象：データベースに保存する秘密（LLM の API キー、ログ接続の認証情報）と、それを暗号化する鍵
- 関連：[RFC 0004](0004-command-runner.md)（サーバーの秘密を、コマンドを実行する場所へ渡さない）

## 概要

データベースに保存する秘密を、保存する前に暗号化します。第 1 段階で入れるのは、次の 3 つです。

1. **鍵の分離。** マスターキー（`jwt.key`）から、用途ごとに別の鍵を導きます（HKDF-SHA256）。暗号化は、新しいパッケージ `secretbox` だけが行います。
2. **LLM の API キー。** `llm_profiles.api_key` は、これまで平文でした。AES-256-GCM で暗号化し、行に結び付けて保存します。以前の版が保存した平文は、起動のときに暗号化します。
3. **ログ接続の認証情報。** これまでも暗号化していましたが、鍵をマスターキーの SHA-256 から直接作っていました。新しく保存する値は、`secretbox` の鍵と形式に変えます。以前の値は、そのまま読めます。

残りの平文の秘密（検索の API キー、通知の設定、MCP の環境変数など）は、「残る限界」の順で、あとの段階に回します。

## 今の仕組み

実装前（`58231c9`）のコードを読んで確かめた内容です。

### 鍵

- マスターキーは `jwt.key` の 1 つだけです。実行ファイルの隣に、権限 0600 で置きます（`server/auth.go` の `loadOrCreateJWTKey`）。英数字 62 種の 32 文字で、初回の起動で作ります。
- `data` フォルダーには置きません。`data` は画面のファイル管理から見え、一部はコマンドを実行する場所（ランナー）にも見えるためです。以前は `data/jwt.key` にあり、起動時に実行ファイルの隣へ移します。
- **読めないとき、短いときも、黙って作り直していました。** ファイルがないときと同じ扱いで、新しい鍵で上書きしていました。
- **`docker-compose.yml` の構成では、鍵が残りませんでした。** 鍵は `/app/jwt.key` にあり、マウントしているのは `/app/data` と `/app/skills` だけです。コンテナを作り直す（`update.sh` の Docker 更新、`docker compose up` でのイメージの入れ替え）たびに、鍵が新しくなります。これまでは、ログインが切れ、ログ接続の認証情報が読めなくなるだけでした。API キーを暗号化すると、保存した API キーがすべて開けなくなります。`docker-compose.local.yml`（標準の入口）は、`.local-runtime/jwt.key` を読み取り専用でマウントしているので、残ります。
- この鍵は、ログインのトークン（HS256）の署名と、パスワードの指紋に、そのまま使っています。
- ログ接続の認証情報の鍵は、`SHA-256("artex-security-sources/v1\0" || jwt.key)` でした（`server/security_sources.go`）。用途ごとの鍵を導く共通の仕組みは、ありませんでした。

### 保存している秘密の棚卸し

| 秘密 | 保存先 | 書く場所 | 読む場所 | 保存の形（実装前） | 画面・API への返し方 |
|---|---|---|---|---|---|
| LLM の API キー | `llm_profiles.api_key`（TEXT） | `db/config.go` の `SaveProfile` | `db/config.go` の `ActiveProfile`・`ProfileByID`・`PoolProfiles` | **平文** | 返さない。末尾 4 文字（`api_key_hint`）だけ |
| ログ接続（Splunk）の認証情報 | `security_sources.secret_cipher`（BYTEA） | `server/security_sources.go` の `encryptSourceCredentials` | 同じファイルの `securitySourceCredentials` | AES-256-GCM（鍵は `jwt.key` の SHA-256） | 返さない。`credential_set` の真偽だけ |
| Brave・Tavily の検索の API キー | `settings` の `brave_search_api_key`・`tavily_search_api_key` | `server/manager.go` の `SetWebSearch` | `server/manager.go` の `NewManager`（起動時） | **平文** | 返さない。`brave_key_set`・`tavily_key_set` の真偽だけ |
| 検索用プロキシ・全体のプロキシの URL（パスワードを含み得る） | `settings` の `web_search_proxy`・`global_proxy` | `server/manager.go` の `SetWebSearch`・全体のプロキシの保存 | `server/manager.go` の `NewManager` | **平文** | **全文を返す**（`server/server.go` の `settingsPayload`） |
| LLM のプロキシの URL（パスワードを含み得る） | `llm_profiles.proxy` | `SaveProfile` | プロファイルを読む 4 つの関数 | **平文** | **全文を返す** |
| 通知チャネルの設定（Webhook の URL、署名の秘密、ボットのトークン、SMTP のパスワード） | `notification_channels.config`（JSONB） | `db/notification.go` の `SaveNotificationChannel` | `db/notification.go` の読み出しと `FanOutPendingEvents` | **平文** | 秘密の項目は伏せ字（`notify/mask.go` の `MaskConfig`。末尾 6 文字まで） |
| MCP サーバーの環境変数・HTTP ヘッダー（`X-API-Key` など）、URL、引数 | `mcp_servers.env`（JSONB）・`url`・`args` | `db/config.go` の `SaveMCP` | `db/config.go` の `ListMCP` | **平文** | **全文を返す**（`server/server_mgmt.go` の `pgListMCP`） |
| HTTP 型のカスタムツールのヘッダー、プロキシ。スクリプト型の本文 | `tools.exec`（JSONB） | `db/tools.go` の `CreateCustomTool`・`UpdateCustomTool` | `db/tools.go` の `ListTools`・`GetTool` | **平文** | **全文を返す** |
| ログインのパスワード | `settings` の `auth.password_hash` | `server/auth.go` | `server/auth.go` | bcrypt のハッシュ（別の PR で Argon2id へ） | 返さない |

秘密ではないもの、またはこの RFC の対象の外のものは、次のとおりです。

- `target_ownership.token`：所有の確認のために、対象の側に公開して置く値です。
- 環境変数の LLM のキー（`ANTHROPIC_API_KEY`、`OPENAI_API_KEY`。`agent/provider.go`）：データベースに入りません。
- API のトークンを発行する機能は、ありません（`/api/tokens/*` は、LLM のトークン使用量の集計です）。
- 記録した通信（トラフィックの記録、LLM の記録）には、対象の認証情報が含まれ得ます。設定の秘密とは扱いが違うので、この RFC では扱いません。
- ファイルに置く秘密（`jwt.key`、記録プロキシの CA の秘密鍵、設定ファイルの DB のパスワード）は、ファイルの権限で守っています。

## 目的と範囲

守りたいのは、**データベースだけが漏れた場合**です。バックアップの持ち出し、読み取り権限だけの侵害、SQL の読み出しの不具合がこれに当たります。このとき、`jwt.key` が一緒に漏れていなければ、LLM の API キーとログ接続の認証情報は読めません。

第 1 段階の範囲は、次のとおりです。

- 用途ごとの鍵を導き、暗号化と復号を行うパッケージ `secretbox`。
- `llm_profiles.api_key` の暗号化（書く・読む・以前の平文の移行）。
- 復号できない API キーを「入力し直す」状態として画面と API に出すこと。
- ログ接続の認証情報を、`secretbox` の鍵と形式で保存すること（以前の形式は読める）。

## やらないこと

- **`jwt.key` を奪われた場合は守りません。** サーバーのホストに入られ、`jwt.key` とデータベースの両方を読まれると、秘密は復号できます。サーバーは、秘密を使うために復号できなければならないからです。
- **動いているサーバーのメモリは守りません。** 復号した API キーは、これまでどおりメモリにあります。
- **ログインのトークンの署名鍵は変えません。** マスターキーをそのまま使い続けます。署名の鍵を導いた鍵に変えると、全員のログインが切れます。暗号化とは別の判断なので、この段階では触りません（「残る限界」）。
- **鍵の交換（ローテーション）の仕組みは入れません。** `jwt.key` を替えると、保存した秘密は読めなくなり、入力し直すことになります。
- **棚卸しの残りの秘密は、この段階では暗号化しません。**
- **API が返す範囲は広げません。** キーの末尾 4 文字のヒントは、これまでと同じです。

## 設計

### 鍵の階層

```
jwt.key（マスターキー、32 バイト以上）
 ├─ そのまま：ログインのトークンの署名（HS256）、パスワードの指紋（変更なし）
 ├─ HKDF-SHA256(info = "artex/secretbox/v1/llm-profile-api-key")        → LLM の API キーの鍵
 └─ HKDF-SHA256(info = "artex/secretbox/v1/security-source-credentials") → ログ接続の認証情報の鍵
```

- 導出は、Go の標準ライブラリの `crypto/hkdf` です（`hkdf.Key`、SHA-256、salt なし、出力 32 バイト）。依存は増やしません。
- 用途（info）が違えば、鍵は無関係になります。ある用途の値を、別の用途の鍵で開くことはできません。
- マスターキーが 32 バイトより短いときは、鍵を作りません（`secretbox.ErrNoKey`）。`loadOrCreateJWTKey` は、32 文字以上のキーだけを返します（短いファイルでは、起動を止めます）。
- マスターキーは英数字 62 種の 32 文字なので、エントロピーは約 190 ビットです（計算値：32 × log2(62)）。HKDF は、一様でない入力から鍵を作るための関数です。

### 保存する形式

```
"enc:v1:" + base64url（パディングなし）( nonce[12] || 暗号文 || タグ[16] )
```

- 暗号は AES-256-GCM です。nonce は、値ごとに `crypto/rand` から 12 バイト取ります。
- 接頭辞 `enc:v1:` は、形式の版です。導出、暗号、並びのどれかを変えるときは、接頭辞を変えます。以前の接頭辞は読めるままにします。
- 文字列なので、TEXT の列にそのまま入ります。BYTEA の列（`security_sources.secret_cipher`）には、この文字列のバイト列を入れます。
- 1 つの値に対する表記は 1 つだけです。base64 は厳密に読み（`Strict`。末尾の余りのビットが違う表記を断ります）、改行（CR・LF）を含む値は断ります（Go の base64 は、厳密に読むときも改行を読み飛ばすためです）。
- **結び付ける文脈（追加の認証データ）。** 保存はしませんが、開くときに同じ値が要ります。
  - LLM の API キー：`llm_profiles.api_key/<行の ID>`。ある行の値を、別の行や別の列に写しても開けません。
  - ログ接続の認証情報：`security_sources.secret_cipher`。列までです（「残る限界」）。
- エラーは、平文、保存した値、鍵を含みません。鍵が違う、文脈が違う、値が壊れている、の 3 つは区別しません（`secretbox.ErrOpen`）。

### LLM の API キー

- **書く（`SaveProfile`）。** 新規のときは、キーなしで行を入れ、返った ID に結び付けて暗号化し、同じトランザクションの中でキーを書きます。更新のときは、その行の ID で暗号化します。キーを空にした更新は、これまでどおり保存済みのキーを残します。
- **ヒント。** これまでどおり、平文のキーの末尾 4 文字から作ります。移行は、ヒントの列に触れません。
- **読む（`ActiveProfile`・`ProfileByID`・`PoolProfiles`）。** `enc:v1:` で始まれば復号します。始まらなければ、以前の平文としてそのまま使います。
- **復号できないとき。** キーを空にして、`APIKeyUnreadable` を立てます。呼び出し側は、空のキーをこれまでも「未設定」として扱うので、暗号文がキーとしてプロバイダーに送られることはありません。LLM の順送り（`PoolProfiles`）には入れません。
- **`enc:v1:` で始まるキーは保存を断ります（`ErrProfileKeySealed`）。** 保存すると、次に読むときに暗号文と見なされ、開けなくなるためです。
- **一覧（`ListProfiles`）。** キーは、これまでどおり読みません。暗号化された行について復号を試し、開けない行に印を付けます。

### 以前の平文の移行

起動のとき、`cmd/artex/main.go` が `Server.EncryptStoredSecrets` を 1 回呼びます。

- 平文の行を 1 行ずつ、暗号化し、開けることを確かめてから、`UPDATE ... WHERE id=$2 AND api_key=<読んだ平文>` で書き換えます。
- 1 行の書き換えは 1 つの文です。途中で止まっても、行は「以前の平文」か「開けることを確かめた暗号文」のどちらかです。キーは失われません。
- 何度動いても、結果は同じです。暗号化された行には触りません。
- 書き換えの条件に、読んだ平文を入れています。移行の途中で人が保存したキーは、上書きしません。
- **起動時にしたのは、平文を残さないためです。** 「次に保存したとき」に暗号化する方式だと、保存し直さない行が平文のまま残り続けます。
- **`New` の中で動かさないのは、テストのためです。** テストは、一時的な鍵でサーバーを作ります。`New` が移行すると、同じデータベースにある平文の行が、捨てられる鍵で暗号化されてしまいます。

### ログ接続の認証情報

- **新しく保存する値**は、`secretbox` の形式です（用途 `security-source-credentials`）。
- **以前の値**（接頭辞なし。`jwt.key` の SHA-256 を鍵にした AES-256-GCM）は、そのまま読めます。次にその接続の認証情報を保存したとき、新しい形式になります。
- **起動時に書き換えないのは、急ぐ理由がないためです。** 以前の値も暗号化されていて、平文は残っていません。書き換えは、失敗したときに認証情報を失う処理を 1 つ増やします。
- マスターキーが 32 バイトより短いと、以前の版では暗号化できましたが、これからは「暗号化するキーがありません」で断ります。`jwt.key` は 32 文字以上なので、実際の構成では起きません。

### 鍵の置き場所と、作るとき

- **`jwt.key` を作るのは、ファイルがないときだけです。** ファイルがあるのに読めない、空である、32 文字より短いときは、上書きせずに起動を止めます。作るときは、あいだに置かれたファイルを上書きしません（`O_EXCL`）。
- **環境変数 `ARTEX_KEY_DIR` で、置き場所を変えられます**（`cmd/artex/keydir.go`）。指定がなければ、これまでどおり実行ファイルの隣です。
  - 絶対パスだけを受け付けます。`data` フォルダーの中は断ります（上の理由です）。
  - そのフォルダーに `jwt.key` がなく、実行ファイルの隣にあるときは、写して引き継ぎます。元のファイルは残します。一時ファイルに書いてから名前を変えるので、途中で止まっても半端な鍵は残りません。
  - 決められないときは、データベースを開く前に止まります。
- **`docker-compose.yml` は、鍵専用の名前付きボリューム `artex-keys` を `/app/keys` にマウントし、`ARTEX_KEY_DIR=/app/keys` を渡します。** データベースのボリューム `pgdata` と同じ寿命になります（`docker compose down -v` は、両方を消します）。ホストのフォルダーにしなかったのは、鍵を `data/` の隣に平文で置くことになるためです。
- **起動のログ。** 今回の起動で `jwt.key` を新しく作ったのに、以前の鍵で暗号化された API キーがあるときは、警告を 1 行出します（件数と、`ARTEX_KEY_DIR` の案内）。鍵の置き場所が残っていない構成に、気づけるようにするためです。

### コンテナで動かすとき（`docker-compose.yml`）

この構成で、すでに動かしている場合は、**鍵を引き継いでからコンテナを作り直します。**

- `./update.sh` の Docker 更新は、作り直す前に、動いているコンテナの `/app/jwt.key` を `artex-keys` へ写します（`carry_jwt_key`）。鍵はホストのディスクに置かず、パイプで渡します。写せなかったときは、作り直す前に止まります。`artex-keys` にすでに鍵があるときは上書きせず、同じ鍵なら引き継ぎ済みとして進み、違う鍵なら止まります。
- 手で更新するときは、`docker compose up -d` の前に、同じことをします。

  ```
  docker compose exec -T artex cat /app/jwt.key | docker compose run --rm --no-deps -T --entrypoint sh artex -c 'umask 077; if [ -e /app/keys/jwt.key ]; then cmp -s - /app/keys/jwt.key; else cat > /app/keys/jwt.key.tmp && [ -s /app/keys/jwt.key.tmp ] && mv /app/keys/jwt.key.tmp /app/keys/jwt.key; fi'
  ```

  失敗した（終了コードが 0 でない）ときは、作り直さずに原因を調べます。`artex-keys` に違う鍵があるときは、どちらの鍵で API キーを暗号化したかを確かめてから、手で置き換えます。

- 引き継がずに作り直すと、新しい鍵が作られます。保存した API キーは「Key を再入力」になり、起動のログに上の警告が出ます。作り直す前のコンテナが残っていなければ、鍵は戻せません。API キーを入力し直します。
- 画面のワンクリック更新は、コンテナを作り直さないので、鍵はそのままです。ただし、その鍵はコンテナの中にしかありません。次に作り直す前に、上の手順で引き継ぎます。

### 暗号化の鍵を入れていない `db` の扱い

`db` パッケージは、鍵（`SetProfileKeyBox`）を入れなくても動きます。そのときは、暗号化された値を読めず（「入力し直す」状態）、書くときは以前の版と同じ平文になります。サーバー（`server.New`）は、設定を読む前に必ず鍵を入れます。

鍵なしで書くことを断らないのは、既存のテスト（約 30 か所）が、鍵なしでプロファイルを保存しているためです。サーバー以外に `db` を開いて API キーを書くプログラムは、今はありません。鍵なしで書かれた平文は、次の起動で暗号化されます。

## 障害時の振る舞いと復旧

| 起きたこと | 振る舞い | 復旧 |
|---|---|---|
| `jwt.key` を失った、または替えた | サーバーは起動します。新しい `jwt.key` が作られた場合は、ログインもやり直しです。LLM の設定は「Key を再入力」と出て、使われません。起動のログに、復号できない設定の名前が出ます。ログ接続は、使うときに「復号できませんでした。もう一度入力してください」と返ります | 元の `jwt.key` を戻します。戻せなければ、LLM の設定の画面で API キーを、ログ接続の画面で認証情報を、入力し直します |
| 暗号化された値が壊れた、別の行に写された | その行だけ「Key を再入力」になります。ほかの行は影響を受けません | その行のキーを入力し直します |
| 移行の途中で止まった、データベースの障害で失敗した | 平文の行は読めるままです。ログに失敗を残し、サーバーは動き続けます | 次の起動で、続きから動きます |
| 移行が 30 秒で終わらなかった | 同じです。そこまでの行は暗号化され、残りは平文のまま読めます | 次の起動で、続きから動きます |
| `jwt.key` があるのに読めない（権限、マウントの誤りなど）、空、または 32 文字より短い | サーバーは起動しません（`[auth] JWT key`）。ファイルは上書きせず、そのまま残します。以前は、黙って新しい鍵で上書きしていました | 権限やマウントを直すか、元の `jwt.key` を戻します。戻せないときは、ファイルを消してから起動します（新しい鍵が作られ、秘密は入力し直しです） |
| コンテナを作り直して、鍵が新しくなった（鍵の置き場所が残っていない） | サーバーは起動します。保存した API キーは「Key を再入力」になります。起動のログに、今回鍵を作ったことと、開けない件数が出ます | 作り直す前の鍵があれば戻します。なければ入力し直します。`ARTEX_KEY_DIR` と永続するボリュームを設定します（「コンテナで動かすとき」） |
| `ARTEX_KEY_DIR` が相対パス、`data` の中、または作れない | サーバーは起動しません。データベースは開きません | 環境変数を直します |
| キーを入れ直さずに、復号できない設定の宛先（プロバイダー、Base URL）を変えようとした | 400 で断ります。暗号文は行に残っているので、鍵が戻ったときに、保存済みのキーが新しい宛先へ送られるのを防ぎます | API キーを一緒に入力し直します |
| `enc:v1:` で始まる API キーを保存しようとした | 400 で断ります | プロバイダーが発行したキーを入力します |

**バックアップ。** データベースのバックアップを戻すには、同じ `jwt.key` が要ります。`jwt.key` は、データベースと対にして保管します。ただし、**同じ場所に、保護なしで一緒に置かないでください。** 一緒に漏れると、暗号化の意味がなくなります。

## 互換性とロールバック

- **データベースの形（スキーマ）は変わりません。** 列の型も同じで、中身の形式だけが変わります。
- **新しい版は、以前の版のデータを読めます**（平文の API キー、以前の形式のログ接続の認証情報）。
- **以前の版は、新しい版のデータを読めません。** 移行のあとに以前のバイナリへ戻すと、次のようになります。
  - LLM の API キー：以前の版は、`enc:v1:...` という文字列を API キーとして、そのままプロバイダーへ送ります。呼び出しは認証で失敗します。送られるのは暗号文で、平文のキーではありませんが、望ましい動きではありません。
  - ログ接続の認証情報（新しい版で保存し直したもの）：以前の版は「復号できませんでした」と返します。
- **自動で戻す道は、ありません。** 戻すときは、次のどちらかです。
  1. アップグレード前のデータベースのバックアップを戻す。
  2. 以前の版に戻したあと、LLM の設定の画面で API キーを入力し直す（以前の版が平文で上書きします）。ログ接続も同じです。
- アップグレードの前に、データベースのバックアップを取ってください。
- 自己更新が起動の失敗で自動的に戻る場合（`selfupdate`）も、移行が済んだ行は暗号化されたままです。上の 2 に当たります。

## テスト

守るルールと、それを破ると失敗するテストです。実装の前に書き、失敗を確かめました（`9d3dd40`。PostgreSQL が要るテストの失敗は、CI の記録にあります）。

| 守るルール | テスト |
|---|---|
| 暗号化して、元の値に戻せる | `secretbox`：`TestSealOpenRoundTrip` |
| 保存する値に、平文が含まれない | `secretbox`：`TestSealedValueDoesNotContainPlaintext` |
| nonce を使い回さない | `secretbox`：`TestSealUsesFreshNonce` |
| nonce・暗号文・タグのどのバイトを変えても開けない。切り詰めても開けない | `secretbox`：`TestOpenRejectsTamperedValue` |
| 保存する文字列のどの文字を変えても開けない | `secretbox`：`TestOpenRejectsEveryChangedCharacter` |
| 別の行・別の列の文脈では開けない | `secretbox`：`TestOpenRejectsOtherContext` |
| 別の用途の鍵では開けない | `secretbox`：`TestOpenRejectsOtherPurpose` |
| 別のマスターキーでは開けない | `secretbox`：`TestOpenRejectsOtherMasterKey` |
| 短い・空のマスターキー、空の用途では鍵を作らない | `secretbox`：`TestNewRejectsUnusableInput` |
| 鍵がないとき、暗号化も復号もしない | `secretbox`：`TestNilBoxFailsClosed` |
| 壊れた入力で落ちない | `secretbox`：`TestOpenRejectsUnsealedAndMalformed` |
| エラーの文言に、平文も保存した値も入らない | `secretbox`：`TestErrorsDoNotCarryTheValue` |
| 保存する形式が、気づかないうちに変わらない（既知の答え） | `secretbox`：`TestSealedFormatKnownAnswer` |
| API キーは暗号化して保存し、読み戻せる | `db`：`TestProfileKeyIsSealedAndReadsBack` |
| ある行のキーは、別の行では読めない | `db`：`TestProfileKeyBoundToItsRow` |
| マスターキーが違う・ないとき、「入力し直す」状態になり、落ちず、暗号文をキーとして返さない | `db`：`TestProfileKeyUnreadableWithOtherOrMissingMasterKey` |
| 壊れた値は「入力し直す」状態になる | `db`：`TestProfileKeyDamagedValueIsUnreadable` |
| 以前の平文の行は、移行の前でも読める | `db`：`TestProfileKeyLegacyPlaintextStillReads` |
| `enc:v1:` で始まるキーは保存しない | `db`：`TestSaveProfileRejectsSealedLookingKey` |
| 鍵がなければ移行しない | `db`：`TestEncryptLegacyProfileKeysNeedsABox` |
| 行のどの列にも平文のキーがない。ヒントは末尾 4 文字のまま。一覧はキーを返さない。順送りは復号したキーを返す | `db`：`TestSaveProfileStoresOnlyCiphertext`（PostgreSQL） |
| 別の行に写した暗号文は、その行のキーにならない。順送りに入らない。一覧に印が付く | `db`：`TestProfileKeyCopiedToAnotherRowDoesNotOpen`（PostgreSQL） |
| マスターキーが変わったあと、キーを入力し直すと使える | `db`：`TestProfileKeyReenteredAfterMasterKeyChange`（PostgreSQL） |
| 平文の行は 1 回だけ暗号化される。途中で止まってもキーを失わない。もう一度動かしても変わらない。開けない行には触らず、名前で報告する | `db`：`TestEncryptLegacyProfileKeysMigratesOnceAndSurvivesInterruption`（PostgreSQL） |
| API の応答に `key_unreadable` が出る。キーは出ない | `server`：`TestLLMProfileDTOReportsUnreadableKey` |
| タスクの LLM の解決が、入力し直しを促す理由を返す | `server`：`TestTaskLLMResolutionAsksToReenterUnreadableKey` |
| ログ接続の認証情報は、用途の鍵で暗号化する。以前の導き方の鍵や、LLM の鍵では開けない | `server`：`TestSecuritySourceCredentialsUseOwnSubkey` |
| 以前の形式のログ接続の認証情報を読める。改ざんは断る | `server`：`TestSecuritySourceLegacyCiphertextStillOpens` |
| マスターキーが違う・ないとき、ログ接続はエラーを返し、落ちず、エラーに秘密が入らない | `server`：`TestSecuritySourceCredentialsWithOtherMasterKey` |
| 起動のログは、設定の名前と件数だけを出す | `server`：`TestSecretsMigrationLogNamesProfilesNotKeys` |
| 表記が違うだけの同じ値（base64 の余りのビット）を開かない | `secretbox`：`TestOpenRejectsSpareBitChange` |
| 改行を含む値を開かない | `secretbox`：`TestOpenRejectsLineBreaks` |
| 移行が行を読んでから書くまでの間に保存されたキーを、上書きしない | `db`：`TestEncryptLegacyProfileKeysDoesNotOverwriteAKeySavedMeanwhile`（PostgreSQL） |
| 復号できない保存済みキーのまま、キーなしの更新で宛先を変えられない | `server`：`TestUnreadableStoredKeyBlocksEndpointChange`、`TestProfileSaveAPIRefusesSealedLookingKeyAndBlindEndpointChange`（PostgreSQL） |
| `enc:v1:` で始まるキーは、400 と文言で断る | `server`：`TestSealedLookingKeyIsRefusedWithAMessage`、同上の API のテスト（PostgreSQL） |
| 有効な設定のキーを復号できないとき、名前だけをログに出す | `server`：`TestUnreadableActiveProfileIsLogged` |
| 鍵を今回作ったのに暗号化済みの行があるとき、ログで知らせる。初回の起動では知らせない | `server`：`TestSecretsMigrationLogWarnsWhenTheKeyIsNewAndRowsAreSealed` |
| `jwt.key` は、ファイルがないときだけ作る。短い・空のファイルは上書きせず、起動を止める | `server`：`TestLoadOrCreateJWTKeyCreatesOnlyWhenTheFileIsMissing` |
| `jwt.key` を読めないときは、置き換えずに起動を止める | `server`：`TestLoadOrCreateJWTKeyStopsWhenTheFileCannotBeRead` |
| 起動時の全行の移行が平文を残さない。ログに、キーも暗号文も出ない | `server`：`TestStartupMigrationLogCarriesNoKeyOrCiphertext`（PostgreSQL） |
| `ARTEX_KEY_DIR` がなければ、これまでの場所を使う | `cmd/artex`：`TestKeyDirDefaultsToTheExecutableDir` |
| `ARTEX_KEY_DIR` へ、今の鍵を引き継ぐ。元のファイルは残す。すでにある鍵は上書きしない。鍵がなければ作らない | `cmd/artex`：`TestKeyDirFromEnvAdoptsTheExistingKey`、`TestKeyDirFromEnvKeepsTheKeyAlreadyThere`、`TestKeyDirFromEnvWithoutAnyKeyJustCreatesTheFolder` |
| `ARTEX_KEY_DIR` に、`data` の中と相対パスは指定できない | `cmd/artex`：`TestKeyDirRefusesAFolderInsideTheDataDir`、`TestKeyDirRefusesARelativePath` |
| サーバーが保存したキーは、行に平文で残らない。鍵が替わると一覧に `key_unreadable` が出て、設定は使われない。応答にもログにも、平文も暗号文も出ない | `server`：`TestServerSealsProfileKeysAndAsksAgainAfterKeyChange`（PostgreSQL） |

「（PostgreSQL）」のテストは、データベースがないと飛ばされます。CI の `go` ジョブで動きます。

既知の答え（`TestSealedFormatKnownAnswer`）の期待値は、Go の実装とは別に、Python（標準ライブラリの HMAC で HKDF、`cryptography` の AES-GCM）で計算して一致を確かめました（実測）。

## 残る限界

暗号化していない秘密と、進める順の案です。

1. **Brave・Tavily の検索の API キー（`settings`）。** LLM のキーと同じ性質の秘密です。読むのが `NewManager`（鍵を読む前）なので、鍵を読む順を入れ替える必要があります。
2. **通知チャネルの設定（`notification_channels.config`）。** Webhook の URL、署名の秘密、ボットのトークン、SMTP のパスワードです。JSONB の中の秘密の項目だけを暗号化するか、列ごと暗号化するかを決めます。
3. **MCP サーバーの環境変数・ヘッダー（`mcp_servers.env`）。** 暗号化に加えて、API が全文を返している点も直します。
4. **カスタムツールのヘッダー（`tools.exec`）。** 3 と同じです。
5. **プロキシの URL に含まれるパスワード（`settings`、`llm_profiles.proxy`）。** 画面に全文を出しているので、表示の伏せ字とあわせて決めます。
6. **ログインのトークンの署名鍵の分離。** 全員のログインが 1 回切れます。パスワードのハッシュを変える作業（別の PR）と時期を合わせるのがよいです。
7. **鍵の交換（ローテーション）。** 古い鍵で開き、新しい鍵で書き直す手順と、鍵の版の持ち方が要ります。

この段階に残る、設計上の限界です。

- **ログ接続の認証情報は、行に結び付けていません。** 保存するときに行の ID がまだ決まっていないためです。データベースに書ける人は、ある接続の暗号文を別の接続の行へ写せます。写しても読めるのは同じサーバーだけで、平文は得られませんが、認証情報が別の接続先へ送られる余地があります。接続アドレスに結び付ける案があります。
- **API キーのヒント（末尾 4 文字）は平文です。** これまでと同じです。
- **`enc:v1:` で始まる平文のキーが以前の行にあると、暗号文と見なされ、開けません。** 実在する API キーの形式には、この接頭辞で始まるものは見当たりません（推測）。
- **鍵を入れていない `db` は、平文で書きます**（上の「暗号化の鍵を入れていない `db` の扱い」）。

## 確かめていないこと

- **`cmd/artex/main.go` が、起動時に移行（`EncryptStoredSecrets`）と鍵の置き場所（`keyDir`）を呼ぶこと。** テストがありません（`UNTESTED`）。呼び出しを消しても、落ちるテストはありません。呼ばれる関数そのものは、テストしています。
- **`docker-compose.yml` と `update.sh` の変更。** Docker では動かしていません（`UNTESTED`）。`update.sh` は、構文の検査（`bash -n`）だけです。鍵のボリュームのマウント、`carry_jwt_key` の引き継ぎ、「コンテナで動かすとき」の手のコマンドは、実際のコンテナでは確かめていません。
- **`jwt.key` を読めない場合のうち、権限による失敗。** テストは、鍵のパスにフォルダーがある場合で確かめています。権限を落としたファイルは、Windows と root では再現できないので、テストしていません。
- **実際のデータベースでのアップグレード。** 実データでは試していません。件数が多いときの移行の時間は、測っていません。LLM の設定は通常は数件から数十件で、1 行につき 1 回の `UPDATE` なので、30 秒の上限に対して十分に短いと見ています（推測）。
- **画面の表示。** 「Key を再入力」の印は、型の検査とビルドだけで、ブラウザーでは確かめていません。
- **以前のバイナリへ戻したときの動き。** コードを読んだ結果で、実際には動かしていません。

## 決定事項

1. **鍵は、マスターキーから HKDF-SHA256 で用途ごとに導く。** 見送った案：
   - **マスターキーでそのまま暗号化する。** 署名と暗号化に同じ鍵を使うことになり、用途を増やすたびに鍵の使い回しが広がります。
   - **用途ごとに `SHA-256(ラベル || 鍵)` を使う（これまでのやり方）。** 鍵を導くための標準の関数ではありません。用途ごとに書き方がばらつきます。
   - **用途ごとに別のファイルの鍵を持つ。** バックアップと復旧の対象が増えます。失うと読めなくなるファイルが増える割に、`jwt.key` と同じ場所に置くなら、守れる範囲は変わりません。
2. **暗号は AES-256-GCM、形式は版つきの文字列。** 標準ライブラリだけで済み、これまでのログ接続の暗号化と同じ暗号です。
3. **暗号化はアプリケーションで行う。** 見送った案：
   - **PostgreSQL の pgcrypto。** 鍵を SQL の引数としてデータベースへ送ることになります。データベースのログや統計に鍵や平文が残り得ます。守りたい相手（データベースを読める人）に、鍵を渡す形になります。拡張の導入も要ります。
   - **外部の KMS によるエンベロープ暗号化。** ARTEX は、手元の 1 台で動かす構成が主です。外部のサービスへの依存と通信が増え、止まると LLM を呼べなくなります。`secretbox` は鍵の取り出し口が 1 つなので、あとから KMS の鍵に差し替えられます。
   - **ディスクやデータベース全体の暗号化（TDE など）に任せる。** バックアップや SQL での読み出しは守れません。併用はできます。
4. **移行は起動時に行い、1 行ずつ条件つきで書き換える。** 見送った案は、「次に保存したとき」の移行（平文が残り続ける）と、全行を 1 つのトランザクションで書き換える方式（途中で人が保存したキーを上書きし得る。利点がない）です。
5. **復号できないキーは、空として扱い、入力し直しを促す。** サーバーを止める案は、採りません。鍵を失っただけで、ほかの機能まで使えなくなるためです。
6. **ログ接続の認証情報は、新しく保存する分から新しい形式にし、以前の値は読むだけにする。**
7. **ログインのトークンの署名鍵は、この段階では変えない。**
8. **コンテナの鍵は、鍵専用の名前付きボリュームに置き、`ARTEX_KEY_DIR` で指す。** 見送った案：
   - **`data/` に戻す。** 画面のファイル管理と、コマンドを実行する場所から読める場所に、鍵を置くことになります。鍵を `data/` の外へ出した理由を壊します。
   - **ホストのフォルダーをマウントする。** 鍵が、ホストの `data/` の隣に平文で残ります。権限も、ホストの OS に左右されます。
   - **鍵のファイルを 1 つだけマウントする（`docker-compose.local.yml` のやり方）。** マウント元のファイルがないと、Docker がフォルダーを作ります。先にファイルを作るスクリプトが要り、`docker compose up` だけでは動かせません。
   - **手順を文書に書くだけにする。** 手順を読まずに更新すると、保存した API キーをすべて失います。構成ファイルで残るようにし、文書と起動のログでも知らせます。
9. **`jwt.key` は、ファイルがないときだけ作る。** 読めない・短いときに作り直すと、権限やマウントの一時的な誤りで、保存した秘密をすべて失います。止めて、人に直してもらいます。
