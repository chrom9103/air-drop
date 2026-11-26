-- O2 を送る（API-05、docs/db.md §4.3）。internal/drop/o2.go が使う
-- PostGIS の関数は extensions スキーマにあるので、スキーマを付けて書く。
-- sqlc は PostGIS の関数の型を知らないので、引数と戻り値にキャストを付ける。
-- 投稿者の ID（author_id）と正確な位置（location）は、列として返さない（レスポンスに含めないため）。
-- 時刻は、どれも Go から渡す（トランザクションの中では now() が変わらないため。drop_read.sql と同じ）。

-- name: LockTank :one
-- 送る人の O2 のタンク（最後に送った時刻）を読み、行をロックする。満タンかどうかは Go で計算する（profile.TankRefill）。
-- 同じ利用者が同時に送っても、後のリクエストは先のコミットを待ってから読むので、1回だけ送れる。
-- 位置の確認（LockProfileForLocation）も同じ行を for update するが、同じトランザクションなので重なっても待たない。
select o2_last_used_at
from public.profiles
where id = sqlc.arg(user_id)
for update;

-- name: GetO2TargetDrop :one
-- O2 を送れる Drop（拾った他人の Drop か、自分の Drop）の寿命と、今の位置から送れる範囲にあるかを返す。
-- 行がなければ、拾っていない他人の Drop・寿命が尽きた・非表示・存在しない（区別しない。GetReadableDrop と同じ条件）。
-- 範囲は、正確な位置（location）との距離が 25m ＋ 誤差 以内か（docs/db.md §4.1 の 4。GetCatchableDrop と同じ）。
-- for update で行をロックし、寿命を延ばすまでの間に、ほかの O2 や期限切れの削除（pg_cron）と競合しないようにする。
select
  d.expires_at,
  extensions.st_dwithin(
    d.location,
    extensions.st_setsrid(extensions.st_makepoint(sqlc.arg(lng)::float8, sqlc.arg(lat)::float8), 4326)::extensions.geography,
    25 + sqlc.arg(accuracy_m)::float8
  )::bool as in_range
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
  )
for update of d;

-- name: ExtendDropByO2 :one
-- 寿命を 3 時間延ばす。残り寿命が 7 日を超える分は切り捨てる（docs/requirements.md）。
-- 延びた秒数（added_seconds）は、切り捨てたときは 10800 未満になる。
-- すでに残り 7 日を超えている Drop でも寿命を縮めないよう、greatest で元の寿命を下限にする
-- （o2_events.added_seconds の check (between 0 and 10800) も守る）。
-- drop_markers の expires_at は、drops のトリガーが更新する。
with target as (
  select cur.id, cur.expires_at as old_expires_at
  from public.drops cur
  where cur.id = sqlc.arg(drop_id)
)
update public.drops d
set expires_at = greatest(
  t.old_expires_at,
  least(t.old_expires_at + interval '3 hours', sqlc.arg(now)::timestamptz + interval '7 days')
)
from target t
where d.id = t.id
returning
  d.expires_at,
  extract(epoch from d.expires_at - t.old_expires_at)::int as added_seconds;

-- name: UseTank :exec
-- タンクを空にする（最後に送った時刻を今にする）。
update public.profiles
set o2_last_used_at = sqlc.arg(now)::timestamptz
where id = sqlc.arg(user_id);

-- name: InsertO2Event :exec
-- O2 を送った記録を書く。回数は誰にも見せない（docs/requirements.md）。
insert into public.o2_events (user_id, drop_id, added_seconds, sent_at)
values (sqlc.arg(user_id), sqlc.arg(drop_id), sqlc.arg(added_seconds), sqlc.arg(now)::timestamptz);
