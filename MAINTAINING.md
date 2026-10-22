# 上流同期と翻訳ドリフトの防止（メンテナー案内）

> 韓国語版は [MAINTAINING.ko.md](MAINTAINING.ko.md)、英語版は [MAINTAINING.en.md](MAINTAINING.en.md) です。

この文書は、**メンテナー**が原作リポジトリ [Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX) の
変更に追いつきながら、日本語を既定とするローカライズを維持する手順です。貢献範囲、法的責任、
ローカライズ方針は [CONTRIBUTING.md](CONTRIBUTING.md) に、利用者向けの案内は [README.md](README.md) に
あります。この文書は、その方針を **実際にどう執行するか** に集中します。

ローカライズの中心目標は一文にまとまります。原作の **判断性能をそのまま保ち、利用者に見える
成果物の既定を日本語にする** ことです。韓国語 UI は削除せず、`ARTEX_LOCALE=ko`（フロントエンドは
`NEXT_PUBLIC_LOCALE=ko`）で選べます。上流が更新されるたびにこの境界は崩れやすいので、下の手順と
検査で翻訳ドリフトを防ぎます。

---

## 1. ローカライズ構造の見取り図

このリポジトリは上流 ARTEX を **フォーク** し、その履歴の上に韓国語化、続いて日本語版のコミットを
積んだ構造です。上流 `main` のコミットはこのリポジトリの履歴に含まれ、その上にローカライズの
コミットが加わります。上流の変更を取り込む作業は、「上流 `main` との差を確認し、保存するものと
翻訳するものを分けて反映する作業」です。

成果物は三系統に分かれます。

- **原文のまま置く資産**（下の 2 節）。翻訳すると性能や上流との対照が壊れます。
- **コードに固定した出力言語の指示。** `agent/prompt.go` の `langDirective()` が、各役割の system
  プロンプトの末尾に利用者向け出力の言語指示を足します。`locale.Current()` が `ja`（未設定・未知の値を
  含む既定）のときは日本語、明示的な `ARTEX_LOCALE=ko` のときは韓国語です。内部の中国語推論プロンプトは
  原文のままです。
- **利用者に見える文字列。** UI は `web/messages/ja.json`（既定）、`web/messages/ko.json`（韓国語）、
  `web/messages/zh.json`（上流の中国語原文）です。サーバの利用者向け文言は `locale.T(ko, ja)` です。
  韓国語の第 1 引数と `ko.json` は残します。

---

## 2. 原文を保存する資産（翻訳禁止）

次の資産は翻訳せず、原文（中国語または英語）を維持します。上流の変更がこの資産に触れたら、
**翻訳せずそのまま反映** します。

- **エージェント内部の推論プロンプト（頭脳本文）。** `agent/promptcatalog.go` と DB シード
  `agent_prompts` にある行動指示の本文です。原文（中国語）でベンチマークされた動作を保つ必要が
  あるため、翻訳すると判断にドリフトが生じます。
- **表示とエージェント入力を兼ねる文字列。** 活動タイムラインに見え、同時にプランナー・レポーターの
  入力コンテキストへ戻る一部の文言（作業中断理由、横取り遮断メッセージ、トラフィック証拠ヘルパー
  など）は、一つのレコードが二つの用途を兼ねるため原文を保存します。判定根拠は
  `work/DECISIONS-FOR-JIWOO.md` の「頭脳境界の記録」に案件ごとに書いてあります。
- **原本の中国語文書・文字列。** 文書は `README.zh.md`、UI 文字列は `web/messages/zh.json` に
  原文を残し、上流の変更と対照しやすくします。日本語は `web/messages/ja.json`、韓国語は
  `web/messages/ko.json` に置きます。
- **コマンド、ペイロード、コード、URL、識別子、ログ原文。** 分析に必要な原本なので翻訳しません。
  Go のコードコメントは優先度が最も低く、上流との対照が終わるまで原文（中国語または既存の韓国語
  コメント）のままにすることがあります。識別子と API 名は変えません。

---

## 3. 上流追跡のベース

上流リモートが次のように設定されている必要があります。なければ追加します。

```bash
git remote add upstream https://github.com/Autumn-27/ARTEX
git remote -v   # upstream が見えるか確認
```

現在、ローカライズが反映を終えた上流ベースコミットは次のとおりです。

