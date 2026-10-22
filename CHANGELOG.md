# 変更履歴

> 韓国語版は [CHANGELOG.ko.md](CHANGELOG.ko.md) です。

日本語 · [English](CHANGELOG.en.md) · [中文（原文・上流）](CHANGELOG.zh.md)

この文書は、ARTEX 韓国語版（このフォーク）が上流リポジトリに加えた変更を記録します。形式は [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) を参考にしています。

上流 ARTEX プロジェクトの版ごとのリリース履歴（0.3.x 以下）と貢献者一覧は、原文の中国語のまま [`CHANGELOG.zh.md`](CHANGELOG.zh.md) に保存しています。上流の変更と照合しやすいよう、`README.zh.md` と同じ方式で原文を残します。各変更の詳細と根拠は、リポジトリのコミット履歴で確認できます。

## [Unreleased]

### 日本語を既定ロケールにする

- UI とバックエンドの既定言語を日本語（`ja`）に変更しました。未設定の `ARTEX_LOCALE` / `NEXT_PUBLIC_LOCALE` は日本語です。韓国語は `ARTEX_LOCALE=ko`（フロントエンドは `NEXT_PUBLIC_LOCALE=ko`）で選べます。`web/messages/ko.json` と `locale.T` の韓国語文字列は削除していません。
- 標準の README・コントリビューションガイド・セキュリティポリシー・行動規範、ローカル実行の案内、主要な利用文書を日本語にしました。韓国語版は対応する `*.ko.md` に残しています。

### 実環境テストの準備

歴史的な記録です。当時の作業を、現在の既定言語に書き換えたものではありません。

- 公式 Splunk Attack Range のソースをコミットで固定し、ローカル管理 API・ウェブ UI の任意 Compose と、インストール・点検コマンドを追加しました。ユーザーのクラウド認証ファイルはつながず、演習サーバーの作成は別の段階です。
- 公式イメージの AWS CLI を使う、任意の SSO 設定・ログインコマンドを追加しました。プロジェクト専用の非公開フォルダだけを使い、クラウドサーバーの作成や管理 API への接続は行いません。
- AWS Windows 単一対象の非公開設定の準備、Terraform plan の確認、セッションごとの 4 時間終了資料の生成器を追加しました。既定パスワード・公開アクセス・所有タグ・終了保護を検査し、AWS での実際の予約インストールとサーバー作成は別の検証段階です。
- 既存のローカル AWS CLI 認証とソウルリージョンの計画確認に対応し、実際の AMI 出力、未確定の既定セキュリティグループ、不完全な終了照会の処理を補強しました。終了権限は、管理者があらかじめ作ったロールを使う、別のセッションポリシーで確認します。
- ユーザー自身の片付けのための 1〜168 時間の手動運用と、Windows `t3.medium` の選択を追加しました。確認した同じ計画で、ソウルリージョンにサーバー 3 台・ディスク 150 GiB・NAT を作り、実際の所有タグと実行状態を確認しました。自動終了の予約はインストールしていません。
- 公式ロールのインストール後、固有の実行 marker・ホスト・時間範囲で、実際の Sysmon 1・Security 4688・PowerShell 4104 の Splunk 収集を検証しました。原本の根拠・接続パスワード・手動片付けの資料は Git から除外し、公開文書には集計と検証範囲を記録しました。
- 既存の WAF・Splunk 環境で、実際のリクエスト・監査・スケジュールアラートを再確認し、演習ファイルが実際に届いたかを対象ファイルのハッシュと照合する検証を補強しました。

### AegisLoop の実際の実行ループ

- Closed-loop の基本タブに、実際の ARTEX 再検証、ファイル/Splunk 根拠の収集、基準監査ログに基づく候補提案、revision の保存、新しい検証 UUID での再実行、中断、原本 JSON のエクスポートを追加しました。既存のオフライン・ログルール評価タブは維持します。
- 実行ごとの実際の既存アラートと、同じ再実行の監査ログにおける基準/候補のシャドウ一致を区別します。収集エラー・欠落フィールド・不完全な範囲は判定不能として残し、攻撃二回だけでは精度・誤検知率・MTTD・MTTR を算出しません。
- 作成リクエストの UUID と予想 revision で重複攻撃を防ぎ、一つのループの基準/新しい再実行の一対と、ルール・出所・根拠のハッシュを保存します。候補の保存は運用 SIEM ルールを自動適用せず、別の配布 helper は隔離されたローカル演習 Splunk に限られます。
- [利用案内](docs/aegisloop.md) に、実際の UI/API の順序と対応の限界を反映しました。AWS は一時的なデモ証跡の環境であり、長期のサービス基盤ではありません。

### AegisLoop の最初の MVP

