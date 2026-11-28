-- 管理用 API（API-09、docs/api/v1/admin.md）。internal/admin/admin.go が使う
-- 投稿者の ID（author_id）と正確な位置（location）は、管理者に返すものでも列として返さない。

-- name: ListReports :many
-- 通報と、通報された Drop を、通報された時刻の新しい順に返す（同じ時刻なら ID の大きい順）。件数の上限は設けない。
-- status が NULL なら、すべての状態（open・dismissed・actioned）を返す。
-- report_count は、その Drop への未対応（open）の通報を、通報した人の数で数える
-- （自動で非表示にするしきい値と同じ数え方。reports.sql の CountOpenReporters）。
-- 寿命が尽きて定期の削除を待っている Drop への通報も返す（管理者が対応できるように）。
-- 読むだけなので、トランザクションと行のロックは要らない。
select
  r.id,
  r.reason,
  r.detail,
  r.created_at,
  d.id as drop_id,
  d.display_name,
  d.body_text,
  d.image_path,
  d.audio_path,
  d.status as drop_status,
  (
    select count(distinct o.reporter_id)
    from public.reports o
    where o.drop_id = d.id
      and o.status = 'open'
  )::int as report_count
from public.reports r
join public.drops d on d.id = r.drop_id
where sqlc.narg(status)::text is null
   or r.status = sqlc.narg(status)::text
order by r.created_at desc, r.id desc;

-- 通報に対応する（POST /v1/admin/reports/{id}/resolve）。internal/admin/admin.go の resolveReport が、
-- 1つのトランザクションの中で GetReportDropID → LockDropForResolve → LockReportForResolve の順に呼んでから書き換える。
-- Drop の行を通報の行より先にロックするのは、通報（reports.sql の LockReportableDrop → InsertReport）と順番をそろえ、
-- デッドロックを避けるため。時刻は Go から渡す。

-- name: GetReportDropID :one
-- 通報された Drop の ID を返す。行がなければ、存在しない通報（404）。ロックはしない（次に Drop の行を先にロックするため）。
select drop_id
from public.reports
where id = sqlc.arg(report_id);

-- name: LockDropForResolve :one
-- Drop の行を for update でロックし、状態を返す。寿命が残っているかは、表示に戻すとき（RestoreHiddenDrop）に確かめる。
-- 通報と同時に hide されたとき、通報はこのロックを待ってから非表示の Drop として 404 になるので、非表示の Drop に未対応の通報が残らない。
select status
from public.drops
where id = sqlc.arg(drop_id)
for update;

-- name: LockReportForResolve :one
-- 通報の行を for update でロックし、状態を返す。2人の管理者が同時に対応しても、後の人はここで対応済みを見る（409）。
select status
from public.reports
where id = sqlc.arg(report_id)
for update;

-- name: HideDropByAdmin :exec
-- Drop を非表示にする。すでに非表示なら、hidden_at は最初の時刻のまま残す。地図の光の粒は、トリガーが消す（DB-05）。
update public.drops
set status = 'hidden',
    hidden_at = case when status = 'active' then sqlc.arg(now)::timestamptz else hidden_at end
where id = sqlc.arg(drop_id);

-- name: RestoreHiddenDrop :exec
-- 非表示の Drop を、寿命が残っていれば表示に戻す。寿命（expires_at）は延ばさない。過ぎていれば何もしない（定期の削除で消える）。
-- 光の粒は、トリガーが作り直す（DB-13）。
update public.drops
set status = 'active',
    hidden_at = null
where id = sqlc.arg(drop_id)
  and status = 'hidden'
  and expires_at > sqlc.arg(now)::timestamptz;

-- name: ResolveOpenReportsOfDrop :exec
-- Drop への未対応（open）の通報をまとめて、状態 status（actioned・dismissed）にし、対応した管理者と時刻を記録する。
-- 対応済みの通報は変えない（reviewed_by・reviewed_at も最初の対応のまま）。
update public.reports
set status = sqlc.arg(status),
    reviewed_by = sqlc.arg(reviewed_by),
    reviewed_at = sqlc.arg(now)::timestamptz
where drop_id = sqlc.arg(drop_id)
  and status = 'open';

-- name: DismissReport :exec
-- 1件の通報を問題なし（dismissed）にし、対応した管理者と時刻を記録する。未対応かは LockReportForResolve で確かめておく。
update public.reports
set status = 'dismissed',
    reviewed_by = sqlc.arg(reviewed_by),
    reviewed_at = sqlc.arg(now)::timestamptz
where id = sqlc.arg(report_id)
  and status = 'open';

-- name: DeleteDropByAdmin :execrows
-- 管理者として Drop を消す（DELETE /v1/admin/drops/{id}）。状態（非表示）や寿命にかかわらず消す。消した行数を返す（0 なら 404）。
-- drops の行を消すと、drop_markers・catches・o2_events・reports は連鎖で消え、画像・音声のパスは
-- トリガー（drops_enqueue_cleanup、DB-09）が storage_cleanup に入れる。Storage は呼ばない。
delete from public.drops
where id = sqlc.arg(drop_id);
