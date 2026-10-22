# コントリビューションガイド (Contributing)

日本語 · [한국어](CONTRIBUTING.ko.md) · [English](CONTRIBUTING.en.md)

> このリポジトリのコントリビューションガイドの正本は日本語です。韓国語版は [CONTRIBUTING.ko.md](CONTRIBUTING.ko.md) です。原文にない追記は、**【日本語版の補足】**と明記しています。

ARTEX 韓国語版(`artex-ko`)に関心を持っていただき、ありがとうございます。この文書は、コントリビューションを
始める前に知っておくべき範囲・方針・手順をまとめたものです。コントリビューションを送る前に、必ず
[使用の範囲と法的責任](#使用の範囲と法的責任)と[ローカライズの方針](#ローカライズの方針)を先にお読みください。

- バグを報告したり機能を提案したりするには → [Issue テンプレート](https://github.com/jiwoochris/artex-ko/issues/new/choose)を使ってください。
- 翻訳・ローカライズの誤りを見つけたら → 「翻訳・ローカライズの誤り」の Issue テンプレートを使ってください。
- セキュリティ脆弱性を見つけたら → **公開の Issue に投稿せず**、[SECURITY.md](SECURITY.md) の手順に従ってください。
- すべての参加者は、[行動規範(CODE_OF_CONDUCT.md)](CODE_OF_CONDUCT.md)を守る必要があります。

---

## 使用の範囲と法的責任

ARTEX は、LLM マルチエージェントが**自律的に**ペネトレーションテストを行う、攻撃的なセキュリティツールです。
コントリビューターも、ユーザーと同じ範囲の制限を受けます。

- コードを検証するときは、**ご自身が所有している、または書面で明示的な許可を得た対象**、もしくは
  **ローカルの隔離環境**(例: Docker で立ち上げた OWASP Juice Shop・DVWA のような、意図的に脆弱で
  ご自身が所有している対象)に対してのみ、ツールを実行してください。
- 許可の範囲を超えた実際の本番・リモートのシステムに、スキャン・探知・エクスプロイトを行うコード、
  またはそのような使用を助長する変更は、受け付けません。
- 韓国では、権限なく他人の情報通信網に侵入したり障害を起こしたりする行為は「情報通信網利用促進及び
  情報保護等に関する法律」に違反し、収集・露出される個人情報は「個人情報保護法」の適用を受けます。
  **【日本語版の補足】**日本では、他人のコンピューターに権限なくアクセスする行為は「不正アクセス行為の禁止等に関する法律」に、
  個人情報が関わる場合は「個人情報の保護に関する法律」にも、抵触するおそれがあります。詳しい告知は
  [README](README.md#使用の制限)にあります。

コントリビューションとして提出したコード・文書がどのように使われるかについての法的責任は、それを実行する
ユーザー本人が負います。このリポジトリーは「現状のまま(AS IS)」で提供されます。

---

## ローカライズの方針

このリポジトリーが存在する理由は、原作の [Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX) の
**判断性能をそのまま保ちながら、ユーザーに見える成果物だけを各言語に切り替えること**です。
この方針から外れる翻訳のコントリビューションは、性能を落とすおそれがあるため受け付けません。

- **エージェントの内部の推論プロンプト(行動指針の本文)は、翻訳しないでください。**原文(中国語)で
  ベンチマークされた動作を保つ必要があります。この本文は `agent/promptcatalog.go` と DB のシード
  (`agent_prompts`)にあります。翻訳は、エージェントの判断にドリフトを起こします。
- **ユーザーに公開される成果物だけを、各言語に強制します。**探知結果(`report_finding`)、
  事実の要約(`record_fact`)、最終レポート、対話の応答が、これに当たります。この強制は、
  `agent/prompt.go` の `langDirective()` というコードで固定した末尾として、各役割の system プロンプトの
  末尾に付きます。出力言語を変えるには、この関数を変更してください。
- **コマンド・ペイロード・コード・URL・ログの原文は、翻訳しません。**分析に必要な元データなので、
  そのままにします。
- **原作の中国語は、保存します。**文書は `README.zh.md`、UI 文字列は `web/messages/zh.json` に原文を
  そのまま残し、上流(upstream)リポジトリーの変更と照らし合わせやすくします。韓国語訳は
  `web/messages/ko.json` に入れます。(**【日本語版の補足】**日本語訳は `web/messages/ja.json` に入れます。)
- UI 文字列を新しく翻訳するときは、ハードコードせず、メッセージファイルのキーとして追加してください。
  (**【日本語版の補足】**キーを追加または削除したときは、`python3 -I scripts/check-i18n-parity.py` で
  `ja.json`・`zh.json` が `ko.json` とずれていないかを確認します。)
- **【日本語版の補足】バックエンドが返す文言**は、`locale` パッケージの `locale.T(ko, ja)` で、環境変数 `ARTEX_LOCALE`
  に応じて切り替わります。未設定および未知の値の既定は `ja`、韓国語は `ARTEX_LOCALE=ko` です。新しく書くユーザー向けの文言には、日本語の訳も併記してください。
  書式文字列(`%d`・`%s`・`%w`)は、ko と ja で同じ数・同じ順序にします。
- **出力言語の強制は、ハードキャップではなく、プロンプトによる誘導です。**`langDirective()` は出力言語を
  **指示**するだけで、強制的に固定するわけではありません。そのため、指定した言語への忠実度は、モデルの
  能力・役割・文脈によって変わります。ローカライズの変更を検証するときは、能力の高いモデル(フロンティア級)を
  使ってください。安価・小型のモデルは、レポート・要約が原文(中国語)に戻ってしまうことがあるため、
  翻訳が正しく適用されたかを、安価なモデルの出力だけで判断しないでください。OpenAI 系のモデルを使うときの
  `max_tokens` 設定の落とし穴は、[README の「モデルの選択と出力言語」の節](README.md#モデルの選択と出力言語)に
  まとめています。
- **上流(upstream)の変更に追いつく手順は、メンテナー向けの案内文書にあります。**原作の ARTEX が
  更新されたときに、保存する資産と翻訳する対象を選り分けて反映し、翻訳の対称性とドリフトを検査する
  ランブックは、[MAINTAINING.md](MAINTAINING.md) にまとめています。韓国語版は [MAINTAINING.ko.md](MAINTAINING.ko.md) です。

---

## 開発環境

このプロジェクトは、**Go バックエンド**(単一バイナリにフロントエンドを内蔵)+ **Next.js フロントエンド**で
構成されます。

主な機能の設計意図は、`docs/` の設計文書にまとめています。脆弱性とトラフィックの証跡を関連付ける機能
(レポートエージェントの自動バインディング、`report_finding` の `traffic_refs` など)を扱うときは、
[脆弱性の複数トラフィック証跡の設計文書](docs/finding-traffic-evidence-ko.md)(韓国語)を先に読んでください。
原文(中国語)は、同じフォルダーの `finding-traffic-evidence-zh.md` に保存しています。

### 必要なバージョン

- Go 1.26 以上(`go.mod` 基準)
- Node.js 22 以上(リリースワークフロー基準)
- Docker と Docker Compose(ローカルでの実行・検証用)

### バックエンド (Go)

ローカルに Go がインストールされていれば、リポジトリーのルートで次を実行します。

```bash
go build ./...
go vet ./agent/
go test ./agent/
```

ローカルに Go がなければ、Docker で同じ検証ができます。モジュール・ビルドキャッシュを named volume に
置くと、再実行が速くなります。

```bash
docker run --rm -v "$PWD":/src -w /src \
  -v artexko-gomod:/go/pkg/mod -v artexko-gocache:/root/.cache/go-build \
  golang:1.26 sh -c 'go build ./... && go vet ./agent/ && go test ./agent/'
```

#### DB 統合テスト (postgres が必要)

上の `go test ./agent/` は、PostgreSQL につながらないと動かない **DB 統合テストを、静かにスキップします。**
`agent`・`config`・`db`・`evidence`・`llmrec`・`server` の6つのパッケージには、実際のデータベースがないと
動かないテストが入っています。環境変数 `ARTEX_PG_DSN` もなく、設定ファイルにも `database` の項目がなければ、
それらのテストは `--- SKIP` で飛ばされ、パッケージは `ok` で終わります。そのため、この6つのパッケージを
直したあとで DSN なしで検証すると、**ローカルでは通る(ok)のに、PR の `go-db` ジョブは失敗する**ことが
あります。

これらのテストをローカルで動かすには、PostgreSQL を立ち上げ、`ARTEX_PG_DSN` を渡します。以下は、
CI と同じ `postgres:16-alpine` を隔離ネットワークに立ち上げて動かす例で、上と同じ named volume を
再利用します。

```bash
# 1) 隔離ネットワークと空の postgres を立ち上げます (CI と同じイメージ・アカウント)。
docker network create artexko-db 2>/dev/null || true
docker run -d --name artexko-pg --network artexko-db \
  -e POSTGRES_USER=artex -e POSTGRES_PASSWORD=artex -e POSTGRES_DB=artex \
  postgres:16-alpine
until docker exec artexko-pg pg_isready -U artex -d artex >/dev/null 2>&1; do sleep 1; done

# 2) DSN を渡して、DB 統合パッケージを動かします (DSN の host はコンテナー名です)。
#    直したパッケージだけ動かすには、./agent/ の部分を config・db・evidence・llmrec・server に変えます。
docker run --rm --network artexko-db -v "$PWD":/src -w /src \
  -v artexko-gomod:/go/pkg/mod -v artexko-gocache:/root/.cache/go-build \
  -e ARTEX_PG_DSN='postgres://artex:artex@artexko-pg:5432/artex?sslmode=disable' \
  golang:1.26 sh -c 'go test ./agent/ -count=1'

# 3) 片付けます。
docker rm -f artexko-pg && docker network rm artexko-db
```

CI の `go-db` ジョブは、この6つのパッケージを**それぞれ専用の postgres で隔離して**、マージの前に強制的に
動かします(`.github/workflows/ci.yml`)。DB 統合パッケージを直した場合は、PR を出す前に、上の方法で
該当するパッケージを直接確認することをおすすめします。

### フロントエンド (web)

```bash
cd web
npm ci
npm run dev          # 開発サーバー
npm run build        # 本番ビルド
npm run build:static # 静的エクスポートのビルド (マージゲート · TypeScript の型検査を含む)
npm run check        # Biome の lint・フォーマット検査 (参考情報 · 既存の負債のため、まだマージゲートではない)
npm run check:fix    # 自動修正
```

コミット前のフォーマット・lint は、Biome で管理します。`lint-staged` が、ステージされたファイルに
`biome check --write` を自動で実行します。

**【日本語版の補足】**UI の言語を切り替えてビルドするときは、`NEXT_PUBLIC_LOCALE`(`ja` / `ko` / `zh`)を指定します。
未設定の `npm run build:static` は日本語です。韓国語は `NEXT_PUBLIC_LOCALE=ko npm run build:static` です。
既定（日本語）のビルドに韓国語が残っていないかは `python3 -I ../scripts/check-web-cjk.py out` で、
韓国語ビルドに中国語が残っていないかは `python3 -I ../scripts/check-web-cjk.py out --locale ko` で確認できます。

### 全体の実行 (Docker Compose)

```bash
cp .env.example .env     # POSTGRES_PASSWORD を設定
docker compose up -d     # artex + postgres を起動 → http://localhost:8787
```

---

## コントリビューションの手順

1. まず **Issue を立てます。**大きな変更は、作業を始める前に Issue で方向を合わせるのがよいでしょう。
   小さな修正(誤字・リンク・明らかなバグ)は、直接 PR を送っても構いません。
2. リポジトリーを**フォーク**して、トピックブランチを作ります。ブランチ名は、`feat/...`、`fix/...`、
   `docs/...`、`i18n/...` のように、変更の性質を先頭に置きます。
3. 変更を書き、**該当する範囲の検証を自分で実行します。**Go の変更なら、上の `build`・`vet`・`test` を
   通します。web の変更なら、`npm run build:static`(マージゲート · TypeScript の型検査もあわせて行います)を
   通します。`npm run check`(Biome)は、上流から引き継いだ既存の lint の負債が残っていて、まだマージゲートではなく、
   `web.yml` では参考情報の段階としてのみ動かすため、全体を通す必要はありません。代わりに、
   **自分の変更が新しいエラーを増やしていないか**だけを確認すれば十分です(コミット時に `lint-staged` が、
   ステージしたファイルにだけ `biome check --write` を自動で適用します)。
   文書(`.md`)を変えたなら、`python3 -I scripts/check-doc-links.py` で、リポジトリー内のリンク・画像の参照と
   文書のアンカー(`#見出し`)のリンクが壊れていないかを確認します。アンカーは、GitHub と同じ規則で見出しから
   slug を作って照合するため、見出しの文字を変えながら、その見出しを指していたアンカーのリンクを一緒に直さないと、
   ここで引っかかります(CI の `docs` ワークフローが、同じ検査をマージゲートとして強制します)。この検査は、
   リポジトリーのルートの [`.pre-commit-config.yaml`](.pre-commit-config.yaml) にも `docs` フックとして入っており、
   `pre-commit install` をしておくと、コミット時に自動で動きます(Python の標準ライブラリーだけを使い、
   ネットワークに接続しないため、Docker なしで終わります)。
4. **PR を出します。**タイトル・説明は [PR テンプレート](.github/PULL_REQUEST_TEMPLATE.md)に従い、
   何を、なぜ変えたか、どのように検証したかを書きます。UI を変えたなら、スクリーンショットを添付します。
5. ユーザーに見える変更(機能・ローカライズ・文書・検知ルールなど)なら、[変更履歴(CHANGELOG.md)](CHANGELOG.md)の
   `[Unreleased]` の節に、1行を足します。内部のリファクタリングやテスト専用の変更は、省略しても構いません。

### コミットメッセージ

既存のコミット履歴の慣例に従います。形式は `type(scope): 説明` で、説明は韓国語で書きます。

- `type`: `feat` · `fix` · `docs` · `chore` · `refactor` · `test` · `i18n` など
- `scope`: 変わった領域(`agent` · `web` · `server` など)、省略可

例です。

```
feat(agent): 사용자 노출 출력을 한국어로 강제 (langDirective)
docs: 한국어 README 작성, 원본은 README.zh.md 로 보존
i18n(web): 대시보드 네비게이션 라벨 한국어 번역
```

---

## 検知ルール・検知テストへのコントリビューション

このリポジトリーは、ARTEX のような自律型 AI 攻撃を**防御・検知**するためのルールを、[`detections/`](detections/) に
あわせて置いています。配布できる [Sigma](https://sigmahq.io) ルール([`detections/sigma/`](detections/sigma/))、
ネットワーク用の [Suricata](https://suricata.io) ルール([`detections/suricata/`](detections/suricata/))、
[MITRE ATT&CK](https://attack.mitre.org/) のカバレッジレイヤー([`detections/attack/`](detections/attack/))、
そしてこれらのルールが実際に発火することを再現可能な形で証明するテスト([`detections/tests/`](detections/tests/))から
できています。検知ルールを新しく送る、または直すときは、以下の契約を守ってください。8つのテストスイートが、
この契約の相当な部分を機械的に強制するため、ルールだけを変えてテスト・レイヤーを更新しないと、テストが失敗します。

- **すべての指標を、観測可能な事実に根拠づけます。**ルールが使う文字列・User-Agent・行動のしきい値は、
  このリポジトリーのソースで実際に確認できるものでなければならず、推定では作りません。根拠となるソースファイルを
  ルールの中に明記してください(例: `artex-enrich/1.0` という指標は `enrich/enrich.go` で確認できます)。
  指標一致テスト([`detections/tests/indicators/`](detections/tests/indicators/))が、各指標が上流のソースとルールの
  両方に今もあるかを検査するため、上流の再同期でソースの文字列が変わると、ルールを一緒に直さない限りテストが
  失敗します。機械可読な指標の一覧([`detections/indicators/artex_indicators.csv`](detections/indicators/artex_indicators.csv))を
  変えたら、その指標をそのまま収めた MISP イベント([`detections/indicators/artex_indicators.misp.json`](detections/indicators/artex_indicators.misp.json))も
  一緒に更新します。MISP エクスポートのテスト([`detections/tests/misp/`](detections/tests/misp/))が、2つのファイルが行単位で
  一致するか、そしてそのイベントが pymisp で読み込める有効な MISP 文書かを、強制します。
- **限界を正直に書きます。**Sigma ルールは `description` に、Suricata ルールはコメントに、そのルールが捉えられない
  場合と誤検知の可能性を書きます。ARTEX 固有のシグネチャーではなく、一般的なハンティングの手がかり(例: 破壊的なコマンド)なら、
  そのように明記して、一度の一致だけで攻撃者を ARTEX と断定しないようにします。
- **静的検証を通します。**Sigma ルールは、SigmaHQ の検証器の基準を、問題0件で通る必要があります
  (`sigma check --validation-config detections/tests/sigma_lint/validators.yml`)。標準の `sigma check` は
  pySigma の中核の検証器だけを動かすため、タイトルの表記・フィールド/ログソースの分類・参照リンクのような
  SigmaHQ の慣例は、この基準でのみふるい分けられます。4つの例外は、単独のルールセットに合わない SigmaHQ モノレポの慣例で、
  その理由を [`detections/tests/sigma_lint/validators.yml`](detections/tests/sigma_lint/validators.yml) に書いてあります。
  Suricata ルールは、`suricata -T` できれいに読み込める必要があります。
- **再現可能なテストを一緒に送ります。**ルールが発火すること(または構造が有効であること)を、
  [`detections/tests/`](detections/tests/) の下のテストで証明します。入力はバイナリをリポジトリーに入れず、
  毎回決定論的に生成し、エンジンのバージョンに依存しない性質(発火の有無・誤検知がないこと)は正確に表明し、
  バージョンによって揺れる数値は下限で表明して、基準値を別に記録します。Sigma の相関ルールを足す、または直すと、
  バックエンド移植性のテスト([`detections/tests/sigma_backends/`](detections/tests/sigma_backends/))が、そのルールが
  複数のバックエンドで変換できるかを確認するため、[`detections/README.md`](detections/README.md) のバックエンド対応の説明と
  食い違わないように保ってください。
- **ATT&CK レイヤーも一緒に更新します。**ルールに `attack.*` タグを足す、または変えたら、
  [`detections/attack/artex_navigator_layer.json`](detections/attack/artex_navigator_layer.json) の技術・スコアも
  合わせて更新します。整合テストが、ルール↔レイヤーの双方向の一致を強制するため、レイヤーにないルールのタグや、
  ルールにないレイヤーの技術があると失敗します。
- **攻撃の案内と読める内容を入れません。**このリポジトリーの検知資料は、防御・検知という位置づけだけを保ちます。
  エクスプロイトの実行方法や検知回避の技法のような、攻撃を助ける記述は受け付けません。

8つのテストスイートは、Docker さえあればそのまま動かせ、生成物をリポジトリーにコミットしません。各スクリプトは、
表明が1つでも失敗すると 0 以外のコードで終わるため、CI や pre-commit フックにそのまま入れられます。

```bash
detections/tests/sigma/run.sh           # Sigma: sigma check + バックエンド変換 + 指標の保存
detections/tests/sigma_match/run.sh     # Sigma: 原子ルールが悪性サンプルで発火し、正常サンプルで沈黙
detections/tests/sigma_lint/run.sh      # Sigma: SigmaHQ の慣例の全検証器 + 文書化された基準
detections/tests/sigma_backends/run.sh  # Sigma の移植性: 相関ルールが複数のバックエンドで変換できるか
detections/tests/suricata/run.sh        # Suricata: pcap の合成 → suricata -r → アラート数の表明
detections/tests/attack/run.sh          # ATT&CK: レイヤー ↔ ルールの双方向の整合
detections/tests/indicators/run.sh      # 指標: ルールの固定指標 ↔ 上流ソースの双方向の一致
detections/tests/misp/run.sh            # MISP: 指標 CSV ↔ MISP イベントの同期 + pymisp の有効性
```

8つを一度に動かすには、[`detections/tests/run-all.sh`](detections/tests/run-all.sh) を使ってください。CI と同じ
順序で8つを順番に実行し、前のスイートが失敗しても残りを最後まで動かしたうえで、スイートごとの PASS/FAIL の要約を
出力し、1つでも失敗すると 0 以外のコードで終わります。このランナーを pre-commit フックとして直接かける設定例が、
リポジトリーのルートの [`.pre-commit-config.yaml`](.pre-commit-config.yaml) にあります。`pip install pre-commit &&
pre-commit install` でインストールすると、検知ルールや、そのルールが固定した上流のソースが変わるコミットでのみ(CI と同じ
範囲)ランナーが動き、ルールとテストの不一致を、プッシュ前に捉えます。同じ設定ファイルには、文書の内部リンク・画像・アンカーを
検査する `docs` フック(上のコントリビューション手順 3 の `check-doc-links.py`)も、あわせて入っています。

この8つのテストは、リポジトリーの CI([`.github/workflows/detections.yml`](.github/workflows/detections.yml))が、
`detections/` の下が変わったプッシュ・PR のたびに動かします。指標一致テストは、その指標が指す上流のソースファイル
(`enrich/`・`selfupdate/`・`guard/`・`db/`・`cmd/artex/main.go`)が変わるときも動き、上流の再同期が User-Agent・
マーカー・既定のポートを変えて、ルールが静かに古くなる場合もあわせて捉えます。したがって、ルールだけを変えてテスト・レイヤーを更新しない変更、
SigmaHQ の慣例を壊したルール、またはソースとずれたルールは、マージの前に CI で赤く表れます。

ルールの索引と各ルールの根拠・限界は [`detections/README.md`](detections/README.md) に、テストの表明項目と
実行方法は [`detections/tests/README.md`](detections/tests/README.md) に、まとめています。

---

## ライセンス

このプロジェクトは、**GNU Affero General Public License v3.0(AGPL-3.0)** で配布されます。
コントリビューションを提出すると、そのコントリビューションも **AGPL-3.0 で公開されることに同意した**ものと
みなします。特に、このプロジェクトを改変して、ネットワークを通じて(例: オンラインサービスとして)ユーザーに
提供する場合は、そのユーザーに、対応する完全なソースコードを公開しなければなりません。全条項は
[LICENSE](LICENSE) ファイルにあります。
