# DB 設計（PostgreSQL / Supabase）

本ドキュメントは、**AirDrop** で使用するデータベーススキーマ（テーブル、RLS、Realtime、主な処理）の公式仕様です。
マイグレーションはSQLファイルで管理し、開発用Supabaseのダッシュボードで手動で適用します（DEC-03。[5. マイグレーション](#5-マイグレーション)）。

---

## 1. 方針

Dropの中身と正確な位置は `drops` テーブルにだけ置き、Go以外からは読めないようにします。地図に出す光の粒は、ぼかした位置と寿命だけを持つ別のテーブル `drop_markers` に写し、これだけをRealtimeで配信します。

- Supabase Realtime（Postgres Changes）はビューを配信できないため、公開用の情報を別テーブルに分ける。`drop_markers` は `drops` のトリガーで自動更新する。
- 投稿者のID（`author_id`）は、自分のDrop（D1）の一覧と運営対応にだけ使い、APIの応答には含めない。画面に出すのは、投稿時に決まる表示名（`display_name`）だけ。
- O2タンクは「最後にO2を送った時刻」だけを持ち、満タンかどうかは計算で求める。定期的にタンクを貯める処理は不要。
- 光の粒の大きさ（4段階）は、フロントが `expires_at` から計算する。O2の回数はどこにも表示しない。
- 位置は `geography(Point, 4326)` で持ち、距離をメートルで判定する。sqlcは `geography` 型をそのまま扱えないので、取り出すときは `ST_Y()` と `ST_X()` で緯度と経度に分ける。
- アカウントを削除すると、`auth.users` からの連鎖削除で、その人のデータがすべて消える。

---

## 2. テーブル定義

テーブルは9つです。すべて `public` スキーマに置き、ユーザーはSupabaseの `auth.users` を起点にします。

### テーブルの関係

```mermaid
erDiagram
  auth_users ||--|| profiles : "id"
  profiles ||--o{ drops : "author_id"
  profiles ||--o{ catches : "user_id"
  profiles ||--o{ o2_events : "user_id"
  profiles ||--o{ reports : "reporter_id"
  profiles ||--o{ reports : "reviewed_by"
  profiles ||--o| user_last_positions : "user_id"
  drops ||--o| drop_markers : "drop_id"
  drops ||--o{ catches : "drop_id"
  drops ||--o{ o2_events : "drop_id"
  drops ||--o{ reports : "drop_id"
  campus {
    smallint id PK
    text name
    geography boundary
  }
  storage_cleanup {
    bigint id PK
    text path
    timestamptz enqueued_at
  }
```

`auth_users` はSupabaseの `auth.users` です。`campus` と `storage_cleanup` は他のテーブルと外部キーでつながりません。`drops` を削除すると、ぶら下がるテーブルの行は連鎖で消え、画像と音声のパスだけが `storage_cleanup` に残ります。

### profiles（利用者）

| 列                     | 型          | 制約・説明                                                                    |
| :--------------------- | :---------- | :---------------------------------------------------------------------------- |
| `id`                   | uuid        | PK。`auth.users(id)` を参照し、削除時は連鎖削除                               |
| `role`                 | text        | `user` または `admin`。既定値 `user`                                          |
| `nickname`             | text        | ニックネーム。前後の空白を除いて1〜16字。他の人と同じ名前も許す。NULL＝未設定 |
| `o2_last_used_at`      | timestamptz | 最後にO2を送った時刻。NULL＝未使用（満タン）                                  |
| `guidelines_agreed_at` | timestamptz | A4でガイドラインに同意した時刻。NULLならA4を表示する                          |
| `suspended_at`         | timestamptz | 投稿停止にした時刻（F2、第2段階）。NULL＝通常                                 |
| `created_at`           | timestamptz | 既定値 `now()`                                                                |

タンクの水位は `LEAST(1, (now() - o2_last_used_at) / 1時間)` で計算し、100%のときだけ送れます。ログイン時に行がなければ、Goが作成します。作成直後のニックネームは空で、A4で設定するまではDropを置けません。

### drops（Drop本体。Goだけが読み書き）

| 列                  | 型                     | 制約・説明                                                                                                                                                          |
| :------------------ | :--------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `id`                | uuid                   | PK。既定値 `gen_random_uuid()`                                                                                                                                      |
| `author_id`         | uuid                   | `profiles(id)` を参照。NOT NULL。削除時は連鎖削除。**APIの応答には出さない**                                                                                        |
| `display_name`      | text                   | 画面に出す表示名。投稿時にハンドルネームが入力されていればそれを、なければその時点の `profiles.nickname` を写す。NOT NULL。後からニックネームを変えても書き換えない |
| `location`          | geography(Point, 4326) | 正確な位置。NOT NULL。GiSTインデックス                                                                                                                              |
| `display_location`  | geography(Point, 4326) | 地図に出すぼかした位置。投稿時にGoが計算する（[§4.6](#46-ぼかした位置の計算go側)）。NOT NULL                                                                        |
| `body_text`         | text                   | 140字以内（`char_length(body_text) <= 140`）                                                                                                                        |
| `image_path`        | text                   | Storage上の画像のパス（バケット `drops` 内の `<user_id>/<uuid>.<拡張子>`）                                                                                          |
| `audio_path`        | text                   | Storage上の音声のパス（バケット `drops` 内の `<user_id>/<uuid>.<拡張子>`）                                                                                          |
| `audio_duration_ms` | integer                | 15000以下。`audio_path` があるときは必須                                                                                                                            |
| `status`            | text                   | `active`、`hidden`（通報などで非表示）のどちらか。既定値 `active`。NOT NULL                                                                                         |
| `hidden_at`         | timestamptz            | 非表示にした時刻                                                                                                                                                    |
| `created_at`        | timestamptz            | 既定値 `now()`。NOT NULL                                                                                                                                            |
| `expires_at`        | timestamptz            | 寿命が尽きる時刻。既定値 `now() + 24時間`。NOT NULL                                                                                                                 |

- 制約：`body_text`、`image_path`、`audio_path` はNULLでない場合に空文字を許さない（`body_text` は空白だけの文字列も許さない）。
- インデックス：`location`（GiST）、`author_id`、`expires_at`。
- 寿命の上限（残り7日）は列の制約ではなく、O2を送る処理の中で `LEAST()` を使って守る（[§4.3](#43-o2を送る1トランザクション)）。

### drop\_markers（地図の光の粒。Realtimeで配信）

| 列           | 型               | 制約・説明                                 |
| :----------- | :--------------- | :----------------------------------------- |
| `drop_id`    | uuid             | PK。`drops(id)` を参照し、削除時は連鎖削除 |
| `lat`        | double precision | ぼかした位置の緯度                         |
| `lng`        | double precision | ぼかした位置の経度                         |
| `expires_at` | timestamptz      | 光の粒の大きさを決めるために使う           |

- `drops` のトリガーで管理する。投稿時に追加、O2で `expires_at` が変わったら更新、`hidden` になったら削除する。
- リアルタイム配信を素直にするため、位置は `geography` ではなく数値で持つ。

### catches（拾った記録。D2の元）

| 列          | 型          | 制約・説明                      |
| :---------- | :---------- | :------------------------------ |
| `user_id`   | uuid        | `profiles(id)` を参照。連鎖削除 |
| `drop_id`   | uuid        | `drops(id)` を参照。連鎖削除    |
| `caught_at` | timestamptz | 既定値 `now()`                  |

- PKは `(user_id, drop_id)`。同じDropを何度拾っても1件だけ。
- Dropが削除されると拾った記録も消えるので、D2から自動で消える。

### o2\_events（O2を送った記録）

| 列              | 型          | 制約・説明                                                   |
| :-------------- | :---------- | :----------------------------------------------------------- |
| `id`            | bigint      | PK（identity）                                               |
| `user_id`       | uuid        | `profiles(id)` を参照。連鎖削除                              |
| `drop_id`       | uuid        | `drops(id)` を参照。連鎖削除                                 |
| `added_seconds` | integer     | 実際に延びた秒数。7日の上限で切り捨てたときは10800未満になる |
| `sent_at`       | timestamptz | 既定値 `now()`                                               |

画面には使いません。不正の調査や利用状況の分析のために残します。同じDropに何度送ってもよいので、一意制約は付けません。

### reports（通報）

| 列            | 型          | 制約・説明                                                                                                                                                                                             |
| :------------ | :---------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`          | bigint      | PK（identity）                                                                                                                                                                                         |
| `drop_id`     | uuid        | `drops(id)` を参照。連鎖削除                                                                                                                                                                           |
| `reporter_id` | uuid        | `profiles(id)` を参照。連鎖削除                                                                                                                                                                        |
| `reason`      | text        | 理由の選択肢：`targets_person`・`personal_info`・`inappropriate_content`・`copyright_violation`・`spam`・`other`（DEC-07。`check` 制約 `reports_reason_valid` で限る。API-08-0。Go側の検証と合わせる） |
| `detail`      | text        | 任意の補足。500字以内                                                                                                                                                                                  |
| `status`      | text        | `open`、`dismissed`（問題なし）、`actioned`（非表示にした）。既定値 `open`                                                                                                                             |
| `reviewed_by` | uuid        | 対応した運営メンバー。`profiles(id)` を参照                                                                                                                                                            |
| `reviewed_at` | timestamptz | 対応した時刻                                                                                                                                                                                           |
| `created_at`  | timestamptz | 既定値 `now()`                                                                                                                                                                                         |

`(drop_id, reporter_id)` に一意制約を付け、同じ人が同じDropを何度も通報できないようにします。

### user\_last\_positions（直前の位置。偽装の検知用）

| 列            | 型                     | 制約・説明                          |
| :------------ | :--------------------- | :---------------------------------- |
| `user_id`     | uuid                   | PK。`profiles(id)` を参照。連鎖削除 |
| `location`    | geography(Point, 4326) | 直前に置く・拾う・O2を送った位置    |
| `accuracy_m`  | real                   | そのときの位置の誤差（m）           |
| `recorded_at` | timestamptz            | 記録した時刻                        |

1人1行だけで、履歴は残しません（行動の追跡に使われないようにするため）。前回との距離と時間から移動速度を計算し、不自然に速いときは操作を断ります。

### campus（キャンパスの範囲）

| 列         | 型                            | 制約・説明                                                                                                                      |
| :--------- | :---------------------------- | :------------------------------------------------------------------------------------------------------------------------------ |
| `id`       | smallint                      | PK                                                                                                                              |
| `name`     | text                          | 例：青山学院大学 相模原キャンパス                                                                                               |
| `boundary` | geography(MultiPolygon, 4326) | キャンパスの境界。データは `supabase/data/campus-boundary.geojson`（OpenStreetMapのway 72302039を、余白を付けずにそのまま使う） |

1行だけ登録します。置く・拾う・O2を送る前に、利用者の位置がこの範囲内かを `ST_Covers()` で確認します。

### storage\_cleanup（削除待ちのファイル）

| 列            | 型          | 制約・説明                                      |
| :------------ | :---------- | :---------------------------------------------- |
| `id`          | bigint      | PK（identity）                                  |
| `path`        | text        | Storage上のパス(バケット名を含まない)。NOT NULL |
| `enqueued_at` | timestamptz | 既定値 `now()。NOT NULL`                        |

DBの行を消してもStorageのファイルは残るため、`drops` を削除するときにトリガーで画像と音声のパスをここに入れます。GoのバッチがStorage APIでファイルを消し、行を削除します。

### Storage（バケット `drops`）

画像と音声は、Supabase Storageの非公開バケット `drops` に置きます。

- **非公開**：`public = false`。`storage.objects` にはポリシーを作らないので、クライアント（supabase-js）からは直接読み書きできません。アップロードと読み取りは、Goが発行する署名付きURLだけで行います。
- **パス**：`<user_id>/<uuid>.<拡張子>`（例：`6f1c.../a3b9....webp`）。先頭のフォルダは投稿者の利用者IDで、GoはDropを置くときに自分のフォルダのファイルかを確かめます。`drops.image_path`・`audio_path` と `storage_cleanup.path` には、バケット名を含まないこのパスを入れます。
- **サイズと形式**：画像はWebPかJPEGで1MBまで、音声はWebM（Opus）かMP4（AAC）で512KBまで（DEC-08）。Goが `POST /v1/uploads` で確認します（[uploads.md](./api/v1/uploads.md)）。バケットにも同じ制限を設定するかは、署名付きURLでのアップロードにも効くかを確かめてから決めます（未決）。

---

## 3. RLSとRealtime

すべてのテーブルでRLSを有効にし、クライアント（supabase-js）から読めるのは3つのテーブルだけにします。それ以外はポリシーを作らず、Goだけがサービス権限で読み書きします。

| テーブル                                 | クライアントからの参照                       | 書き込み                | Realtime   |
| :--------------------------------------- | :------------------------------------------- | :---------------------- | :--------- |
| `drop_markers`                           | ログイン済みなら全件（`expires_at > now()`） | 不可（トリガーのみ）    | 配信する   |
| `profiles`                               | 自分の行だけ（タンクの表示用）               | 不可（Goのみ）          | 配信しない |
| `campus`                                 | 全件（境界の表示用）                         | 不可                    | 配信しない |
| `drops`                                  | **不可**                                     | Goのみ                  | 配信しない |
| `catches`、`o2_events`、`reports`        | 不可                                         | Goのみ                  | 配信しない |
| `user_last_positions`、`storage_cleanup` | 不可                                         | Goのみ                  | 配信しない |
| Storage（`storage.objects`）             | 不可（ポリシーなし。署名付きURLのみ）        | 不可（署名付きURLのみ） | —          |

```sql
-- drops はRLSを有効にするだけでポリシーは作らない（＝クライアントからは全件拒否）
alter table drops enable row level security;

-- 光の粒はログイン済みの利用者に全件見せる
alter table drop_markers enable row level security;
create policy markers_select on drop_markers
  for select to authenticated
  using (expires_at > now());

-- 自分のprofilesだけ読める
alter table profiles enable row level security;
create policy profiles_select_own on profiles
  for select to authenticated
  using (id = auth.uid());

-- Realtimeで配信するのは drop_markers だけ
alter publication supabase_realtime add table drop_markers;
```

- Goはサービス権限で接続してRLSを素通りするので、「自分のDropだけ削除できる」などの権限チェックは必ずGo側で行う。
- `drop_markers` の削除（非表示や期限切れ）もRealtimeで届くので、フロントは受け取ったら光の粒を消す。寿命が尽きたときに削除が届くまでの数分の遅れは、フロントが `expires_at` を見て先に消すことで補う。
- ログイン前・ログイン後の利用者から `drops` などが読めないことは、CIの自動テストで確かめる（DB-11。`backend/internal/database/rls_test.go`）。あわせて、バケット `drops` が非公開で `storage.objects` にポリシーがないこと、Realtime で配信するのが `drop_markers` だけなこと、`public` にクライアントが RPC で呼べる関数（トリガー関数を除く）とビューがないことも確かめる（QA-03。`exposure_test.go`）。

---

## 4. 主な処理

置く・拾う・O2を送るの3つは、どれも「位置の確認」を先に通してからDBを更新します。以下のSQLはsqlcで使う想定の参考実装です。

### 4.1. 位置の確認（共通、Go側）

1. 位置の誤差（`accuracy_m`）が上限（案：50m）以下か。超えていれば断る（422 `low_accuracy`）。
2. `campus.boundary` の範囲内か（`ST_Covers()`）。外なら断る（422 `out_of_campus`）。
3. `user_last_positions` と比べて、移動速度が不自然でないか（案：秒速10m）。不自然なら断る（422 `position_rejected`）。通ったら位置を更新する。
4. Dropとの距離が `25m ＋ 誤差` 以内か（`ST_DWithin()`）。誤差の円がDropの25m圏と重なる、というUI仕様の判定をそのまま式にしたもの（遠ければ422 `out_of_range`）。

1〜3と位置の更新は、Goの `location.Checker.Verify`（`backend/internal/location`、SQLは `backend/queries/locations.sql`）で行います（BE-08）。4は各エンドポイントのSQLで行います。

位置の確認を通すのは、置く・拾う・O2を送るエンドポイントだけです。一覧（`GET /v1/me/drops`・`GET /v1/me/catches`）のクエリの位置は、`in_range`（4と同じ `25m ＋ 誤差` の判定）にだけ使い、1〜3は通さず、`user_last_positions` も更新しません。

- **移動速度の計算**：GPSのぶれで、立ち止まっていても動いたように見えるため、2点の距離から前回と今回の誤差を差し引いた距離で考える。速度 ＝ max(0, 2点の距離 − 前回の誤差 − 今回の誤差) ÷ 経過時間。差し引いて0なら通す。経過時間が0以下で、差し引いても動いているなら断る。
- **断ったときは位置を更新しない**：偽装した位置を繰り返し送られても、前回の正しい位置と比べ続けるため。誤差の上限・キャンパスの範囲で断ったときも更新しない。
- **後の判定で断ったときも位置の更新を取り消す**：位置の確認とエンドポイントの処理（拾う・O2を送る）は1トランザクションで行い、4の `out_of_range` などで断ったらロールバックして、位置の更新も取り消す。断られたリクエストを重ねて、位置だけを動かせないようにするため。
- **時刻はGoから渡す**：`recorded_at` にはGoの現在時刻を入れ、経過時間もGoで計算する（トランザクションの中ではSQLの `now()` が変わらないため。[backend.md](./backend.md#統合テスト)）。
- **トランザクションの中で呼ぶ**：その利用者の `profiles` の行を `for update` でロックし、同じ利用者の同時のリクエストを順番に処理する。`user_last_positions` の行は初めての位置ではまだないため、必ずある `profiles` の行をロックする。
- **しきい値**：設定値（`LOCATION_MAX_ACCURACY_M`・`LOCATION_MAX_SPEED_MPS`）にし、当面は仮の値（誤差50m、秒速10m）で作る。値はQA-01の実測結果からDEC-06で決める。
- **QA-01で確かめること**：次の2点は今の計算方法で起こりうるため、実測で問題になるかを確かめ、ひどければDEC-06で計算方法を見直す。
  - 誤差を差し引くため、経過時間が0でも「前回の誤差 ＋ 今回の誤差」（上限50mなら最大100m）までの移動は通り、位置が更新される。操作を成功させ続ければ、この移動を重ねられる。
  - 実際とずれた位置が小さい誤差で通ると、その位置と比べ続けるため、本当の位置からの操作がしばらく（ずれ ÷ 速度の上限の時間）`position_rejected` になる。

### 4.2. 拾う

位置の確認（§4.1 の1〜3）と同じトランザクションで行います（実装は `backend/queries/drop_read.sql`）。

```sql
-- 1. 拾える状態のDropを読み、範囲内かを確かめる（4）
-- name: GetCatchableDrop :one
select id, display_name, body_text, image_path, audio_path, audio_duration_ms, expires_at,
       (author_id = sqlc.arg(user_id))::bool as is_mine,
       st_dwithin(location, st_setsrid(st_makepoint(sqlc.arg(lng), sqlc.arg(lat)), 4326)::geography,
                  25 + sqlc.arg(accuracy_m))::bool as in_range
from drops
where id = sqlc.arg(drop_id)
  and status = 'active'
  and expires_at > sqlc.arg(now)
for share;
-- 行が返らなければ「寿命が尽きた・非表示・存在しない」（404）。in_range が false なら「範囲外」（422）。どちらもロールバック

-- 2. 拾った記録を書く（自分のDropでなければ）
-- name: InsertCatch :exec
insert into catches (user_id, drop_id) values (sqlc.arg(user_id), sqlc.arg(drop_id))
on conflict (user_id, drop_id) do nothing;
```

- 読み取りと記録を分けて、404 `not_found` と 422 `out_of_range` を区別します。
- 時刻は Go から渡します（§4.1。トランザクションの中では `now()` が変わらない）。
- `for share` で行を共有ロックし、拾う間に期限切れの削除（§4.5）と競合して、`catches` の外部キーで失敗しないようにします。
- すでに拾っていれば何もしません（もう一度拾っても結果は変わらない）。
- 自分のDropは `catches` に書き込みません（中身は返す）。D2（拾ったDrop）は他人のDropだけにし、自分のDropはD1と `GET /v1/drops/{id}` で読みます。
- コミットした後で、中身と署名付きURLを返します。

読む（`GET /v1/drops/{id}`）は、位置を使わず、次の問い合わせを1回だけ行います（トランザクションは張らない）。

```sql
-- name: GetReadableDrop :one
select id, display_name, body_text, image_path, audio_path, audio_duration_ms, expires_at,
       (author_id = sqlc.arg(user_id))::bool as is_mine
from drops d
where d.id = sqlc.arg(drop_id)
  and d.status = 'active'
  and d.expires_at > sqlc.arg(now)
  and (d.author_id = sqlc.arg(user_id)
       or exists (select 1 from catches c where c.user_id = sqlc.arg(user_id) and c.drop_id = d.id));
-- 行が返らなければ「拾っていない他人のDrop・寿命が尽きた・非表示・存在しない」（404。区別しない）
```

- 自分のDropは拾わなくても読めます。非表示の自分のDropは、本人にも404を返します（中身を見せない。[api/v1/drops.md](./api/v1/drops.md#get-v1dropsid)）。

### 4.3. O2を送る（1トランザクション）

```sql
-- 1. タンクが満タンか確認する。同時に2回送れないよう行ロックを取る
-- name: LockFullTank :one
select id from profiles
where id = $1
  and (o2_last_used_at is null or o2_last_used_at <= now() - interval '1 hour')
for update;
-- 行が返らなければ「タンクが満タンではない」で終了

-- 2. 25m以内の有効なDropの寿命を+3時間。残り7日で頭打ち
-- name: AddO2 :one
with target as (
  select id, expires_at as old_expires
  from drops
  where id = $1
    and status = 'active'
    and expires_at > now()
    and st_dwithin(location, st_setsrid(st_makepoint($2, $3), 4326)::geography, 25 + $4)
  for update
)
update drops d
set expires_at = least(t.old_expires + interval '3 hours', now() + interval '7 days')
from target t
where d.id = t.id
returning d.expires_at,
          extract(epoch from d.expires_at - t.old_expires)::int as added_seconds;
-- 行が返らなければ「範囲外または期限切れ」でロールバック

-- 3. タンクを空にして記録する
-- name: UseTank :exec
update profiles set o2_last_used_at = now() where id = $1;

-- name: InsertO2Event :exec
insert into o2_events (user_id, drop_id, added_seconds) values ($1, $2, $3);
```

送れるのは、拾った他人のDropと自分のDropだけです（`author_id` が自分か、`catches` に行があるか）。拾っていない他人のDropは404にし、存在も明かしません（`GetReadableDrop` と同じ条件）。O2を送っても、拾った記録は作りません。時刻は、上の参考実装の `now()` ではなく Go から渡します（§4.1）。

### 4.4. 光の粒の同期（トリガー）

```sql
create function sync_drop_marker() returns trigger
language plpgsql security definer as $$
begin
  if tg_op = 'INSERT' and new.status = 'active' then
    insert into drop_markers (drop_id, lat, lng, expires_at)
    values (new.id,
            st_y(new.display_location::geometry),
            st_x(new.display_location::geometry),
            new.expires_at);
  elsif tg_op = 'UPDATE' then
    if new.status <> 'active' then
      delete from drop_markers where drop_id = new.id;
    elsif old.status <> 'active' then
      -- 表示に戻った（DB-13）。非表示にしたときに消した粒を作り直す
      insert into drop_markers (drop_id, lat, lng, expires_at)
      values (new.id,
              st_y(new.display_location::geometry),
              st_x(new.display_location::geometry),
              new.expires_at)
      on conflict (drop_id) do update
        set lat = excluded.lat, lng = excluded.lng, expires_at = excluded.expires_at;
    elsif new.expires_at <> old.expires_at then
      update drop_markers set expires_at = new.expires_at where drop_id = new.id;
    end if;
  end if;
  return new;
end $$;

create trigger drops_sync_marker
after insert or update on drops
for each row execute function sync_drop_marker();
```

投稿したら粒を作り、O2で寿命が変わったら粒の寿命も変え、非表示（`hidden`）になったら粒を消します。非表示から表示（`active`）に戻ったら、ぼかした位置と今の寿命で粒を作り直します（DB-13。管理者が、通報で自動で非表示になった Drop を「問題なし」にしたとき。[api/v1/admin.md](./api/v1/admin.md)）。戻すかどうか（寿命が残っているか）は Go が決めます。寿命が尽きた粒を作っても、RLS（`markers_select`）で見えず、期限切れの削除で消えます。

### 4.5. 期限切れの削除

```sql
-- Storageのファイルを削除待ちに入れる
-- security definer：Auth からの連鎖削除（アカウント削除）でも書けるよう、関数の所有者の権限で動かす（DB-14）
create function enqueue_storage_cleanup() returns trigger
language plpgsql security definer set search_path = '' as $$
begin
  insert into storage_cleanup (path)
  select p from unnest(array[old.image_path, old.audio_path]) as p
  where p is not null;
  return old;
end $$;

create trigger drops_enqueue_cleanup
after delete on drops
for each row execute function enqueue_storage_cleanup();

-- 5分ごとに期限切れを削除する（drop_markers、catches、o2_events、reportsは連鎖で消える）
select cron.schedule('expire-drops', '*/5 * * * *',
  $$delete from drops where expires_at <= now()$$);
```

非表示（`hidden`）のDropも、寿命が尽きれば同じように削除します。その通報の記録も連鎖で消え、運営の記録として写しは残しません（FE-20 で決定）。

アカウント削除（`DELETE /v1/me`）では、Supabase Auth が自分のロール（`supabase_auth_admin`）で `auth.users` を消し、その連鎖で `drops` が消えます。トリガー関数は呼んだロールの権限で動くので、`storage_cleanup` や `drop_markers` に書く関数（`enqueue_storage_cleanup`・`sync_drop_marker`）は `security definer` にし、`search_path` を空にして名前をスキーマ付きで書きます（DB-14。`drops` にトリガーを足すときも同じ。付け忘れは `backend/internal/database/trigger_test.go` が見つけます）。期限切れの削除（pg_cron）と Go からの削除は持ち主のロールで動きます。

`storage_cleanup` の処理はGoの管理用エンドポイント（`POST /internal/storage-cleanup`）で行います。Cloud Runは最小インスタンス数0で常駐しないため、GitHub Actionsの定期実行から呼び出します（Supabaseの停止防止pingと同じ仕組み）。

### 4.6. ぼかした位置の計算（Go側）

投稿時に、`location`（送られてきた位置）から `display_location` を計算します（BE-09）。

1. 方向 θ を 0〜360° から一様に選ぶ。
2. 距離 d を、最大の幅 R の円の中で一様になるように選ぶ（`d = R × √u`、u は 0〜1 の一様乱数）。最小は 0m。
3. `location` から方向 θ に d だけ動かした点を `display_location` にする。

- R は設定値（`LOCATION_BLUR_RADIUS_M`）にし、当面は仮の値（5m）で作る。値は QA-01 の実測結果から見直す。
- R の上限は 10m（`location.MaxBlurRadiusM`）。超えたら起動しない。理由は次のとおり。
  - 25m の円の中に見える光の粒は、`location` から最大 25m ＋ R だけ離れる。拾えるのは 25m ＋ 誤差 以内なので、「25mの円の中に見えるのに拾えない粒も出ない」（[requirements.md](./requirements.md#61-主な決定の経緯)）が必ず成り立つのは、R が誤差以下のとき。同じ節の試算の誤差 10m で成り立つよう、10m にする。
  - 光の粒の位置まで歩いたときの `location` との距離は R ＋ 実際の誤差なので、R が 10m なら、実際の誤差が報告された誤差を超えても 15m の余裕がある。
  - 仮の値 5m の2倍で、QA-01 の実測で広げる余地を残しつつ、単位の間違い（5000 など）を起動時に断る。
- 乱数は投稿ごとに選び直す。同じDropの `display_location` は、投稿後に変えない。
- 地図への表示は遅らせない（MVP）。トリガーで投稿と同時に `drop_markers` に写す（[§4.4](#44-光の粒の同期トリガー)）。
- 拾う・O2を送るときの距離の判定（[§4.1](#41-位置の確認共通go側)）は、`display_location` ではなく `location` で行う。

---

## 5. マイグレーション

マイグレーションはSQLファイルで管理し、開発用Supabaseのダッシュボード（SQLエディタ）で手動で適用します（DEC-03）。AuthWebAppと同じく、ローカルにはSupabaseを立てず、開発用Supabaseに直接つなぐためです。Supabase CLIは使いません。

- **ファイル**：`supabase/migrations/<timestamp>_<name>.sql` に手で作る。開発用のシードは `supabase/seed.sql` に置く。
- **前進だけ**：戻すためのマイグレーションは書かない。誤りは、直すマイグレーションを新しく足して直す。適用済みのファイルは書き換えない。
- **開発用Supabase**：ダッシュボードのSQLエディタで、ファイルを古い順に手で流す。シードも同じく手で流す。マイグレーションの確認、統合テスト（BE-07）、RLSのテスト（DB-11）も開発用Supabaseで行う。
- **sqlc**：スキーマとして `supabase/migrations/` を読む。マイグレーションを足したら、同じPRで `sqlc generate` をやり直し、生成コードの差分を含める。

---

## 6. 未決事項

- [x] `display_location` のぼかし方（投稿ごとにランダムな方向と距離にずらす。最大5mで、仮の値。[§4.6](#46-ぼかした位置の計算go側)）
- [x] 地図への表示を遅らせるか（遅らせない。MVP。リスクは [requirements.md](./requirements.md#62-リスク)）
- [ ] 位置の誤差の上限値（案：50m）と、移動速度のしきい値（案：秒速10m）。BE-08で仮の値のまま設定値にした。値はDEC-06で決める
- [x] 通報の理由の選択肢（`reports.reason`）と、自動で非表示にする件数（6種類の理由コードと未対応通報3件での自動非表示に確定。DEC-07。[requirements.md](./requirements.md#61-主な決定の経緯)）
- [x] 非表示のDropも期限切れで削除してよいか（削除してよい。通報の記録も連鎖で消え、写しは持たない。[§4.5](#45-期限切れの削除)）
- [ ] 投稿者が自分のDropを削除したとき、拾った人のD2からも消えてよいか（今の設計では消える）
- [x] 拾っていないDropにもO2を送れるか（送れない。拾った他人のDropと自分のDropだけ。[api/v1/drops.md](./api/v1/drops.md#post-v1dropsido2)）
- [x] Storageのバケット構成（非公開バケット `drops`、パスは `<user_id>/<uuid>.<拡張子>`。DB-10）
- [ ] sqlcが `auth.users` などSupabaseの管理するスキーマを解決できない場合の対処（sqlc専用に最小限の定義を置くか。DB-02で確かめる）
- [ ] どのマイグレーションを開発用Supabaseに適用済みかの記録方法（CLIを使わないため、自動では記録されない）
- [x] 本番のSupabaseへの適用方法：開発環境と本番環境を分けないので、本番用のSupabaseは作らない（開発用Supabaseへの手動の適用だけ）
