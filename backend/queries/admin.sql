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