- 統合概要と Offensive・Defensive・Closed-loop のメニューを追加し、既存の ARTEX 診断ダッシュボードは Offensive に残しました。
- 脆弱性なしで、ファイル/Splunk のログから始める独立の防御案件と、不変の根拠、AI 調査の実行・停止・復旧・エクスポートを追加しました。
- 改善用と評価用のラベルログを分けた、オフラインのフィールドルール候補の生成・評価・履歴を追加しました。指標は入力から計算し、重複・欠落フィールド・定義されない分母を明示します。このタブは攻撃の実行や運用ルールの配布を行いません。
- [ソース分析](docs/aegisloop-source-analysis.md) と [利用案内および合成例](docs/aegisloop.md) を追加しました。

### ローカライズ（i18n）

以下は、このフォークが最初に韓国語版として入ったときの記録です。現在の既定は日本語で、韓国語は `ARTEX_LOCALE=ko` で選べます。

- **ユーザーに見える出力を韓国語にするよう指示しました。** ベンチマーク済みのエージェントの行動指針本文（頭脳）は性能を保つため原文のままにし、コードで固定した区間（`langDirective`）で、ユーザーに見える成果物（脆弱性レポート、事実の要約、最終要約、チャット応答）だけを韓国語で書くよう指示します。コマンド・ペイロード・コード・ログの原文は原本を残します。のちに同じ機構で、`ARTEX_LOCALE=ja`（現在の既定）のときは日本語へ誘導します。
- **ウェブ UI を韓国語へ移しました。** Next App Router に `next-intl` を入れ、文字列を `web/messages/ko.json` と `web/messages/zh.json` に分けました。その後 `web/messages/ja.json` を追加しています。原文の中国語は `zh.json` に残し、上流の更新と照合します。
- **サーバー API の、ユーザーに見えるエラーと応答を韓国語へ移しました。** ブラウザへ返る HTTP エラー・応答の文言を韓国語に置き換えました。ただしエージェントの頭脳へフィードバックされる文言は、ベンチマークのドリフトを防ぐため原文を維持し、その判断根拠はリポジトリの作業文書に記録しました。のちにユーザー向け文言は `locale.T(ko, ja)` で日韓を切り替えます。
- **文書を韓国語に整えました。** 韓国語の `README` を作り、英語の `README.en.md` を併置し、原文の中国語は `README.zh.md` として保存しました。現在の標準 README は日本語です。韓国語版は `README.ko.md` です。

### 防御・検知の資料

