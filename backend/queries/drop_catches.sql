-- 拾った Drop の一覧（API-07、docs/api/v1/me.md の GET /v1/me/catches）。internal/drop/catches.go が使う
-- PostGIS の関数は extensions スキーマにあるので、スキーマを付けて書く。
-- sqlc は PostGIS の関数の型を知らないので、引数と戻り値にキャストを付ける。
-- 投稿者の ID（author_id）と正確な位置（location）は、列として返さない（レスポンスに含めないため）。

-- name: ListCatches :many
-- 利用者が拾った Drop のうち、表示中で寿命が残っているものを、残り寿命が短い順に返す。拾った後に非表示になったものは返さない。
-- 位置は、ぼかした位置（display_location）の緯度・経度だけを返す（drop_markers のトリガーと同じ取り出し方）。
-- in_range は、正確な位置（location）との距離が 25m ＋ 誤差 以内か（GetCatchableDrop と同じ判定）。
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
from public.catches c
join public.drops d on d.id = c.drop_id
where c.user_id = sqlc.arg(user_id)
  and d.status = 'active'
  and d.expires_at > sqlc.arg(now)::timestamptz
order by d.expires_at, d.id;
