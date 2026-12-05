# セルフホスト GitHub Actions ランナー（自宅 WSL2 / Linux VPS）

GitHub Actions の共有ランナー無料枠に縛られず、`artex-JP-plus`（private リポジトリ）の全 4 ワークフロー（`ci` / `runner-isolation` / `detections` / `release`）を自宅 PC（WSL2）または Linux VPS の Docker 上で動かす構成です。

> **注意（セキュリティ）**: この構成はホストの `/var/run/docker.sock` をランナーへ渡します。第三者の PR を受け付ける公開リポジトリには使わず、**プライベートリポジトリ専用**として運用してください。

## 含まれるツール

`ubuntu-latest` 前提の 4 ワークフローをそのまま通すため、以下をイメージへ組み込んでいます。

- Docker CLI + `docker compose` プラグイン（ホストの Docker デーモンを共有）
- `postgresql-client`（`ci.yml` の `createdb` / `dropdb`）
- `proxychains4`（`traffic/proxychains_linux_test.go`）
- Node.js 22・Python 3・`gh` CLI・`zip`・`rsync`・`git`・`sudo`
- GitHub 公式 `actions/runner`

## 起動手順（WSL2 Ubuntu / Linux VPS 共通）

1. **ホスト側の作業ディレクトリを作成**（コンテナ内と**同じ絶対パス**にする必要があります。`detections.yml` と `runner-isolation.yml` が `docker run -v "$PWD:/..."` でバインドマウントするためです）:
   ```bash
   sudo mkdir -p /var/lib/artex-runner/_work
   sudo chmod 0777 /var/lib/artex-runner/_work
   ```

2. **GitHub で登録トークンを取得**:
   - リポジトリの **Settings → Actions → Runners → New self-hosted runner** を開く（または `gh api -X POST repos/Elysia20220909/artex-JP-plus/actions/runners/registration-token --jq .token`）。

3. **`.env` を作成して起動**:
   ```bash
   cd docker/ci-runner
   cp .env.example .env
   # .env の RUNNER_TOKEN を取得したトークンに書き換える
   chmod 600 .env
   docker compose up -d --build
   docker compose logs -f ci-runner
   ```
   `Listening for Jobs` が出れば稼働完了です。登録後は `.env` から `RUNNER_TOKEN` を消しても `runner-config` ボリュームに認証情報が残ります。

## WSL2 での補足

- Docker Desktop を使う場合は **Settings → Resources → WSL Integration** で対象の Ubuntu ディストリビューションを有効にし、上記のコマンドは **WSL2 の Ubuntu シェル内**から実行してください。
- Windows のスリープ中はジョブがキューに積まれ、復帰後に自動消化されます。24 時間回したい場合は Linux VPS（Ubuntu 24.04・2 vCPU / 4 GB RAM 以上推奨）での常駐が快適です。

## 並列数と `postgres:18` ポートについての注意

- `ci.yml` の `go` ジョブは `services.postgres` を `5432:5432` で公開します。1 台のホストにランナーを 1 インスタンス置く構成なら衝突しません。複数インスタンスを同居させる場合は `ci.yml` のポート指定を動的割り当てに変更してください。

## ランナーの停止・更新

```bash
# 停止
docker compose down

# actions/runner バージョン更新時（ボリュームを作り直して再登録）
docker compose down -v
docker compose up -d --build
```