- **ベース = `d003372`**（上流 `main`、2026-10-03、PR #189 `fix/sse-same-origin` のマージ）。

この値は「このコミットまでの上流変更は、すべてこのリポジトリに溶け込んでいる」という意味です。
上流の変更を新しく反映するたびに、このベースを 7 節の方法で更新します。

---

## 4. 上流の変更を取り込む手順

### 4.1 上流を取得し差分を確認する

```bash
git fetch upstream
git rev-list --count d003372..upstream/main        # 未反映の上流コミット数
git log --oneline d003372..upstream/main           # 未反映のコミット一覧
```

`git fetch` は上流のリモート追跡ブランチだけを更新するため、作業ツリーと `HEAD` には影響しません。
未反映コミットが 0 なら上流と同期しているので、追加の作業はありません。

### 4.2 変更ファイルを分類する

未反映コミットがどのファイルに触れたかを見て、2 節の保存資産と翻訳対象に分けます。

```bash
git log --name-status --oneline d003372..upstream/main
```

分類基準は次のとおりです。

- `agent/promptcatalog.go`、`agent_prompts` シード、および 2 節の表示兼入力文字列が変わったなら
  → **翻訳せずそのまま反映** します。
- Go バックエンドのロジック（`db/`、`llmrec/`、`server/` など）が変わったなら → ロジックはそのまま
  反映し、**新しく生じた利用者向け応答文言**（`writeErr` など）があれば `locale.T(ko, ja)` の
  両方に訳を置きます。韓国語側だけ、または日本語側だけにしないでください。
- UI（`web/src/**`）が変わり **新しい画面文字列** が生じたなら → ハードコードせず、
  `web/messages/zh.json`（原文）、`web/messages/ko.json`（韓国語）、`web/messages/ja.json`（日本語）に
  同じキーで追加します。
- **検知ルールが固定した上流指標**（`enrich/enrich.go` のプローバー User-Agent、`selfupdate/` の
  自己更新 User-Agent、`guard/guard.go` の監査マーカー、`db/db.go` の破壊コマンド deny 一覧、
  `cmd/artex/main.go` の既定リッスン・記録プロキシポート）が変わったなら → `detections/` の
  Sigma・Suricata ルールと ATT&CK レイヤー、および `detections/indicators/artex_indicators.csv` の
  値も新しい値に合わせます。この指標は翻訳対象ではなく **検知の根拠** なので、上流が値を変えると
  ルールが静かに古くなります。5.4 の指標一致テストがこのずれを自動で捉えます。

### 4.3 反映する

機能単位でマージするか選んで反映したあと、4.2 で分けた新しい文字列を日本語と韓国語の両方へ訳します。
マージの過程で `ja.json`・`ko.json`・`zh.json` のキーがずれたり、利用者に見える場所へ原文が漏れたり
しやすいので、反映直後に必ず 5 節の検査を回します。

> **例（2026-10-05 時点の未反映コミット）。** `git fetch upstream` の結果、上流 `main` が
> `b55ceb1` まで進んでおり、ベース `d003372` に対してコミット 2 件（`86729b6` のモデルフォールバック
> 承認トークン計量機能と、マージコミット `b55ceb1`）が未反映です。このコミットは `db/llm_usage.go`、
> `llmrec/llmrec.go`、`server/intercept.go`、`server/server.go` などの Go ロジックと、
> `web/src/app/(main)/system/intercept/page.tsx`、`web/src/lib/api.ts`、`web/src/lib/mock/handler.ts`、
> `web/src/lib/types.ts` に触れます。したがってメンテナーは Go ロジックをそのまま反映し、intercept
> 設定ページに新しく生じた画面文字列だけを `ja.json`・`ko.json`・`zh.json` のキーとして抜き出して
> 翻訳します。（この 2 コミットは、この文書を書いた時点ではまだ反映していないため、ベースは
> `d003372` のままにします。）

---

## 5. 翻訳の対称とドリフト検査

上流の反映や翻訳作業のあと、下を確認します。

### 5.1 ja・ko・zh メッセージの対称

`ja.json` と `zh.json` のキーが `ko.json` と一致し、`ja.json` の値にハングルが残っていないことを、
次のスクリプトが検査します。ICU プレースホルダとリッチテキストタグは `ja` と `ko` で揃えます。
`zh` は上流原文の保存用なので、キー集合だけを見ます。`ko.json` は韓国語 UI の正本なので削除しません。

