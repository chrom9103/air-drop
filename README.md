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
├─ supabase/        マイグレーション、シード、ローカル設定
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

フロントエンドの初期画面は次の手順で起動できます。

```sh
cd frontend
npm ci
npm run dev
```

Supabase CLIによるローカル環境、`.env.example`、バックエンドを含む起動手順はS-07で用意します。

---

## 進め方

- タスクは [開発計画](docs/development-plan.md#4-タスク一覧) のIDごとにIssueを作り、タイトルの先頭にIDを付けます（例：`[API-04] 拾う・読む`）。
- `main` へは直接pushせず、作業ブランチからPRを出します。
