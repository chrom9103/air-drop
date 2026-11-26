# 開発計画

本ドキュメントは、**AirDrop** を公開するまでのタスク・マイルストーン・依存関係をまとめた開発計画です。
仕様は [requirements.md](./requirements.md)・[pages/](./pages/README.md)・[api/](./api/README.md)・[db.md](./db.md) を参照してください。

---

## 1. 進め方

全部で90タスクを、6つのマイルストーン（M0〜M5）に分けて進めます。最初の目標は**M2「置いて拾える」**で、キャンパスで実際にDropを置き、別の人が拾える状態をできるだけ早く作ります。

### 1.1. リポジトリ構成（モノレポ）

```text
/
├─ frontend/        Next.js（App Router）
├─ backend/         Go（chi ＋ Huma ＋ sqlc）
│   ├─ cmd/api/      エントリーポイント
│   ├─ internal/     ハンドラー、認証、位置の確認など
│   └─ queries/      sqlc用のSQL
├─ supabase/        マイグレーション、シードのSQL
├─ docs/            要件定義書、決定の記録など
└─ .github/         CI、PR・Issueテンプレート
```

- フロント、バックエンド、DBを同じリポジトリに置き、APIを変えるときは型の再生成まで同じPRで行う。画面の実装は、対応するFEタスクで行ってよい。
- マイグレーションはSQLファイルで `supabase/migrations/` に置き、開発用Supabaseのダッシュボードで手動で適用する（DEC-03。[db.md](./db.md#5-マイグレーション)）。
- 共通のGoモジュール（AuthWebAppと共有する認証など）は、まず `backend/internal/` に作り、形が固まってから切り出す。

### 1.2. タスクの読み方

- **ID**：領域の頭文字＋番号。DEC＝決定、CON＝コンテンツ、S＝初期設定、OPS＝デプロイ・運用、DB＝データベース、BE＝バックエンドの基盤、API＝エンドポイント、FE＝フロント、QA＝テスト、REL＝公開。
- **PR**：そのタスクに必要なPRの目安。0はコードを書かない作業（話し合いや外部サービスの設定）。
- **依存**：そのタスクを始める前に終わっている必要があるタスク。依存のIssueがすべてクローズされたら着手できる。
- **M**：そのタスクが属するマイルストーン。依存が終わっていれば、先のマイルストーンのタスクに着手してかまわない。
- **状態・担当者**：この表には持たず、GitHubのIssueと[Projects](https://github.com/users/chrom9103/projects/3)で管理する。
- Issueはタスク1つにつき1つ作り、タイトルの先頭にIDを付ける（例：`[API-04] 拾う・読む`）。マイルストーンはIssueのMilestone（M0〜M5）にも設定する。
- APIタスクは、さらに子Issue（骨組みの `API-xx-0` と、エンドポイントごとの `API-xx-1`、`API-xx-2`…）に分ける（[4.4](#44-バックエンドタスク)）。子Issueはタスクの数（90）に含めない。

---

## 2. マイルストーン

| M | 完了の条件 |
| :--- | :--- |
| M0 開発の土台 | ローカルでフロント・バックエンドが動いて開発用Supabaseにつながり、PRごとにCIが通る |
| M1 DB・APIの土台 | 全テーブルとRLSができ、認証付きのAPIが開発環境（HTTPS）で動く |
| M2 置いて拾える | キャンパスでテキストのDropを置き、別の人が25m以内で拾って読める |
| M3 O2と一覧 | O2で寿命が延び、写真・音声を投稿でき、D1とD2が使える |
| M4 安全と運営 | 通報と管理画面、アカウント削除、すべての状態表示がある |
| M5 テストと公開 | 実地テストとセキュリティ確認を終え、公開する |

---

## 3. 依存関係のフローチャート

全タスクを1枚にすると線が絡んで読めないので、領域ごとに4枚に分けています。

- **矢印**：同じ領域の中の主な依存。矢印の先のタスクは、元のタスクが終わると着手できる。
- **箱の中の「＋」**：矢印以外に必要なタスク（他の領域のものを含む）。
- **青い箱**：M2までのクリティカルパス。丸い箱は、その図の起点になる他の領域のタスク。
- **枠**：枠から出る矢印は、枠の中のタスクがすべて終わると着手できることを表す。
- **濃いグレーの箱**：完了したタスク（GitHubのIssueがcompletedでクローズされたもの）。タスクを完了したら、図の箱にも `:::done` を付ける。
- 依存の正は下の各表の「依存」列です。表を変えたら、図のソースも更新してください。

決定・準備タスクの依存は3つだけなので、図にはしていません（DEC-01 → DEC-02、DEC-01 → DEC-04、DEC-07 → CON-01）。

### 3.1. 基盤・運用・テスト

```mermaid
flowchart LR
  classDef crit fill:#dbeafe,stroke:#2563eb,stroke-width:2px
  classDef done fill:#4b5563,stroke:#1f2937,color:#ffffff
  S01["S-01 リポジトリ初期化"]:::done --> S05["S-05 フロント雛形"]:::done & S06["S-06 バックエンド雛形"]:::done & S10["S-10 Gitleaks"]:::done
  S05 & S06 --> S07["S-07 ローカル開発環境<br/>＋S-02"]:::done
  S05 --> S08["S-08 フロントCI"]:::done
  S06 --> S09["S-09 バックエンドCI"]:::done
  S02["S-02 Supabase・Discord準備"]:::done & S03["S-03 GCP準備"]:::done --> OPS05["OPS-05 環境変数の整理"]:::done
  S03 & S06 & S09 --> OPS01["OPS-01 Cloud Runデプロイ"]:::done
  S04["S-04 Cloudflare準備"]:::done & S05 & S08 --> OPS02["OPS-02 Cloudflareデプロイ"]:::done
  S02 --> OPS03["OPS-03 マイグレーション自動適用<br/>（取りやめ）"]:::done
  OPS01 --> OPS04["OPS-04 定期実行<br/>＋API-11"]
  OPS01 & OPS02 & OPS03 --> OPS06["OPS-06 本番環境<br/>（取りやめ）"]:::done
  OPS02 --> QA01["QA-01 GPS実測<br/>＋FE-03"]
  QA01 --> DEC06["DEC-06 誤差・速度のしきい値"]
  QA02["QA-02 総合テスト<br/>＋M4のすべて"] & QA03["QA-03 セキュリティ確認<br/>＋DB-11, API-09"] --> REL01["REL-01 公開"]
```

### 3.2. DB

```mermaid
flowchart LR
  classDef crit fill:#dbeafe,stroke:#2563eb,stroke-width:2px
  classDef done fill:#4b5563,stroke:#1f2937,color:#ffffff
  DB01["DB-01 拡張機能"]:::done
  DB02["DB-02 profiles"]:::done
  DB03["DB-03 campus<br/>＋CON-02"]:::done
  DB04["DB-04 drops"]:::done
  DB05["DB-05 drop_markers"]:::done
  DB06["DB-06 catches・o2_events"]:::done
  DB07["DB-07 reports"]:::done
  DB08["DB-08 user_last_positions"]:::done
  DB09["DB-09 期限切れ削除"]:::done
  DB10["DB-10 Storageバケット"]:::done
  DB11["DB-11 RLSテスト"]:::done
  DB12["DB-12 シード"]
  DB13["DB-13 非表示から戻した光の粒"]
  DB14["DB-14 削除トリガーの権限"]
  S07(["S-07 ローカル開発環境"]):::done --> DB01 & DB10
  DB01 --> DB02 & DB03
  DB02 --> DB04 & DB08
  DB04 --> DB05 & DB06 & DB07 & DB09
  DB05 & DB06 & DB07 & DB08 --> DB11
  DB03 & DB05 & DB06 --> DB12
  DB05 --> DB13
  DB09 --> DB14
```

### 3.3. バックエンド

```mermaid
flowchart LR
  classDef crit fill:#dbeafe,stroke:#2563eb,stroke-width:2px
  classDef done fill:#4b5563,stroke:#1f2937,color:#ffffff
  BE01["BE-01 DB接続"]:::done
  BE02["BE-02 sqlc<br/>＋DB-02"]:::done
  BE03["BE-03 エラー形式"]:::done
  BE04["BE-04 認証ミドルウェア<br/>＋S-02"]:::done
  BE05["BE-05 CORS・レート制限"]:::done
  BE06["BE-06 OpenAPI・型生成<br/>＋S-05"]:::done
  BE07["BE-07 テスト基盤"]:::done
  BE08["BE-08 位置の確認<br/>＋DB-03, DB-08"]:::done
  BE09["BE-09 位置のぼかし<br/>＋DEC-05"]
  BE10["BE-10 Storage部品<br/>＋DB-10"]:::done
  subgraph APIBASE["APIの前に作る基盤"]
    BE11["BE-11 依存の受け渡し"]:::done
    BE12["BE-12 5xxと切断"]:::done
    BE13["BE-13 ハンドラーのテスト道具"]:::done
  end
  BE14["BE-14 管理者の確認"]:::done
  BE15["BE-15 Auth管理API部品"]:::done
  BE16["BE-16 内部APIの認証"]:::done
  API01["API-01 me・同意"]:::done
  API02["API-02 アップロードURL<br/>＋DEC-08"]:::done
  API03["API-03 置く<br/>＋DB-05"]:::crit
  API04["API-04 拾う・読む<br/>＋DB-06"]
  API05["API-05 O2"]
  API06["API-06 自分のDrop"]
  API07["API-07 拾ったDrop"]
  API08["API-08 通報<br/>＋DB-07, DEC-07"]
  API09["API-09 管理API<br/>＋DB-13"]
  API10["API-10 アカウント削除<br/>＋DB-14"]
  API11["API-11 ファイル掃除<br/>＋DB-09"]
  S06(["S-06 バックエンド雛形"]):::done --> BE01 & BE03 & BE05 & BE06
  BE01 --> BE02 & BE10
  BE02 & BE03 --> BE04
  BE02 --> BE07
  BE02 & BE07 --> BE08
  BE04 --> API01
  API01 & BE10 --> API02
  BE08 & BE10 --> BE11
  BE03 --> BE12
  BE04 & BE07 --> BE13
  BE04 --> BE14
  BE10 --> BE15
  S06 --> BE16
  API02 & BE08 & BE09 --> API03
  API01 & BE08 & BE10 --> API04
  APIBASE --> API03 & API04 & API10 & API11
  API04 --> API05 & API07 & API08
  API03 --> API06
  API08 & BE14 --> API09
  API01 & BE10 & BE15 --> API10
  BE10 & BE16 --> API11
```

### 3.4. フロントエンド

薄い灰色の箱はM3以降のタスクです。

```mermaid
flowchart LR
  classDef crit fill:#dbeafe,stroke:#2563eb,stroke-width:2px
  classDef done fill:#4b5563,stroke:#1f2937,color:#ffffff
  classDef later fill:#f8fafc,stroke:#94a3b8
  S05(["S-05 フロント雛形"]):::done --> FE01["FE-01 認証<br/>＋S-02"]:::done & FE03["FE-03 位置情報フック"]:::done & FE04["FE-04 UI基盤<br/>＋DEC-04"]:::done
  FE01 --> FE02["FE-02 APIクライアント<br/>＋BE-06"]:::done
  FE03 --> FE06["FE-06 地図の土台<br/>＋FE-04, DB-03"]
  FE06 --> FE07["FE-07 光の粒<br/>＋DB-05"]
  FE07 --> FE09["FE-09 拾う流れ B2〜B4<br/>＋API-04"]
  FE02 --> FE05["FE-05 初回画面 A1〜A4<br/>＋FE-01, 03, 04, API-01, CON-01"]
  FE02 --> FE11["FE-11 投稿フォーム<br/>＋FE-04, API-03"]:::crit
  FE02 --> FE08["FE-08 O2タンク<br/>＋FE-04, API-01"]:::later
  FE08 & FE09 --> FE10["FE-10 O2ボタン<br/>＋API-05"]:::later
  FE10 --> FE15["FE-15 自分のDrop画面<br/>＋API-06"]:::later & FE16["FE-16 拾ったDrop画面<br/>＋API-07"]:::later
  FE11 --> FE12["FE-12 写真<br/>＋API-02"]:::later & FE13["FE-13 音声<br/>＋API-02"]:::later
  FE11 --> FE14["FE-14 落とす演出<br/>＋FE-07"]:::later
  FE09 --> FE19["FE-19 通報画面<br/>＋API-08"]:::later
  FE05 --> FE17["FE-17 設定<br/>＋API-10"]:::later
  FE06 --> FE18["FE-18 状態表示<br/>＋FE-02"]:::later
  FE01 --> FE20["FE-20 管理画面<br/>＋API-09"]:::later
  FE04 --> FE21["FE-21 ガイドラインページ<br/>＋CON-01"]:::later
  FE09 & FE14 --> FE22["FE-22 拾う演出の仕上げ"]:::later
```

---

## 4. タスク一覧

### 4.1. 決定・準備タスク

コードを書く前に決めることと、運営が用意するものです。多くは他のタスクの前提になるので、開発と並行して早めに片付けます。

| ID | タスク | 内容 | PR | 依存 | M |
| :--- | :--- | :--- | :--- | :--- | :--- |
| DEC-01 | アプリ名を決める | 「AirDrop」のままとする（一般公開しないため） | 0 | — | M0 |
| DEC-02 | 公開するURLを決める | 独自ドメインは取得せず、フロントは `*.workers.dev`、APIは `*.run.app` の標準URLで公開する | 0 | DEC-01 | M0 |
| DEC-03 | マイグレーションの管理方法を決める | SQLファイルで管理し、開発用Supabaseのダッシュボードで手動適用する（当初はSupabase CLIとしたが、S-07で変更）。結論を `docs/` に記録 | 1 | — | M0 |
| DEC-04 | ビジュアルデザインを決める | 配色、ロゴ、光の粒とO2タンクの見た目 | 0〜1 | DEC-01 | M1 |
| DEC-05 | 位置のぼかし方を決める | `display_location` の計算方法と、表示を遅らせるか。投稿ごとにランダムな方向と距離（0〜5m、仮の値）にずらし、表示は遅らせない（MVP）。結論を `docs/` に記録 | 1 | — | M1 |
| DEC-06 | 誤差の上限と速度のしきい値を決める | QA-01の実測結果から決め、設定値を更新する | 1 | QA-01 | M3 |
| DEC-07 | 通報の理由と自動非表示の件数を決める | `reports.reason` の選択肢（6種類）と未対応通報3件での自動非表示を確定 | 0 | — | M1 |
| DEC-08 | 画像・音声の形式とサイズ上限を決める | 画像はWebP（書き出せないブラウザはJPEG）で1MB、音声はWebM（Opus）かMP4（AAC）で512KBとする。結論を [api/v1/uploads.md](./api/v1/uploads.md) に記録 | 1 | — | M1 |
| CON-01 | ガイドラインの文面を書く | A4と `/guidelines` で使う確定版文面（禁止事項・プライバシー注意点・通報と削除・免責事項）を `frontend/src/lib/guidelines/index.ts` に定義 | 1 | DEC-07 | M1 |
| CON-02 | キャンパスの境界データを作る | OpenStreetMapからGeoJSONを作り、運営が目視で確認 | 1 | — | M1 |

### 4.2. 基盤・運用タスク

リポジトリと外部サービスの準備、CI、デプロイです。SはほぼすべてM0で終わらせ、他の人が並行して作業できる状態を先に作ります。

| ID | タスク | 内容 | PR | 依存 | M |
| :--- | :--- | :--- | :--- | :--- | :--- |
| S-01 | リポジトリを初期化する | ディレクトリ構成、README、`.gitignore`、AGENTS.md、PR・Issueテンプレート、mainの保護 | 1 | — | M0 |
| S-02 | SupabaseとDiscordを準備する | 開発用プロジェクトの作成、Discord OAuthアプリの作成、Supabase AuthのDiscord設定。無料枠（2プロジェクト）のため、作成するアカウントを先に決める | 0 | — | M0 |
| S-03 | GCPを準備する | プロジェクト作成、Cloud RunとArtifact Registryの有効化、予算アラート | 0 | — | M0 |
| S-04 | Cloudflareを準備する | アカウントの作成、workers.devのサブドメイン（`<アカウント>.workers.dev`）の設定 | 0 | — | M0 |
| S-05 | フロントの雛形を作る | Next.js（App Router）、TypeScript、Tailwind v4、ESLint、Prettier | 1 | S-01 | M0 |
| S-06 | バックエンドの雛形を作る | Goモジュール、chi＋Huma、`/health`、設定の読み込み、個人情報を出さないロガー、Dockerfile | 2 | S-01 | M0 |
| S-07 | ローカル開発環境を作る | docker composeでフロント・バックエンドを起動し、開発用Supabaseに接続、`.env.example`、起動手順 | 1 | S-05, S-06, S-02 | M0 |
| S-08 | フロントのCIを作る | Lint、型チェック、ビルド | 1 | S-05 | M0 |
| S-09 | バックエンドのCIを作る | `go vet`、テスト、ビルド | 1 | S-06 | M0 |
| S-10 | 秘密情報の検出を入れる | Gitleaks（AuthWebAppと同じ設定） | 1 | S-01 | M0 |
| OPS-01 | APIをCloud Runにデプロイする | GitHub Actionsでイメージをビルドし、Workload Identity連携でデプロイ（開発と本番を分けず1つだけ）。最小インスタンス数0 | 2 | S-03, S-06, S-09 | M1 |
| OPS-02 | フロントをCloudflareにデプロイする | OpenNextでデプロイ（開発と本番を分けず1つだけ。導入前に公式ドキュメントで確認）。スマホの実機で位置情報を試すにはHTTPSが必要なので、早めに用意する | 1〜2 | S-04, S-05, S-08 | M1 |
| OPS-03 | マイグレーションの適用を自動化する | **取りやめ**：DEC-03の変更により、開発用Supabaseへはダッシュボードで手動適用する | 0 | DEC-03, S-02, DB-01 | M1 |
| OPS-04 | 定期実行を設定する | GitHub ActionsでSupabaseの停止防止pingと、`/internal/storage-cleanup` の呼び出し | 1 | API-11, OPS-01 | M4 |
| OPS-05 | 環境変数とシークレットを整理する | `.env.example` とGitHub Secretsの一覧を `docs/` に記録 | 1 | S-02, S-03 | M0 |
| OPS-06 | 本番環境を作る | **取りやめ**：開発環境と本番環境を分けず、OPS-01・OPS-02で作った1組で公開する | 0 | OPS-01, OPS-02, OPS-03 | M5 |

### 4.3. DBタスク

テーブルごとに1PRでマイグレーションを足していきます。内容は [db.md](./db.md) のとおりです。DB-04以降は互いに依存が少ないので、複数人で分担できます。

| ID | タスク | 内容 | PR | 依存 | M |
| :--- | :--- | :--- | :--- | :--- | :--- |
| DB-01 | 拡張機能を有効にする | PostGIS、pg\_cron | 1 | S-07 | M1 |
| DB-02 | profilesを作る | テーブル（ニックネームを含む）とRLS（自分の行だけ参照） | 1 | DB-01 | M1 |
| DB-03 | campusを作る | テーブル、RLS（全件参照）、境界データの投入 | 1〜2 | DB-01, CON-02 | M1 |
| DB-04 | dropsを作る | 投稿時の表示名（`display_name`）、制約、インデックス、RLS（ポリシーなし＝クライアントから読めない） | 1 | DB-02 | M1 |
| DB-05 | drop\_markersと同期トリガーを作る | テーブル、トリガー、RLS、Realtimeへの追加 | 1〜2 | DB-04 | M1 |
| DB-06 | catchesとo2\_eventsを作る | テーブルとRLS | 1 | DB-04 | M1 |
| DB-07 | reportsを作る | テーブル、一意制約、RLS | 1 | DB-04 | M1 |
| DB-08 | user\_last\_positionsを作る | テーブルとRLS | 1 | DB-02 | M1 |
| DB-09 | 期限切れの削除を作る | storage\_cleanup、削除トリガー、pg\_cronのジョブ | 1〜2 | DB-04 | M1 |
| DB-10 | Storageのバケットを作る | 非公開バケット、パスの命名規則 | 1 | S-07 | M1 |
| DB-11 | RLSの自動テストを作る | ログイン前・ログイン後の利用者から、dropsなどが読めないことをCIで確かめる | 1〜2 | DB-05, DB-06, DB-07, DB-08 | M1 |
| DB-12 | 開発用のシードを作る | テスト用の利用者と、キャンパス内のDrop数件 | 1 | DB-03, DB-05, DB-06 | M1 |
| DB-13 | 非表示から戻したDropの光の粒を作り直す | 同期トリガーで、`hidden` から `active` に戻ったら `drop_markers` に入れる（管理者が通報を問題なしにしたとき。API-09-2） | 1 | DB-05 | M4 |
| DB-14 | 削除のトリガーを、Authからの連鎖削除でも動くようにする | `enqueue_storage_cleanup` を `security definer` にする（アカウント削除で `storage_cleanup` への書き込みが断られていた。API-10-1） | 1 | DB-09 | M4 |

### 4.4. バックエンドタスク

先に共通の基盤（BE）を作り、その上にエンドポイント（API）を足します。エンドポイントの仕様は [api/README.md](./api/README.md)、SQLは [db.md](./db.md) のとおりです。各エンドポイントのPRには、統合テストとフロント用の型の再生成を含めます。画面の実装は、対応するFEタスクで行います。

#### 基盤（BE）

| ID | タスク | 内容 | PR | 依存 | M |
| :--- | :--- | :--- | :--- | :--- | :--- |
| BE-01 | DBに接続する | pgxの接続プール。Supavisor（トランザクションモード）用にプリペアドステートメントのキャッシュを無効化 | 1 | S-06 | M1 |
| BE-02 | sqlcを導入する | `sqlc.yaml`、生成コード、CIで生成漏れを検査 | 1 | BE-01, DB-02 | M1 |
| BE-03 | エラーの形式を作る | RFC 9457＋ `code`、エラーコードの定義 | 1 | S-06 | M1 |
| BE-04 | 認証ミドルウェアを作る | JWKSでのJWT検証、`sub` の取り出し、profilesの自動作成 | 2 | BE-02, BE-03, S-02 | M1 |
| BE-05 | CORSとレート制限を入れる | フロントのURL（オリジン）だけ許可、利用者ごとの上限 | 1 | S-06 | M1 |
| BE-06 | OpenAPIとFetchクライアントの生成をつなぐ | DB接続なしで `openapi.json` を出力し、OrvalでFetch関数と型を生成。CIで両方の生成差分を検査 | 1〜2 | S-05, S-06 | M1 |
| BE-07 | テストの基盤を作る | 開発用Supabaseに対する統合テスト、humatest、テスト用のJWT | 1〜2 | BE-02 | M1 |
| BE-08 | 位置の確認を作る | 誤差の上限、キャンパスの範囲、移動速度、user\_last\_positionsの更新。しきい値は設定値にし、当面は仮の値（誤差50m） | 2〜3 | BE-02, BE-07, DB-03, DB-08 | M1 |
| BE-09 | 位置のぼかしを作る | `display_location` の計算 | 1 | DEC-05 | M1 |
| BE-10 | Storageを扱う部品を作る | アップロード用・読み取り用の署名付きURL、ファイルの削除 | 1〜2 | BE-01, DB-10 | M1 |
| BE-11 | 依存の受け渡しをまとめる | `server.New`・`RegisterAll` が受け取る依存（DB、profiles、Storage、位置の確認など）を1つの構造体にまとめ、APIの骨組みで配線が1か所で済むようにする | 1 | BE-08, BE-10 | M2 |
| BE-12 | 5xxのログと切断の扱いを1か所にまとめる | 5xxの原因のログを、レスポンスを書き出すときに1回だけ出す。クライアントの切断を5xxとして記録しない（#154） | 1 | BE-03 | M2 |
| BE-13 | ハンドラーのテストの道具を作る | 同意済みの利用者でエンドポイントを呼ぶ humatest の準備。認証・同意・OpenAPIのレスポンスなど、全エンドポイントに共通の確認はまとめて1回だけ行う | 1 | BE-04, BE-07 | M2 |
| BE-14 | 管理者の確認を作る | `auth.Require` に管理者だけが使える条件を足し、一般の利用者は403にする | 1 | BE-04 | M4 |
| BE-15 | Supabase Authの管理APIの部品を作る | サービス権限のキーで利用者を削除する。偽のSupabaseでのテスト | 1 | BE-10 | M4 |
| BE-16 | 内部APIの認証を作る | `/internal/...` 用に、共有秘密鍵（`INTERNAL_API_SECRET`）の Bearer を確かめるミドルウェア | 1 | S-06 | M4 |

#### エンドポイント（API）

APIタスクは、次の子Issueに分けて進めます。「PR」の列は子Issueの数（骨組み＋エンドポイントの数）です。1つのPRに入れるエンドポイントは1つにし、学習者がエンドポイントの処理そのものに集中できるようにします。

1. **`API-xx-0` 骨組み**（メンターが担当）
   - エンドポイントの入出力の型と登録、仮のハンドラー（501を返す）、`server` への配線、`openapi.json` とフロントの型の生成。
   - 仕様書に「未決」「案」の値がないかを確かめ、あれば先にDECタスクで決める。
   - 子Issueごとに、通す受け入れテストの名前を書く。
   - 完了条件：`TestAPIxx_OpenAPI` と `TestAPIxx_Auth` が通る。
2. **`API-xx-1`、`API-xx-2`… エンドポイントごと**
   - 仮のハンドラーの中身、SQL（`backend/queries/`）とsqlcの生成、テスト。エンドポイントが1つのAPIは `API-xx-1` だけ。
   - 完了条件：その子Issueに書いた受け入れテスト（`backend/acceptance/`、[backend.md](./backend.md#apiの受け入れテスト)）が通る。
3. 親のAPIタスクは、子Issueがすべて閉じ、`go test -tags acceptance ./acceptance/ -run '^TestAPIxx_'` がすべて通ったら閉じる。

共通の基盤（ミドルウェア、エラーの変換、依存の受け渡し、テストの道具、Storage や Supabase の管理APIの部品など）が足りないときは、APIの子Issueでは直さず、BEタスクとして先に作ります。

| ID | タスク | 内容 | PR | 依存 | M |
| :--- | :--- | :--- | :--- | :--- | :--- |
| API-01 | 自分の状態・同意・ニックネーム | `GET /v1/me`、`POST /v1/me/guidelines-agreement`、未同意のときの403、`PATCH /v1/me`（ニックネーム） | 2 | BE-04 | M2 |
| API-02 | アップロードURLの発行 | `POST /v1/uploads`。形式とサイズの確認 | 1 | API-01, BE-10, DEC-08 | M2 |
| API-03 | Dropを置く | `POST /v1/drops`（ハンドルネームと表示名の保存を含む）、ニックネーム未設定のときの403 | 2 | API-02, BE-08, BE-09, BE-11, BE-12, BE-13, DB-05 | M2 |
| API-04 | 拾う・読む | `POST /v1/drops/{id}/catch`、`GET /v1/drops/{id}` | 3 | API-01, BE-08, BE-10, BE-11, BE-12, BE-13, DB-06 | M2 |
| API-05 | O2を送る | `POST /v1/drops/{id}/o2`。タンクの行ロックと7日の上限を含むトランザクション | 2 | API-04 | M3 |
| API-06 | 自分のDrop | `GET /v1/me/drops`、`DELETE /v1/drops/{id}` | 3 | API-03 | M3 |
| API-07 | 拾ったDrop | `GET /v1/me/catches`（`in_range` の判定を含む） | 2 | API-04 | M3 |
| API-08 | 通報 | `POST /v1/drops/{id}/reports` | 2 | API-04, DB-07, DEC-07 | M4 |
| API-09 | 管理用API | 通報一覧、対応、Dropの削除（管理者の確認は BE-14） | 4 | API-08, BE-14, DB-13 | M4 |
| API-10 | アカウント削除 | `DELETE /v1/me`。Supabaseの管理APIで利用者を削除し、ファイルも消す | 2 | API-01, BE-10, BE-11, BE-12, BE-13, BE-15, DB-14 | M4 |
| API-11 | ファイル掃除の内部API | `/internal/storage-cleanup`（共有秘密鍵の認証は BE-16） | 2 | BE-10, BE-11, BE-12, BE-13, BE-16, DB-09 | M4 |

### 4.5. フロントエンドタスク

画面番号（A1、B1など）は [pages/README.md](./pages/README.md) のとおりです。FE-01〜04とFE-06は、APIができる前から進められます。演出は最初は簡易版で作り、仕上げは別のタスクとして後から足します。

| ID | タスク | 内容 | PR | 依存 | M |
| :--- | :--- | :--- | :--- | :--- | :--- |
| FE-01 | Supabaseの認証をつなぐ | Supabaseクライアント、middleware、`/auth/callback`（AuthWebAppから流用） | 2 | S-02, S-05 | M1 |
| FE-02 | APIクライアントの共通処理を作る | BE-06で生成したFetch関数を使い、Bearerの付与と `code` から画面の文言への対応表を実装 | 1〜2 | BE-06, FE-01 | M1 |
| FE-03 | 位置情報のフックを作る | `watchPosition`、誤差、許可の状態 | 1 | S-05 | M1 |
| FE-04 | UIの基盤を作る | デザイントークン、シートとモーダルの部品、クエリと戻るボタンの連動 | 2〜3 | S-05, DEC-04 | M1 |
| FE-05 | 初回の画面を作る（A1〜A4） | ようこそ、ログイン、位置情報の説明と許可、ガイドラインへの同意とニックネームの設定 | 2〜3 | FE-01, FE-02, FE-03, FE-04, API-01, CON-01 | M2 |
| FE-06 | 地図の土台を作る（B1） | MapLibre（`ssr: false`）、OpenFreeMap、キャンパス外を白で薄くする表示、現在地・誤差の円・25mの円 | 2〜3 | FE-03, FE-04, DB-03 | M2 |
| FE-07 | 光の粒を表示する | drop\_markersの取得とRealtime購読、4段階の見た目、最低44pxのタップ範囲、期限切れの先消し | 2〜3 | FE-06, DB-05 | M2 |
| FE-08 | O2タンクを作る | 水位の表示、満タン時に光る演出 | 1 | FE-02, FE-04, API-01 | M3 |
| FE-09 | 拾う流れを作る（B2〜B4） | 範囲外のプレビュー、拾う演出（簡易）、Dropの中身 | 2〜3 | FE-07, API-04 | M2 |
| FE-10 | O2ボタンを作る | 4つの状態と理由の表示。B4・D1・D2で共通の部品にする | 1 | FE-08, FE-09, API-05 | M3 |
| FE-11 | 投稿フォームを作る（C1、テキスト） | 140字のカウンター、ハンドルネーム欄、プレビュー、送信、失敗時の再送信 | 1〜2 | FE-02, FE-04, API-03 | M2 |
| FE-12 | 写真を添付できるようにする | 撮影・選択、WebP（書き出せないブラウザはJPEG）への圧縮、署名付きURLへのアップロード | 1〜2 | FE-11, API-02 | M3 |
| FE-13 | 音声を添付できるようにする | 15秒の録音、再生、アップロード。iOS Safariでの録音形式を確認する | 1〜2 | FE-11, API-02 | M3 |
| FE-14 | 落とす演出を作る（C2） | 長押しが満ちたらカードがしずくになって落ち、応答を待って着地し、地図に光の粒が現れる（長押しと送信は FE-11） | 1 | FE-07, FE-11 | M3 |
| FE-15 | 自分のDropを作る（D1） | 一覧、非表示の表示、削除 | 1〜2 | FE-10, API-06 | M3 |
| FE-16 | 拾ったDropを作る（D2） | 一覧、25m以内かの表示、地図へ飛ぶ | 1〜2 | FE-10, API-07 | M3 |
| FE-17 | 設定を作る（D3） | ニックネームの変更、ログアウト、ガイドライン、アカウント削除 | 1 | FE-05, API-10 | M4 |
| FE-18 | 状態の表示を作る（E） | キャンパス外、位置情報の拒否、誤差が大きい、オフライン、非表示。置く（FE-11）・拾う（FE-09）で使っている、できない理由の判定（`frontend/src/lib/location/action-block.ts`）を、O2 にも広げ、地図の帯に移す | 2 | FE-02, FE-06 | M4 |
| FE-19 | 通報の画面を作る | B4からの通報。理由の選択と補足 | 1 | FE-09, API-08 | M4 |
| FE-20 | 管理画面を作る（`/admin`、F1） | middlewareでの保護、通報一覧、非表示・問題なし・削除 | 2 | FE-01, API-09 | M4 |
| FE-21 | ガイドラインのページを作る | `/guidelines` | 1 | FE-04, CON-01 | M4 |
| FE-22 | 拾う演出を仕上げる（B3） | 粒が開いて中身が出る演出。FE-14 と見た目をそろえる（FE-09 は簡易版） | 1 | FE-09, FE-14 | M3 |

### 4.6. テスト・公開タスク

各PRのテストとは別に、キャンパスでの実測と実地テストを行います。QA-01は後の設定値（DEC-06）を決めるので、M2のうちに済ませます。

| ID | タスク | 内容 | PR | 依存 | M |
| :--- | :--- | :--- | :--- | :--- | :--- |
| QA-01 | キャンパスでGPSを実測する | 誤差を表示するだけの簡易ページを作り、屋内・窓際・屋外で複数の端末で測る | 1 | FE-03, OPS-02 | M2 |
| QA-02 | キャンパスで総合テストをする | iOS SafariとAndroid Chromeで、複数人が置く・拾う・O2を送る・通報する。見つかった不具合はIssueにする | 0 | M4のすべて | M5 |
| QA-03 | セキュリティを確認する | supabase-jsからdropsが読めないこと、レスポンスに投稿者IDや正確な位置が含まれないこと、管理用APIが一般利用者から使えないこと | 0〜1 | DB-11, API-09 | M5 |
| REL-01 | 公開する | 運営メンバーに管理者権限を付け、通報対応の手順を `docs/` にまとめて公開 | 1 | QA-02, QA-03 | M5 |

---

## 5. クリティカルパスと並行作業

### 5.1. M2までのクリティカルパス

M2「置いて拾える」は、次の一本道が一番長くなります。この上のタスクが遅れると、全体が遅れます。

1. S-01 リポジトリの初期化
2. S-06 バックエンドの雛形（並行してS-05とDEC-03）
3. S-07 ローカル開発環境
4. DB-01 → DB-02 拡張機能とprofiles
5. BE-02 sqlc（並行してBE-01とBE-03）
6. BE-04 認証ミドルウェア
7. API-01 → API-02 → BE-11〜BE-13 → API-03 自分の状態、アップロード、APIの基盤の整理、Dropを置く
8. FE-11 投稿フォーム

拾う側（API-04 → FE-09）は、開発用のシード（DB-12）にDropが入っていれば、API-03を待たずに進められます。

### 5.2. 待ちを減らす工夫

- **APIの入出力の型を先にマージする**：Humaなら、中身が仮のハンドラーでも入出力の型を定義すればOpenAPIに出ます。各APIの骨組み（`API-xx-0`）を先にマージすれば、フロントは生成した型を使って画面を作り始められます。
- **決定タスクは開発と切り離す**：DECやCONはエンジニア以外のメンバーも担当できます。BE-08は仮のしきい値で先に作り、DEC-06で値だけ差し替えます。
- **HTTPSの開発環境を早めに用意する**：スマホの位置情報はHTTPSでないと使えないので、OPS-02をM1のうちに終わらせます。

### 5.3. 4人で分担する場合の例

| 担当 | M0〜M1 | M2以降 |
| :--- | :--- | :--- |
| A：基盤・運用 | S-01、S-02〜S-04、S-08〜S-10、OPS-01〜03、OPS-05 | QA-01、OPS-04、REL-01 |
| B：DB | DEC-03、S-07、DB-01〜DB-14 | API-06、API-07、API-08 |
| C：バックエンド | S-06、BE-01〜BE-16 | API-01〜API-05、API-09〜API-11 |
| D：フロント | S-05、FE-01〜FE-04 | FE-05以降（人が増えたら最初に分けるのはフロント） |
| 運営 | DEC-01、DEC-02、DEC-04〜DEC-08、CON-01、CON-02 | QA-02 |

フロントはタスク数が最も多い（21件）ので、M2以降はBやCの担当も一部を引き受けると偏りが減ります。

### 5.4. リスクが高いタスク

- **S-02**（完了）：Supabaseの無料枠は2プロジェクトまで。作成するアカウントが決まらないと、DBと認証の作業がすべて止まる。開発用プロジェクトを作成済み。
- **OPS-02**（完了）：OpenNextでのCloudflareへのデプロイは未検証だった。OPS-02でデプロイできるようにした（`.github/workflows/frontend-deploy.yaml`）。
- **FE-13**：iOS Safariの録音は、対応する形式に種類がある。WebM（Opus）で録音できるのはiOS 18.4からで、それより前はMP4（AAC）になる（DEC-08で両方を許可した）。実機で両方の形式を録音・再生できるか確かめる。