- **防御・検知ガイドを追加しました。** 自律 AI 攻撃が既存スキャナと何が違うか、防御側が観測できる指紋（IoC）、入口とハードニング、検知ルール、インシデント対応をまとめた韓国語ガイド（[`docs/defense-ko.md`](docs/defense-ko.md)）と、同じ内容の英語版（[`docs/defense-en.md`](docs/defense-en.md)）を置きました。
- **配布用の検知ルールを提供します。** ガイドの指紋を、すぐ使えるルールへ移しました。ホスト・ログ層は [Sigma](https://sigmahq.io) の原子・相関ルール（[`detections/sigma/`](detections/sigma/)）、ネットワーク層は enrich プローブと norma SDK WebFetch の User-Agent を対象にした [Suricata](https://suricata.io) ルール（[`detections/suricata/`](detections/suricata/)）です。
- **ATT&CK カバレッジを可視化しました。** ルールがタグ付けする技法を、MITRE ATT&CK Navigator レイヤー（[`detections/attack/`](detections/attack/)）にまとめました。
- **機械可読の侵害指標（IoC）を標準形式で提供します。** ARTEX が出す固有の指紋を一つのファイルに集めた CSV（[`detections/indicators/artex_indicators.csv`](detections/indicators/artex_indicators.csv)）と、同じ指標を脅威インテリジェンス基盤へすぐ取り込める MISP イベント（[`detections/indicators/artex_indicators.misp.json`](detections/indicators/artex_indicators.misp.json)）です。ルールが支える指標は `to_ids`、ホストフォレンジックのポートは分類用の手がかりとして分けて表記します。
- **再現できる検知テストを付けました。** ルールを実際に動かして証明するテスト八種（Sigma の構造・コンパイル検証、Sigma のリアルタイムイベント一致、バックエンド移植性、SigmaHQ 慣習のリント、Suricata のロードと発火、ATT&CK レイヤーの整合、指標とソースの一致、MISP エクスポートと CSV の同期）と、それらを一度に回す一括ランナー、pre-commit の例を追加し、CI のマージゲートへつなぎました。Sigma のリアルタイムイベント一致は、ルールがコンパイルされるだけでなく、悪意のあるサンプルイベントでは実際に発火し、正常イベントでは沈黙するかまで、原子・相関ルールの両方で確認します。

### リポジトリの整備

- **セキュリティと誤用の警告、国内法の告知を入れました。** README の先頭に、使用範囲、情報通信網法・個人情報保護法の告知、誤用禁止の警告を追加しました。日本語版では、日本の不正アクセス禁止法と個人情報保護法の告知も併記しています。
- **韓国語 UI のスクリーンショットへ、画面プレビューを差し替えました。**
- **メンテナーのランブックとコントリビューションガイドを整えました。** 上流の同期と翻訳ドリフトを防ぐランブック（[`MAINTAINING.md`](MAINTAINING.md)）と、検知ルール貢献の契約（[`CONTRIBUTING.md`](CONTRIBUTING.md)）を置きました。ランブックには、リリース発行パイプラインのビルド前提と、タグなしでローカルにその前提を検証する手順もまとめています。韓国語版は [`MAINTAINING.ko.md`](MAINTAINING.ko.md) と [`CONTRIBUTING.ko.md`](CONTRIBUTING.ko.md) です。
- **プッシュと PR のマージゲート CI を追加しました。** 上流リポジトリはタグリリースのときだけ CI が動きましたが、このフォークはすべてのプッシュと PR で、Go のビルド、静的解析（`go vet`）、ユニットテスト（[`.github/workflows/ci.yml`](.github/workflows/ci.yml)）、韓国語 UI の静的ビルド（[`.github/workflows/web.yml`](.github/workflows/web.yml)）、文書のリポジトリ内リンクと画像参照の完全性（[`.github/workflows/docs.yml`](.github/workflows/docs.yml)）を回し、ローカライズで生じた回帰をマージ前に捉えます。データベースが必要な統合テストは、パッケージごとに隔離した PostgreSQL サービスで一緒に検証します。文書リンク検査は、外部ネットワークに依存しない決定的なスクリプト（[`scripts/check-doc-links.py`](scripts/check-doc-links.py)）で回し、多言語文書が互いを指す多数の相対リンクと画面プレビュー画像が壊れたままマージされるのを防ぎます。文書アンカー（`#見出し`）のリンクも、GitHub と同じ slug 規則で見出しと照合し、見出しの文字が変わって静かに切れた目次・相互参照も捉えます。検知ルール一式は、上の「防御・検知の資料」で説明したマージゲートが担当します。
- **外部リンクの生存を定期的に点検します。** 防御ガイドが指す事故届出窓口や標準参照のような外部リンクは、遠隔サーバーの状態に依存して不安定なのでマージゲートから外し、非遮断のワークフロー（[`external-links`](.github/workflows/external-links.yml)）が毎週月曜と手動実行で、ブラウザ User-Agent・GET・リダイレクト追跡の点検（[`scripts/check-external-links.py`](scripts/check-external-links.py)）を回します。ホストは生きているのに確認方法だけが遮られる場合（ボット遮断・速度制限）と、こちらで直せない上流由来の死んだリンク（allowlist）は失敗にせず、自分たちの文書がキュレーションした外部リンクが新しく壊れたときだけ赤く出します。
- **貢献とガバナンスの基盤を備えました。** バグ・機能・翻訳の Issue テンプレート（[`.github/ISSUE_TEMPLATE/`](.github/ISSUE_TEMPLATE/)）とプルリクエストテンプレート（[`PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md)）、セキュリティ脆弱性の報告方針（[`SECURITY.md`](SECURITY.md)）、行動規範（[`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md)）を置き、外部の貢献者が Issue・PR・セキュリティ報告を一貫した様式で出せるようにしました。
- **海外の貢献者のための英語文書層を完成させました。** このリポジトリの主言語は当初韓国語でしたが、韓国語を読まない貢献者・セキュリティ研究者・防御側が同じ情報に届くよう、中核文書の英語版を併置しました。英語の `README.en.md` と防御ガイド（[`docs/defense-en.md`](docs/defense-en.md)）に加え、変更履歴（[`CHANGELOG.en.md`](CHANGELOG.en.md)）、セキュリティ報告方針（[`SECURITY.en.md`](SECURITY.en.md)）、行動規範（[`CODE_OF_CONDUCT.en.md`](CODE_OF_CONDUCT.en.md)）、コントリビューションガイド（[`CONTRIBUTING.en.md`](CONTRIBUTING.en.md)）、メンテナーランブック（[`MAINTAINING.en.md`](MAINTAINING.en.md)）、トラフィック証拠の設計文書（[`docs/finding-traffic-evidence-en.md`](docs/finding-traffic-evidence-en.md)）、バグ・機能・翻訳の Issue テンプレートの英語版を備えました。各言語版は前文で互いを指し、どの言語から入っても反対側へ移れます。

---

上流 ARTEX プロジェクトの版ごとのリリース履歴と貢献者一覧は、[`CHANGELOG.zh.md`](CHANGELOG.zh.md) で原文のまま見られます。
