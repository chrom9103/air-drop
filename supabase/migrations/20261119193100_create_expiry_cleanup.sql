-- DB-09: 期限切れの削除

-- 削除待ちのファイル（Storage上のパス。バケット名を含まない）
create table public.storage_cleanup (
  id bigint generated always as identity primary key,
  path text not null,
  enqueued_at timestamptz not null default now()
);

-- RLSを有効にするだけで、ポリシーは作らない（＝クライアントからは読み書きできない）
alter table public.storage_cleanup enable row level security;

-- drops の行を消すとき、画像と音声のパスを削除待ちに入れる
create function public.enqueue_storage_cleanup() returns trigger
language plpgsql
set search_path = ''
as $$
begin
  insert into public.storage_cleanup (path)
  select p from unnest(array[old.image_path, old.audio_path]) as p
  where p is not null;
  return old;
end $$;

create trigger drops_enqueue_cleanup
after delete on public.drops
for each row execute function public.enqueue_storage_cleanup();

-- 5分ごとに期限切れを削除する（drop_markers、catches、o2_events、reportsは連鎖で消える）
select cron.schedule('expire-drops', '*/5 * * * *',
  $$delete from public.drops where expires_at <= now()$$);