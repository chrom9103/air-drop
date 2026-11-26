-- 自分の Drop（API-06、docs/api/v1/me.md の GET /v1/me/drops）。internal/drop/mine.go が使う
-- PostGIS の関数は extensions スキーマにあるので、スキーマを付けて書く。
-- sqlc は PostGIS の関数の型を知らないので、引数と戻り値にキャストを付ける。
-- 投稿者の ID（author_id）と正確な位置（location）は、列として返さない（レスポンスに含めないため）。

-- name: ListMyDrops :many
-- 利用者が置いた Drop のうち、表示中で寿命が残っているものを、残り寿命が短い順に返す。非表示になったものは返さない（D1 に出さない）。
-- 列と並びは ListCatches（drop_catches.sql）と同じにする（一覧の項目の形が同じため）。
-- in_range は、正確な位置（location）との距離が 25m ＋ 誤差 以内か。
-- クエリで位置を渡さなかったときも引数は要るので、Go は 0 を渡し、結果を使わない（in_range は null にする）。
-- 時刻は Go から渡す（drop_read.sql と同じ）。読むだけなので、トランザクションと行のロックは要らない。
select
  d.id,
  d.display_name,
  d.body_text,
  (d.image_path is not null)::bool as has_image,
  (d.audio_path is not null)::bool as has_audio,
  d.expires_at,
  extensions.st_y(d.display_location::extensions.geometry)::float8 as display_lat,
  extensions.st_x(d.display_location::extensions.geometry)::float8 as display_lng,
  extensions.st_dwithin(
    d.location,
    extensions.st_setsrid(extensions.st_makepoint(sqlc.arg(lng)::float8, sqlc.arg(lat)::float8), 4326)::extensions.geography,
    25 + sqlc.arg(accuracy_m)::float8
  )::bool as in_range
from public.drops d
where d.author_id = sqlc.arg(user_id)
  and d.status = 'active'
  and d.expires_at > sqlc.arg(now)::timestamptz
order by d.expires_at, d.id;

-- name: DeleteMyDrop :one
-- 利用者が置いた、表示中で寿命が残っている Drop を消す（docs/api/v1/drops.md の DELETE /v1/drops/{id}）。
-- found は Drop の行があったか、deleted は消したか。found が true で deleted が false なら、消せない Drop
-- （他人の Drop、非表示になった自分の Drop、寿命が尽きた自分の Drop。403 forbidden）。found が false なら 404 not_found。
-- 確かめてから消すまでの間に状態が変わらないよう、行を for update でロックし、1つの文で行う。
-- drops の行を消すと、drop_markers・catches・o2_events・reports は連鎖で消え、画像・音声のパスは
-- トリガー（drops_enqueue_cleanup、DB-09）が storage_cleanup に入れる。時刻は Go から渡す。
-- delete の表に別名（x）を付けて列を修飾するのは、付けないと sqlc が列を判別できない（ambiguous になる）ため。
with target as (
  select d.id
  from public.drops d
  where d.id = sqlc.arg(drop_id)
  for update
),
deleted as (
  delete from public.drops x
  where x.id = sqlc.arg(drop_id)
    and x.author_id = sqlc.arg(user_id)
    and x.status = 'active'
    and x.expires_at > sqlc.arg(now)::timestamptz
  returning x.id
)
select
  exists(select 1 from target)::bool as found,
  exists(select 1 from deleted)::bool as deleted;
