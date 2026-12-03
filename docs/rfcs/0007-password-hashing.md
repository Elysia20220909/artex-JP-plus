# RFC 0007：管理者パスワードのハッシュを Argon2id にする

- 状態：実装しました（#183）
- 作成：2026-12-03
- 対象：管理者パスワードの保存と確認（`server/auth.go`、`server/auth_password.go`、`passwordhash`）、`reset-password.sh`
- 関連：ログインの試行回数の制限（`server/auth_limiter.go`）

## 概要

管理者パスワードのハッシュを、bcrypt（コスト 10）から Argon2id に替えます。いまのパスワードはそのまま使えます。次にログインしたとき、サーバーが同じパスワードからハッシュを作り直します。

## 今の仕組み

- 利用者は 1 人（`ARTEX`）で、ハッシュは `settings` テーブルの `auth.password_hash` に 1 つだけあります。
- セッションのトークン（HS256 の JWT、期限 7 日）は、保存されたハッシュの指紋（`HMAC(jwtKey, hash)`）を持ちます。サーバーは要求ごとにハッシュを読み、指紋が合わないトークンを断ります。パスワードを変えるか、`reset-password.sh` で書き換えると、すべてのセッションが切れます。
- ログインの試行回数には制限があります。接続元のアドレスごと（IPv6 は /64 ごと）に、続けて 5 回のあと、30 秒から 15 分まで倍々に締め出します。ハッシュを計算する前に数えます。

## 設計

### 方式と値

| 項目 | 値 |
|---|---|
| 方式 | Argon2id（版 19） |
| メモリ | 19456 KiB（19 MiB） |
| 反復 | 2 |
| 並列 | 1 |
| ソルト | 16 バイト（`crypto/rand`） |
| 出力 | 32 バイト |

OWASP の Password Storage Cheat Sheet が挙げる、Argon2id の最小の組です。値は `passwordhash/passwordhash.go` の `current` の 1 か所で決めます。保存する形は PHC の文字列です。

```
$argon2id$v=19$m=19456,t=2,p=1$<ソルト>$<出力>
```

ソルトと出力は、パディングのない標準の base64 です。実装は `golang.org/x/crypto/argon2` です（`golang.org/x/crypto` は、bcrypt のためにすでに依存していました。モジュールは増えません）。

- 実測（MEASURED）：1 回 28.3 ms、確保 19.9 MB（Windows、Ryzen 7 3700X、Go 1.26.11、`go test ./passwordhash/ -run '^$' -bench . -benchtime 30x`）。CI やコンテナでは変わります。
- 目標（TARGET）：小さなコンテナでも、ログイン 1 回が 1 秒を十分に下回ること。
- 推測（GUESS）：同時に計算する数を 4 に絞るので、ハッシュの計算が同時に持つメモリは 76 MiB までです。GC が戻すまでの分は別です。

### いまのハッシュの扱い

bcrypt のハッシュ（`$2a$`・`$2b$`・`$2y$`）は、これまでどおり確かめられます。ログインに成功したとき、ハッシュが bcrypt か、値が上の表と違う Argon2id なら、同じパスワードから作り直して保存します。パスワードが合わないときは、何も書きません。

bcrypt は 72 バイトより後ろを読みません。72 バイトを超える入力で bcrypt のハッシュに通ったときは、作り直しません。Argon2id は全体を読むので、後ろを省いて覚えている人を締め出さないためです。

### セッション

作り直しでもハッシュは変わるので、そのままでは、ほかの画面のセッションが切れます。そこで、作り直しのときだけ、「前の指紋.新しい指紋」を `auth.session_carryover` に保存します。指紋がいまのハッシュと合わないトークンは、次の 2 つがそろうときだけ通します。

1. 引き継ぎの「新しい指紋」が、いまのハッシュの指紋と同じ。
2. 引き継ぎの「前の指紋」が、トークンの指紋と同じ。

| 起きたこと | セッション |
|---|---|
| 作り直しを起こしたログイン | 新しいハッシュのもとでトークンを出す。そのまま使える |
| 作り直しの前に出したトークン | 引き継ぎで、引き続き使える |
| パスワードの変更、`reset-password.sh` | いまのハッシュが変わるので、引き継いだものも含めて、すべて切れる（これまでどおり） |
| 7 日のうちに値を 2 回変えて、2 回作り直した | 2 世代前のトークンは切れる（引き継ぐのは 1 世代） |

保存するのは指紋だけです。前の bcrypt のハッシュは残しません。

ハッシュの書き換えと引き継ぎの保存は、1 つのトランザクションで行います（`db.ReplaceSettingIfUnchanged`）。書き換えは「読んだときのハッシュのままなら」という条件付きです。同時のログインが先に作り直していたら、自分は書かず、読んだハッシュのもとでトークンを出します（先の作り直しの引き継ぎで使えます）。

### 保存された値を信用しない

データベースの値を書き換えられる相手が、ログインのたびに大きなメモリや時間を使わせられないようにします。次の値は、計算せずに断ります（ログインは 401）。

- Argon2id：メモリ 64 MiB、反復 8、並列 4 を超える値。0 の値。ソルトが 8〜64 バイト、出力が 16〜64 バイトの外の値。
- bcrypt：コスト 14 を超える値。
- 形が崩れた値、知らない方式、`argon2i`・`argon2d`、版が 19 でない値、サーバーが書く形と 1 文字でも違う書き方（先頭の 0、符号、パディング）。

入力も絞ります。設定できるパスワードは、これまでどおり 8 文字以上、72 バイト以下です。確かめるときは、1024 バイトを超える入力を、計算せずに断ります。

