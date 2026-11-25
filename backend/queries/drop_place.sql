-- 置く（API-03、docs/db.md §4.6）。internal/drop/place.go が使う
-- PostGIS の関数は extensions スキーマにあるので、スキーマを付けて書く。
-- sqlc は PostGIS の関数の型を知らないので、引数と戻り値にキャストを付ける。
-- 投稿者の ID（author_id）と正確な位置（location）は、返さない（レスポンスに含めないため）。

-- name: InsertDrop :one
-- Drop を1件作り、ID と寿命が尽きる時刻を返す。位置の確認（location.Verify）の後、同じトランザクションの中で呼ぶ。
-- location には送られてきた位置を、display_location にはぼかした位置（location.Blurrer）を入れる。
-- 寿命（expires_at）は Go から渡す（トランザクションの中では now() が変わらないため。GetCatchableDrop と同じ）。
-- drop_markers の行は、drops のトリガーが作る。
insert into public.drops (
  author_id,
  display_name,
  location,
  display_location,
  body_text,
  image_path,
  audio_path,
  audio_duration_ms,
  expires_at
)
values (
  sqlc.arg(author_id),
  sqlc.arg(display_name),
  extensions.st_setsrid(extensions.st_makepoint(sqlc.arg(lng)::float8, sqlc.arg(lat)::float8), 4326)::extensions.geography,
  extensions.st_setsrid(extensions.st_makepoint(sqlc.arg(display_lng)::float8, sqlc.arg(display_lat)::float8), 4326)::extensions.geography,
  sqlc.narg(body_text),
  sqlc.narg(image_path),
  sqlc.narg(audio_path),
  sqlc.narg(audio_duration_ms),
  sqlc.arg(expires_at)::timestamptz
)
returning id, expires_at;
