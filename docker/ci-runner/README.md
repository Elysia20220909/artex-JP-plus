# セルフホスト GitHub Actions ランナー（自宅 WSL2 / Linux VPS）

GitHub Actions の共有ランナー無料枠に縛られず、`artex-JP-plus`（private リポジトリ）の全 4 ワークフロー（`ci` / `runner-isolation` / `detections` / `release`）を自宅 PC（WSL2）または Linux VPS の Docker 上で動かす構成です。

## 安全策（プライベートリポジトリ専用）

- `entrypoint.sh` は起動時に GitHub API で対象リポジトリの公開状態を確認し、**公開リポジトリ（`private: false`）だった場合は起動を自動拒否（fail-closed）** します（意図的に許可する場合のみ `ALLOW_PUBLIC_REPO=true`）。
- 公開リポジトリで第三者の未信頼 PR を回す場合は、Docker ランナーではなくエフェメラル VM（Firecracker / Kata 等）を使ってください。

## 2 つの起動モード

| 構成ファイル | Docker 実行方式 | ホスト `docker.sock` | 特徴 |
|---|---|---|---|
| `docker-compose.yml` | ホスト Docker 共有（DooD） | マウントする | 最速・イメージキャッシュ共有・WSL2 で手軽 |
| `docker-compose.dind.yml` | 専用 `docker:28-dind` サイドカー | **マウントしない** | ホストの他コンテナ・ボリュームと隔離・複数並列も完全分離 |

## 起動手順（モード A: `docker-compose.yml` / ホスト Docker 共有）

1. **ホスト側の作業ディレクトリを作成**（コンテナ内と**同じ絶対パス**にする必要があります）:
   ```bash
   sudo mkdir -p /var/lib/artex-runner/_work
   sudo chmod 0777 /var/lib/artex-runner/_work
   ```
2. **`.env` を作成して起動**:
   ```bash
   cd docker/ci-runner
   cp .env.example .env
   # .env の RUNNER_TOKEN に GitHub Settings -> Actions -> Runners の登録トークンを設定
   chmod 600 .env
   docker compose up -d --build
   docker compose logs -f ci-runner
   ```

## 起動手順（モード B: `docker-compose.dind.yml` / ホスト `docker.sock` 非共有・推奨）

ホスト側に `_work` ディレクトリを作る必要はありません（名前付きボリュームを `dind` と `ci-runner` で共有します）。

```bash
cd docker/ci-runner
cp .env.example .env
# .env の RUNNER_TOKEN を設定
chmod 600 .env
docker compose -f docker-compose.dind.yml up -d --build
docker compose -f docker-compose.dind.yml logs -f ci-runner
```

## 複数ランナーでの並列消化（35 PR などの一括検証向け）

`ci.yml` の `services.postgres` は **動的ポート（`5432/tcp` + `PGPORT`）** に変更済みのため、1 台のホストに複数ランナーを常駐させても `5432` ポートは競合しません。DinD モードならプロジェクト名とランナー名を分けるだけでそのまま増やせます：

```bash
RUNNER_NAME=artex-runner-1 docker compose -p artex-ci-1 -f docker-compose.dind.yml up -d --build
RUNNER_NAME=artex-runner-2 docker compose -p artex-ci-2 -f docker-compose.dind.yml up -d --build
```

※ 1 ランナーあたり 2 vCPU / 4 GB RAM を目安にしてください（自宅 PC や 4 vCPU / 8 GB VPS なら 2 並列が快適です）。

## WSL2 での補足

- Docker Desktop を使う場合は **Settings → Resources → WSL Integration** で対象 Ubuntu を有効にし、上記コマンドは **WSL2 の Ubuntu シェル内**から実行してください。

## 停止・更新

```bash
# 停止（DinD モードなら -f docker-compose.dind.yml を付ける）
docker compose down

# actions/runner 更新時（ボリュームを作り直して再登録）
docker compose down -v
docker compose up -d --build
```
