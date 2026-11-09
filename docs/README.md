# 要件定義書・仕様書インデックス (docs/)

本ディレクトリは、**AirDrop**（青山学院大学 相模原キャンパスの中だけで使える、時間限定の「その場に置いていく」SNS）の公式仕様書群です。
AI コーディングエージェントおよび開発者は、タスクの対象領域に応じて以下のドキュメントを参照・同期してください。

> [!NOTE]
> 本書の仕様は、特記のないかぎり依頼者と合意済みです。「未決」「案」と書いたものはまだ決まっていません。各ドキュメントの末尾に未決事項をまとめています。

---

## 1. ドキュメントマップ

| 開発領域 / タスク | 参照先ドキュメント | 主な内容 |
| :--- | :--- | :--- |
| **要件・ルール** | [requirements.md](./requirements.md) | 対象エリア、寿命とO2、表示ルール、25m判定、システム構成、守るべき決まり、決定の経緯、リスク |
| **画面・UI 要件** | [pages/README.md](./pages/README.md) | URL構成、全16画面の一覧（A1〜F2）、各画面の個別要件（`pages/**`）への案内 |
| **API 仕様** | [api/README.md](./api/README.md) | URLの方針、認証・認可、エラーコード、全18エンドポイント、リソース別仕様（`api/v1/*.md`）への案内 |
| **DB スキーマ** | [db.md](./db.md) | 9テーブル、RLS・Realtime、主な処理のSQL、トリガー、pg\_cron |
| **Frontend 基盤** | [frontend.md](./frontend.md) | Next.js の構成、主要機能、守るべき決まり、環境変数 |
| **Backend 基盤** | [backend.md](./backend.md) | Go（chi ＋ Huma ＋ sqlc）の構成、主要責務、環境変数 |
| **環境変数とシークレット** | [environment-variables.md](./environment-variables.md) | 環境変数の名前、ローカル・開発・本番での設定先、GitHub の Secrets・Variables |
| **ログ・エラー出力規約** | [logging-and-errors.md](./logging-and-errors.md) | 個人情報・位置情報の範囲、ログ／エラーレスポンス／画面表示に出してよい情報 |
| **開発計画** | [development-plan.md](./development-plan.md) | 84タスク、マイルストーン（M0〜M5）、依存関係、クリティカルパス |
| **ビジュアルデザイン** | [design/visual-design.md](./design/visual-design.md) | DEC-04 の決定事項と未決事項（配色、ロゴ、光の粒とO2タンクの見た目） |
| **ロゴ素材** | [assets/brand/](./assets/brand/) | マーク（グラデーション・単色）、アプリアイコンのSVG |

---

## 2. 用語

| 用語 | 意味 |
| :--- | :--- |
| **Drop** | 利用者がその場に置く投稿。テキスト140字以内・画像1枚・音声15秒以内（組み合わせ可）。寿命があり、尽きると消える |
| **光の粒** | 地図上に表示されるDrop。位置はぼかし、大きさと濃さは残り寿命で4段階に変わる |
| **置く** | 現在地にDropを投稿すること |
| **拾う** | 25m以内のDropを開くこと。拾ったDropは寿命が尽きるまで、離れていても読める |
| **O2** | SNSでいう「いいね」。Dropの寿命を＋3時間延ばす。回数は誰にも見せない |
| **O2タンク** | 1人1つ。1時間で0%から100%まで貯まり、100%のときに1回だけO2を送れる |
| **ニックネーム** | 利用者ごとの名前。A4で設定し、D3で変更できる |
| **ハンドルネーム** | Dropごとに任意で付ける一時的な名前。付けた場合はニックネームの代わりに表示する |
| **表示名（`display_name`）** | Dropに表示する名前。投稿時にハンドルネームかニックネームを写し、後から書き換えない |
| **25m圏・誤差の円** | 自分の誤差の円がDropの25m圏と重なれば「近くにいる」と判定する（[requirements.md](./requirements.md#33-25m判定と位置の誤差)） |

---

## 3. 仕様書の更新規約

コードを変更した際は、対応するドキュメントも同一 PR 内で必ず更新してください：

- **ルール・数値の変更**（寿命、O2、25m、誤差の上限など）: [requirements.md](./requirements.md) を更新し、影響する画面・API・DBの仕様書にも反映。
- **API の追加・変更**: [api/README.md](./api/README.md) の一覧と、対応する [api/v1/\<resource\>.md](./api/v1/) を更新。フロント用の型の再生成も同じ PR で行う。
- **DB スキーマの変更**: [db.md](./db.md) のテーブル定義・RLS・処理を更新。
- **画面・ルーティングの変更**: [pages/README.md](./pages/README.md) と該当する `pages/**` を更新。
- **環境変数の追加・変更**: `.env.example` を更新し、[environment-variables.md](./environment-variables.md) と [frontend.md](./frontend.md) / [backend.md](./backend.md) に反映。
- **未決事項が決まったとき**: 各ドキュメントの未決事項にチェックを付け、本文を確定した内容に書き換える。経緯が残したい決定は [requirements.md](./requirements.md#61-主な決定の経緯) に追記する。
- **開発計画の依存を変えたとき**: [development-plan.md](./development-plan.md) の表とフローチャートのソースを両方更新する。