```bash
python3 -I scripts/check-i18n-parity.py
```

基準（2026-10-05 の手動計数）: `ko` と `zh` のリーフキーはともに 2950、差は 0、`ko` の値に CJK 漢字は 0。
キー数は上流反映で増えてよいですが、三つのカタログのキーは常に一致し、`ja.json` にハングルが残っては
いけません。

### 5.2 頭脳資産の原文保存を確認する

頭脳本文は中国語原文を維持するため、下の検査で **漢字行数が 0 に落ちたら**、むしろ頭脳が誤って
翻訳され汚染された合図です。

```bash
python3 -c "import re; han=re.compile(r'[㐀-鿿]'); t=open('agent/promptcatalog.go').read(); print('promptcatalog.go CJK lines =', sum(1 for l in t.splitlines() if han.search(l)))"
```

基準（2026-10-05）: `promptcatalog.go CJK lines = 70`。この数が大きく減ったら、頭脳本文が翻訳されたか
確認します。

### 5.3 ビルド成果物に原文が漏れないか

既定の静的エクスポートは日本語です。プリレンダ HTML にハングルが見えたら、日本語訳の欠落です。

```bash
cd web && npm ci && NEXT_EXPORT=1 npm run build   # out/ を生成
cd .. && python3 -I scripts/check-web-cjk.py      # 未指定は日本語ビルドのハングル検査
```

韓国語 UI を確認するときは、`NEXT_PUBLIC_LOCALE=ko` でビルドし、漢字漏れを検査します。

```bash
cd web && NEXT_PUBLIC_LOCALE=ko NEXT_EXPORT=1 npm run build
cd .. && python3 -I scripts/check-web-cjk.py --locale ko
```

### 5.4 検知指標が上流ソースとまだ一致するか

`detections/` のルールは、上流が実際に出す文字列（プローバー User-Agent、自己更新 User-Agent、
監査マーカー、破壊コマンド deny 一覧）に根拠を置きます。上流の再同期がこの値を変えると、翻訳検査は
すべて通るのに、配備したルールだけが静かにマッチを止めます。下のテストは各指標が上流ソースとルールの
両方にまだあるかを双方向に確認するので、再同期のあとに一緒に回します。

```bash
detections/tests/indicators/run.sh   # Docker で隔離実行。RESULT: PASS なら一致
```

失敗すると、どの指標がずれたかとその方向（上流ソースが変わったか、ルールが変わったか）を出力するので、
4.2 の最後の分類基準どおりルールとレイヤーを新しい値に合わせます。このテストはリポジトリ CI
（[`.github/workflows/detections.yml`](.github/workflows/detections.yml)）でも、ルールツリーか上の
上流ソースファイルが変わったプッシュと PR のたびに自動で回り、再同期のドリフトをマージゲートで捉えます。

新しい指標を追加しながら **新しい上流ソースファイルを固定した** なら（例: `cmd/artex/main.go` の
ポート指標を入れるとき）、そのファイルを必ず上のワークフローの `push`・`pull_request` の `paths`
フィルタにも追加します。漏らすと、そのソースだけを変えた PR は指標テストを発火させず、ドリフトが
マージゲートを静かに通過します。この同期自体も指標テストが自動で確認します（5 番目の検査
「CI triggers this test when any pinned source changes」）。テストが読むすべての非 `detections/`
ソースが両方の `paths` ブロックに列挙されていなければテストが失敗するため、ソース固定と CI 発火条件が
ずれたままマージされません。

### 5.5 検知テストツールのピンを上げるとき

検知テストは `sigma-cli`、SigmaHQ 検証プラグイン（`pySigma-validators-sigmahq`）、Suricata イメージを
固定バージョンで回します（各 `run.sh` の既定値。環境変数で上書きできます）。このピンを上げると、上流
ソースではなく **ツール側のドリフト** が生じることがあります。特に SigmaHQ 検証器は版を上げるたびに
新しい慣習検査を追加するため、`detections/tests/sigma_lint/run.sh` が新しい問題を赤く出すことが
あります。そのときはルールを新しい慣習に合わせるか、単独のルールセットに合わない慣習なら理由を書いて
[`detections/tests/sigma_lint/validators.yml`](detections/tests/sigma_lint/validators.yml) の除外一覧に
追加します。バックエンドプラグインがサポートを変えると、`sigma_backends` テストが同じ合図を出します。

