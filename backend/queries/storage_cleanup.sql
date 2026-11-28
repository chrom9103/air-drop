-- ファイル掃除（API-11、docs/api/v1/internal.md の POST /internal/storage-cleanup）。internal/cleanup/cleanup.go が使う
-- ListStorageCleanup で読んだファイルを Storage から消してから、DeleteStorageCleanup でその行を消す。
-- 途中で失敗しても行が残り、次の回にやり直せる（Storage は、もうないファイルをエラーにしない）。

-- name: ListStorageCleanup :many
-- 削除待ちのファイルを、入った順（古い順）に最大 max_rows 件返す。残りは次の回に消す。
-- 同時に2回呼ばれても、同じファイルを2度消すだけで害はないので、行はロックしない。
select id, path
from public.storage_cleanup
order by enqueued_at, id
limit sqlc.arg(max_rows);

-- name: DeleteStorageCleanup :exec
-- Storage から消したファイルの行を消す。読んだ後に同じパスが入り直した行は、ID が違うので残す（次の回に消す）。
delete from public.storage_cleanup
where id = any(sqlc.arg(ids)::bigint[]);