ログインは認証の前に届くので、同時に計算する数を 4 に絞ります。空きを待つ間に要求が取り消されたら、計算しません。

比較は定数時間です（`crypto/subtle`）。パスワードとハッシュは、ログにもエラーの文言にも出しません。

### `reset-password.sh`

これまでどおり、データベースの中で pgcrypto が bcrypt（コスト 10）を作ります。新しい道具は要りません。サーバーはこの値を受け入れ、次のログインで作り直します。

## 障害時の振る舞いと戻し方

- **作り直したハッシュを保存できないとき：** ログインは成功し、前のハッシュのまま残ります。次のログインでやり直します。
- **保存された値を読めないとき：** ログインを断り、サーバーのログに、値を含まない 1 行を出します。`reset-password.sh` で直せます。
- **古い版へ戻すとき：** この変更より前の版は、Argon2id のハッシュを確かめられません。作り直しのあとで古い版に戻すと、正しいパスワードでもログインできず、出してあったトークンも使えません。`./reset-password.sh` でパスワードを再設定すると、bcrypt のハッシュが書かれ、古い版でログインできます。`auth.session_carryover` の行は、古い版が読みません。

## 限界

- ハッシュが作り直されるのは、ログインしたときだけです。ログインしない間は、bcrypt のままです（元のパスワードがないと作り直せません）。
- データベースを書き換えられる相手は、自分のパスワードのハッシュを書けます。上の上限が防ぐのは、メモリと時間を使わせることだけです。
- 同時に計算する数の上限は、プロセスごとです。締め出しの記録も、メモリの中だけにあります。
- ペッパー（サーバーだけが持つ鍵をハッシュに混ぜる）は入れていません。

## 見送った案

- **bcrypt のコストを 12 以上に上げる。** 依存も形式も変わりませんが、メモリを使わないままなので、GPU での総当たりへの強さは、時間に比例してしか上がりません。72 バイトの切り捨ても残ります。
- **作り直しで、ほかのセッションを切る。** パスワードを変えていないのに、ほかの画面が 1 度ログアウトします。同時のログインが、使えないトークンを受け取る場合も出ます。
- **指紋を、ハッシュではなく別の番号に結び付ける。** `reset-password.sh` がハッシュだけを書き換えたとき、セッションが切れなくなります。
- **引き継ぎに、前のハッシュそのものを保存する。** 弱いハッシュがデータベースに残り、替える意味がなくなります。
- **`reset-password.sh` を、サーバーのバイナリのハッシュ計算を呼ぶ形にする。** Docker の構成では、スクリプトは postgres のコンテナの中で動き、バイナリがありません。

## テスト

| 守るルール | テスト |
|---|---|
| 新しいハッシュは Argon2id で、値は決めた組、ソルトは毎回違う | `passwordhash`：`TestHashUsesArgon2idWithCurrentParameters` |
| PHC の文字列の形が、参照実装の値と一致する | `passwordhash`：`TestArgon2idEncodingKnownAnswer` |
| bcrypt を確かめられ、作り直しを求める | `passwordhash`：`TestVerifyAcceptsBcryptAndAsksForRehash` |
| 値がいまの設定と同じなら、作り直しを求めない | `passwordhash`：`TestVerifyAsksForRehashOnlyWhenParametersDiffer` |
| 大きすぎる値は、メモリも時間も使わずに断る | `passwordhash`：`TestVerifyRefusesOversizedParametersWithoutWork` |
| 形が崩れた値は、通さない | `passwordhash`：`TestVerifyFailsClosedOnMalformedHash` |
| 入力の長さに上限がある | `passwordhash`：`TestInputLengthIsBounded` |
| 同時に計算する数に上限があり、取り消されたら計算しない | `passwordhash`：`TestHashingWaitsForASlotAndHonoursCancellation` |
| `reset-password.sh` のコストのハッシュを受け入れる | `passwordhash`：`TestResetScriptHashIsAccepted` |
| bcrypt でログインでき、そのあとは Argon2id になり、返したトークンも前のトークンも使える | `server`：`TestLoginUpgradesLegacyBcryptHash` |
| パスワードが合わないときは、作り直さない | `server`：`TestWrongPasswordNeverUpgradesHash` |
| 外からの再設定は、引き継いだセッションも切る | `server`：`TestExternalResetEndsSessionsCarriedOverByUpgrade` |
| パスワードの変更は Argon2id を保存し、ほかのセッションを切る | `server`：`TestChangePasswordStoresArgon2idAndEndsOtherSessions` |
| 作り直しのあとのパスワードの変更は、引き継いだセッションも切る | `server`：`TestPasswordChangeAfterUpgradeEndsCarriedOverSessions` |
| 初期設定は Argon2id を保存する | `server`：`TestSetupStoresArgon2id` |
| 読めない値・大きすぎる値では、ログインを断り、値を書き換えない | `server`：`TestLoginFailsClosedOnUnusableStoredHash` |
| 作り直しを保存できなくても、ログインは成功し、前のハッシュが残る | `server`：`TestLoginSucceedsWhenUpgradeCannotBeStored` |
| 72 バイトを超える入力で bcrypt に通ったときは、作り直さない | `server`：`TestOverlongInputOnBcryptHashIsNotUpgraded` |
| 本物の pgcrypto が作ったハッシュでログインでき、作り直される | `server`：`TestResetScriptHashLogsInAndIsUpgraded` |

`server` のテストは PostgreSQL が要ります（`ARTEX_AUTH_TEST_PG_DSN`）。CI が動かします。