---

## 6. ビルドとテストで仕上げの検証

反映と翻訳のあとは、[CONTRIBUTING.md の開発環境](CONTRIBUTING.md#開発環境) の手順でバックエンドと
フロントエンドを検証します。ローカルに Go がなければ Docker で同じように回せます。

```bash
docker run --rm -v "$PWD":/src -w /src \
  -v artexko-gomod:/go/pkg/mod -v artexko-gocache:/root/.cache/go-build \
  golang:1.26 sh -c 'go build ./... && go vet ./... && go test ./... -count=1'
```

環境変数を付けない `go test` は既定の日本語で動きます。韓国語の文言を確認するときは
`ARTEX_LOCALE=ko go test ./...` を使います。

利用者に見える文言を翻訳するときは、その文言を断言する回帰テスト（`*_localized_test.go`）を一緒に
置き、後から上流の変更が再び中国語を引き込んでもテストが捉えるようにします。`locale.T` を使うテストは
起動時のロケールに従います。翻訳の検証は必ず能力の高い（フロンティア級）モデルで行います。安価・小型の
モデルは出力が原文へ戻り得るため、翻訳が適用されたかをその出力だけで判断しないでください。

---

## 7. ベース更新の記録

上流の変更を反映し検証まで終えたなら、この文書 3 節の **ベースコミット値を新しい上流コミットへ更新** し、
その変更を同じコミットか続くコミットに含めます。こうしておくと、次のメンテナーが「どこまで反映されたか」を
この文書の一か所で確認できます。

コミットメッセージは [CONTRIBUTING.md のコミットメッセージ規則](CONTRIBUTING.md#コミットメッセージ) に
従います。たとえば上流同期のコミットは次のように書きます。

```
chore(upstream): 上流 d003372..b55ceb1 を反映（intercept トークン計量）+ 新規 UI 文字列を翻訳
```

---

## 8. 検討・検証の守則（よくある落とし穴）

上流反映、翻訳、文書の補強を点検するとき、メンテナーが繰り返し落ちる落とし穴を二つ書いておきます。
どちらも「検査方法自体が間違っていて、正常なものを壊れたと誤解する」場合なので、不要な差し戻しを
防ぐために守則として固定します。

### 8.1 リポジトリの CI 状態は、リポジトリを指定して確認する

このリポジトリは上流 ARTEX のフォークなので、ローカルの `git remote` に `origin`（jiwoochris/artex-ko）と
`upstream`（Autumn-27/ARTEX）が一緒に登録されています（3 節を参照）。この状態で `gh` コマンドに
リポジトリを指定しないと、`gh` が **上流リポジトリを既定に選び**、こちらのワークフローがない上流の
実行結果を見せます。すると上流 CI が緑なのを見て **こちらの CI が通過したと誤解** したり、こちらの
ワークフロー（`ci.yml`、`detections.yml`）を「HTTP 404 … not found」と誤って判断したりします。

そのため CI を確認するときは、常にリポジトリを明示します。

```bash
gh run list -R jiwoochris/artex-ko --workflow ci.yml --limit 5
gh run list -R jiwoochris/artex-ko --workflow detections.yml --limit 5
```

一度設定すれば `-R` を省略してもこちらのリポジトリを既定にできます。ただしこの設定は **ローカルの gh
設定** でありリポジトリにコミットされないため、新しいマシンや新しいチェックアウトでは再び指定する
必要があります。

```bash
gh repo set-default jiwoochris/artex-ko
gh repo set-default --view   # jiwoochris/artex-ko が見えるか確認
```

### 8.2 文書の外部リンクは、ブラウザのように GET で確認する

防御ガイド（[`docs/defense.md`](docs/defense.md)、韓国語版 [`docs/defense-ko.md`](docs/defense-ko.md)、[`defense-en.md`](docs/defense-en.md)）の
7 節は、韓国の公式窓口（boho.or.kr、fsec.or.kr、pipc.go.kr）へのリンクを載せます。このリンクが生きて
いるかを確認するとき、`curl -I`（HEAD リクエスト）や既定の User-Agent だけで確認すると、**正常なリンクを
壊れたものと誤解** します。韓国の公共・セキュリティ機関サイトは、次の三つの理由で単純な確認を拒否します。

- **HEAD リクエストを拒否します。** たとえば fsec.or.kr は `curl -I`（HEAD）に 400 を返します。
- **既定の `curl` User-Agent を遮断します。** fsec.or.kr と pipc.go.kr は、既定 UA で送った GET にも
  400 を返します（ブラウザ UA で送ると 200）。
- **別のアドレスへリダイレクトします。** pipc.go.kr は `www.pipc.go.kr` から `pipc.go.kr/np/` へ
  二回リダイレクトするため、リダイレクトを追わないと最終状態を見逃します。

したがってリンク確認は、**ブラウザ User-Agent で、GET で、リダイレクトを追いながら** 行います。

```bash
UA='Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36'
for u in https://www.boho.or.kr https://www.fsec.or.kr https://www.pipc.go.kr; do
  curl -sS -L -A "$UA" -o /dev/null -w "$u -> %{http_code} %{url_effective}\n" "$u"
done
```

最終ステータスコードが 200 ならリンクは有効です。ステータスコードが 400・403 なら、リンクが壊れたのでは
なく **確認方法がサーバのアクセスポリシーに阻まれた** のではないかと先に疑い、HEAD、既定 UA、
リダイレクト未追跡のような要因を一つずつ外して再確認します。（2026-10-06 の確認では、三つのリンクは
すべて上の方法で 200 であり、pipc.go.kr は 2 回のリダイレクトのあと 200 です。）

この手動手順は `scripts/check-external-links.py` がそのまま自動化します。追跡されるすべての `.md` から、
コードフェンスとインラインコードの外の外部リンクを集め（予約・プレースホルダホストは除外）、上のように
ブラウザ UA・GET・リダイレクト追跡で状態を確認し、ネットワークエラー・5xx・429 は再試行して一時的な
ちらつきと本当の障害を分けます。結果は四つに分かれます。OK（2xx・3xx）、RESTRICTED（401・403・405・429。
ホストは生きており確認方法だけが阻まれた）、ALLOWED（`scripts/external-links-allowlist.txt` に書いた、
直せない上流継承の死んだリンク）、DOWN（404・410・5xx・接続エラー。壊れている可能性が高い）。

- ネットワークなしで点検対象だけを先に見る: `python3 -I scripts/check-external-links.py --list`
- リリース・定期点検（新しく壊れたリンクがあれば異常終了）: `python3 -I scripts/check-external-links.py --strict`

外部リンクの生存は flaky なので **マージゲートには入れません**。代わりに非遮断ワークフロー
[`external-links`](.github/workflows/external-links.yml) が毎週月曜と手動実行で `--strict` を回し、
allowlist にない DOWN が新しく生じると赤く出します。上流の原文保存ファイルが受け継いだ死んだリンク
（例: `CHANGELOG.zh.md` がクレジットした、消えた貢献者アカウント）は直せないので、allowlist に理由と
一緒に書き、strict 点検から外します。

---

## 9. リリース発行パイプライン

バージョンタグ（`v*`）を push すると [`.github/workflows/release.yml`](.github/workflows/release.yml) が、
五つのプラットフォーム用バイナリと、条件を満たしたときのマルチアーキテクチャ Docker イメージを作ります。
このフォークはまだリリースタグを切ったことがなく、このワークフローは一度も実行されていないため、この節は
パイプラインが何を前提とし何を産出するか、そしてその前提が今のリポジトリ構造と合うかを整理します。
タグを push すると公開リポジトリに GitHub Release ができるため、リリースを切る作業は発行の決定が
済んだあとに行います。

### 9.1 リリースの切り方

`v` で始まるタグを push するとワークフローが発火します。

```bash
git tag v0.3.15
git push origin v0.3.15
```

### 9.2 パイプラインがすること

ワークフローは五つのジョブに分かれます。

- **frontend.** フロントエンドを静的に一度書き出し（`web/out`）、その成果物を `web-dist`
  アーティファクトとして上げます。下の binaries ジョブが対象ごとにこの成果物を再び受け取って再利用します。
- **binaries.** 五つの対象（linux amd64・arm64、darwin amd64・arm64、windows amd64）をクロス
  コンパイルし、対象ごとに zip にまとめます。linux amd64 バイナリには `artex -h` のスモークテストを
  回し、バイナリが実際に実行されるかを確認します。
- **release.** すべての zip を集めて `SHA256SUMS` チェックサムを作り、GitHub Release を作成して zip と
  チェックサムを添付します。
- **docker-gate.** `DOCKERHUB_USERNAME` と `DOCKERHUB_TOKEN` シークレットが設定されているかを確認し、
  その結果を次のジョブの実行条件へ渡します。
- **docker.** 上のシークレットがあるときだけ動き、binaries がクロスコンパイルした linux バイナリを受け取って
  マルチアーキテクチャイメージをビルドし Docker Hub へ上げます。シークレットがなければこのジョブを飛ばし、
  リリース CI は赤い失敗なしにバイナリリリースだけで終わります。

### 9.3 ビルド前提がリポジトリ構造と合うか

パイプラインは次の三つの前提の上で動き、この前提が今のリポジトリ構造とすべて合うかを、ローカルで
binaries ジョブを直接再現して確認しました。

- **フロントエンドの埋め込み。** frontend ジョブが上げた `web-dist`（= `web/out` の内容）を binaries
  ジョブが `server/webui/dist` として受け取り、`server/webui_embed.go` の `//go:embed all:webui/dist` が
  その場所をバイナリに埋め込みます。そのため binaries ジョブはフロントエンドを再ビルドせず、
  `ARTEX_SKIP_FRONTEND=1` で [`build.sh`](build.sh) を呼びます。
- **バイナリとパッケージのパス。** `build.sh --target <os>/<arch>` は `dist/artex-<os>-<arch>/artex`
  バイナリと `dist/` 下の zip パッケージを作ります。zip にはバイナリと一緒に起動スクリプト（Linux・
  macOS は `start.sh`、Windows は `start.bat`）、`skills/`、`config.example.json`、`README.md` が
  入ります。
- **Docker イメージへのバイナリコピー。** binaries ジョブは linux バイナリを `bin-linux-<arch>`
  アーティファクトとして別に上げ、docker ジョブがこれを `dist/<arch>/artex` として受け取ります。
  [`Dockerfile`](Dockerfile) の `COPY dist/${TARGETARCH}/artex` が、マルチアーキテクチャビルドで buildx
  が各プラットフォームに合わせて埋める `TARGETARCH` でそのパスを拾います。
  [`.dockerignore`](.dockerignore) は `dist/` を除外しないため、バイナリはビルドコンテキストに
  含まれます。

### 9.4 まだ決めていないこと: Docker イメージの名前空間

docker ジョブは現在のイメージ名を上流の `autumn27/artex` のままにしており、このフォークをどの
名前空間で発行するかは別の決定事項です（`work/DECISIONS-FOR-JIWOO.md` の 8 番）。決定が済むまでは
Docker Hub シークレットを置かず、その間のリリースはバイナリ zip とチェックサムだけを発行します
（docker ジョブは飛ばします）。

### 9.5 タグなしでローカルに先に検証する

公開リリースを切らずにパイプラインの前提だけを確認するには、binaries ジョブをローカルで再現します。
ローカルに Go がなければ Docker で同じように回せます。既定の静的エクスポートは日本語です。

```bash
# 1) フロントエンドの静的エクスポート（release.yml の frontend ジョブに相当）
cd web && npm ci && npm run build:static && cd ..
# 2) binaries ジョブがアーティファクトを受け取る場所へ配置
rm -rf server/webui/dist && mkdir -p server/webui/dist && cp -a web/out/. server/webui/dist/
# 3) 一つの対象だけ binaries ジョブと同じ環境でビルド
docker run --rm -v "$PWD":/app -w /app \
  -e ARTEX_SKIP_FRONTEND=1 -e ARTEX_SKIP_NPM_CI=1 \
  -e ARTEX_COMPRESS=0 -e ARTEX_PACKAGE=1 -e ARTEX_PACKAGE_DIR=dist \
  -e ARTEX_BUILD_VERSION=v0.0.0-local \
  golang:1.26 bash -c 'apt-get update && apt-get install -y zip && ./build.sh --target linux/amd64'
# 4) 成果物の確認: dist/artex-linux-amd64/artex · dist/*.zip · dist/SHA256SUMS
```

`dist/artex-linux-amd64/artex` は静的リンクされた ELF であり、`-h` を渡すと使い方を出力したあと
終了コード 0 で終わります。これが binaries ジョブのスモークテストが確認する動作です。ビルド成果物
（`dist/`、`server/webui/dist/`）はリポジトリにコミットしません（`.gitignore` で除外されます）。
