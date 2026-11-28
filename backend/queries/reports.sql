-- 通報（API-08、docs/api/v1/drops.md の POST /v1/drops/{id}/reports）。internal/drop/report.go が使う
-- 1つのトランザクションの中で、LockReportableDrop → InsertReport → CountOpenReporters → HideReportedDrop の順に呼ぶ。
-- 時刻は Go から渡す（drop_read.sql と同じ）。

-- name: LockReportableDrop :one
-- 利用者が拾った（catches に行がある）、表示中で寿命が残る Drop の行を、for update でロックして ID を返す。
-- 行がなければ通報できない（拾っていない・存在しない・寿命が尽きた・非表示。区別せず 404）。
-- 自分の Drop は拾った記録を作らない（read.go）ので、ここで行がなく、通報できない。
-- 行をロックするのは、同時に通報されたときに、次の CountOpenReporters の数え漏れを防ぐため。
select d.id
from public.drops d
join public.catches c on c.drop_id = d.id and c.user_id = sqlc.arg(user_id)
where d.id = sqlc.arg(drop_id)
  and d.status = 'active'
  and d.expires_at > sqlc.arg(now)::timestamptz
for update of d;

-- name: InsertReport :execrows
-- 通報の行を入れる。status は既定の open。
-- 同じ人がすでに同じ Drop を通報していれば、一意制約（reports_drop_id_reporter_id_key）に当たるので何もせず、0 行を返す（409）。
-- 例外にせず行数で返すのは、トランザクションを中断させずに判定するため。
insert into public.reports (drop_id, reporter_id, reason, detail, created_at)
values (sqlc.arg(drop_id), sqlc.arg(reporter_id), sqlc.arg(reason), sqlc.narg(detail), sqlc.arg(now)::timestamptz)
on conflict on constraint reports_drop_id_reporter_id_key do nothing;

-- name: CountOpenReporters :one
-- Drop への未対応（status = 'open'）の通報を、通報した人の数で数える（DEC-07 の「異なる利用者から」）。
select count(distinct reporter_id)::int as reporters
from public.reports
where drop_id = sqlc.arg(drop_id)
  and status = 'open';

-- name: HideReportedDrop :exec
-- 通報が上限に達した Drop を非表示にし、非表示にした時刻を記録する。地図の光の粒（drop_markers）は、トリガーが消す（DB-05）。
update public.drops
set status = 'hidden',
    hidden_at = sqlc.arg(now)::timestamptz
where id = sqlc.arg(drop_id)
  and status = 'active';
