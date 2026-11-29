-- 拾う・読む（API-04、docs/db.md §4.2）。internal/drop/read.go が使う
-- PostGIS の関数は extensions スキーマにあるので、スキーマを付けて書く。
-- sqlc は PostGIS の関数の型を知らないので、引数と戻り値にキャストを付ける。
-- 投稿者の ID（author_id）と正確な位置（location）は、列として返さない（レスポンスに含めないため）。
-- is_reported は、その利用者が通報済みか（通報の status は問わない。同じ人は 2 回通報できないため。FE-19）。

-- name: GetCatchableDrop :one
-- 拾える状態（表示中で、寿命が残っている）の Drop の中身と、今の位置から拾える範囲にあるかを返す。
-- 行がなければ、寿命が尽きた・非表示・存在しない（区別しない）。
-- 範囲は、正確な位置（location）との距離が 25m ＋ 誤差 以内か（docs/db.md §4.1 の 4）。ぼかした位置では測らない。
-- 時刻は Go から渡す（トランザクションの中では now() が変わらないため）。
-- for share で行を共有ロックし、拾う間に期限切れの削除（pg_cron）と競合しないようにする。
select
  id,
  display_name,
  body_text,
  image_path,
  audio_path,
  audio_duration_ms,
  expires_at,
  (author_id = sqlc.arg(user_id))::bool as is_mine,
  exists (
    select 1 from public.reports r
    where r.drop_id = sqlc.arg(drop_id) and r.reporter_id = sqlc.arg(user_id)
  )::bool as is_reported,
  extensions.st_dwithin(
    location,
    extensions.st_setsrid(extensions.st_makepoint(sqlc.arg(lng)::float8, sqlc.arg(lat)::float8), 4326)::extensions.geography,
    25 + sqlc.arg(accuracy_m)::float8
  )::bool as in_range
from public.drops
where id = sqlc.arg(drop_id)
  and status = 'active'
  and expires_at > sqlc.arg(now)::timestamptz
for share;

-- name: InsertCatch :exec
-- 拾った記録を書く。すでに拾っていれば何もしない（もう一度拾っても結果は変わらない）。
insert into public.catches (user_id, drop_id)
values (sqlc.arg(user_id), sqlc.arg(drop_id))
on conflict (user_id, drop_id) do nothing;

-- name: GetReadableDrop :one
-- 読める Drop（拾った他人の Drop か、自分の Drop）の中身を返す。位置は使わない（一度拾えば、離れていても読める）。
-- 行がなければ、拾っていない他人の Drop・寿命が尽きた・非表示・存在しない（区別しない）。
-- 非表示の自分の Drop を投稿者本人に見せるかは未決（docs/api/v1/drops.md）。決まるまでは、本人にも返さない。
-- 時刻は Go から渡す（GetCatchableDrop と同じ）。読むだけなので、トランザクションと行のロックは要らない。
select
  d.id,
  d.display_name,
  d.body_text,
  d.image_path,
  d.audio_path,
  d.audio_duration_ms,
  d.expires_at,
  (d.author_id = sqlc.arg(user_id))::bool as is_mine,
  exists (
    select 1 from public.reports r
    where r.drop_id = sqlc.arg(drop_id) and r.reporter_id = sqlc.arg(user_id)
  )::bool as is_reported
from public.drops d
where d.id = sqlc.arg(drop_id)
  and d.status = 'active'
  and d.expires_at > sqlc.arg(now)::timestamptz
  and (
    d.author_id = sqlc.arg(user_id)
    or exists (
      select 1 from public.catches c
      where c.user_id = sqlc.arg(user_id) and c.drop_id = d.id
    )
  );
