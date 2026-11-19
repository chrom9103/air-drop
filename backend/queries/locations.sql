-- 位置の確認（BE-08、docs/db.md §4.1）
-- PostGIS の関数は extensions スキーマにあるので、スキーマを付けて書く。
-- sqlc は PostGIS の関数の型を知らないので、引数と戻り値にキャストを付ける。

-- name: IsInCampus :one
-- 位置がキャンパスの境界の中（境界の上を含む）かを返す。
select exists (
  select 1
  from public.campus
  where extensions.st_covers(
    boundary,
    extensions.st_setsrid(extensions.st_makepoint(sqlc.arg(lng)::float8, sqlc.arg(lat)::float8), 4326)::extensions.geography
  )
)::bool as in_campus;

-- name: LockProfileForLocation :one
-- 同じ利用者の同時のリクエストを順番に処理するため、profiles の行をロックする（トランザクションの中で呼ぶ）。
-- user_last_positions の行は初めての位置ではまだないため、必ずある profiles の行をロックする。
select id
from public.profiles
where id = sqlc.arg(user_id)
for update;

-- name: GetLastPosition :one
-- 前回の位置の誤差・時刻と、今回の位置までの距離（m）を返す。LockProfileForLocation の後に呼ぶ。
select
  accuracy_m,
  recorded_at,
  extensions.st_distance(
    location,
    extensions.st_setsrid(extensions.st_makepoint(sqlc.arg(lng)::float8, sqlc.arg(lat)::float8), 4326)::extensions.geography
  )::float8 as distance_m
from public.user_last_positions
where user_id = sqlc.arg(user_id);

-- name: UpsertLastPosition :exec
-- 今回の位置を記録する。1人1行だけで、履歴は残さない。
insert into public.user_last_positions (user_id, location, accuracy_m, recorded_at)
values (
  sqlc.arg(user_id),
  extensions.st_setsrid(extensions.st_makepoint(sqlc.arg(lng)::float8, sqlc.arg(lat)::float8), 4326)::extensions.geography,
  sqlc.arg(accuracy_m)::real,
  sqlc.arg(recorded_at)::timestamptz
)
on conflict (user_id) do update
set location = excluded.location,
    accuracy_m = excluded.accuracy_m,
    recorded_at = excluded.recorded_at;
