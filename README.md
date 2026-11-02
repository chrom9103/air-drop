# AirDrop

青山学院大学 相模原キャンパスの中だけで使える、時間限定の「その場に置いていく」SNSです。
現在地から25m以内にDropを置き、近くにいる人だけが拾って読めます。Dropは24時間で消え、O2（いいね）を受けるたびに寿命が3時間延びます。

> [!NOTE]
> 一般公開しないため、アプリ名は「AirDrop」のままとしています（将来一般公開する場合は改名します）。

---

## 構成

```text
/
├─ frontend/        Next.js（App Router / TypeScript / Tailwind v4）
├─ backend/         Go（chi ＋ Huma ＋ sqlc）
│   ├─ cmd/api/      エントリーポイント
│   ├─ internal/     ハンドラー、認証、位置の確認など
│   └─ queries/      sqlc用のSQL
├─ supabase/        マイグレーション、シードのSQL
├─ docs/            要件定義書、決定の記録など
└─ .github/         CI、PR・Issueテンプレート
```

| 領域 | 技術 | 動かす場所 |
| :--- | :--- | :--- |
| フロント | Next.js、MapLibre GL JS ＋ OpenFreeMap | Cloudflare（OpenNext） |
| API | Go ＋ chi ＋ Huma、pgx ＋ sqlc | Cloud Run |
| DB・認証・ファイル | Supabase（Postgres ＋ PostGIS ＋ pg\_cron、Auth（Discordログイン）、Realtime、Storage） | Supabase |

詳しくは [docs/requirements.md](docs/requirements.md#4-システム構成) を参照してください。

---

## ドキュメント

仕様書は [docs/](docs/README.md) にあります。

- [要件・ルール](docs/requirements.md)
- [画面](docs/pages/README.md)
- [API](docs/api/README.md)
- [DB](docs/db.md)
- [開発計画](docs/development-plan.md)

開発の決まり（検証コマンド、ブランチ名、コミット、やってはいけないこと）は [AGENTS.md](AGENTS.md) にまとめています。

---

## 開発の始め方

### 前提

- Docker（Docker Compose v2 を含む）
- 開発用Supabase（クラウド）の接続情報。ローカルにはSupabaseを立てません

### 一括起動（backend・frontend）

backendとfrontendを `docker-compose.yaml` で起動し、開発用Supabaseに `.env` の値でつなぎます。

```sh
cp .env.example .env   # 開発用Supabaseの値を入れる（.env はコミットしない）
docker compose up --build
```

| 対象 | URL |
| :--- | :--- |
| フロント | http://localhost:3000 |
| API | http://localhost:8080（死活監視は `/health`） |

| 目的 | コマンド |
| :--- | :--- |
| 停止 | `docker compose down` |
| ソースの変更を自動で反映して起動 | `docker compose up --build --watch`（frontendのソースはコンテナへ同期し、backendのソースやfrontendの依存を変えるとイメージを作り直す） |

マイグレーションとシードは、開発用Supabaseのダッシュボードで手動で適用します（[docs/db.md](docs/db.md#5-マイグレーション)）。

### 個別に起動する

```sh
cd frontend && npm ci && npm run dev   # フロントだけ
cd backend && go run ./cmd/api         # APIだけ
```

---

## 進め方

- タスクは [開発計画](docs/development-plan.md#4-タスク一覧) のIDごとにIssueを作り、タイトルの先頭にIDを付けます（例：`[API-04] 拾う・読む`）。
- `main` へは直接pushせず、作業ブランチからPRを出します。
