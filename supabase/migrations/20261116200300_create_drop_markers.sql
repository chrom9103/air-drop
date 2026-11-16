-- DB-05: 地図の光の粒。ぼかした位置と寿命だけを持ち、Realtimeで配信する
-- drops はクライアントから読めないので、公開してよい情報だけをこのテーブルに写す
-- 位置はRealtimeの配信を素直にするため、geography ではなく数値で持つ
create table public.drop_markers (
  drop_id uuid primary key references public.drops (id) on delete cascade,
  lat double precision not null, -- ぼかした位置（drops.display_location）の緯度
  lng double precision not null, -- ぼかした位置（drops.display_location）の経度
  expires_at timestamptz not null -- 光の粒の大きさを決めるために使う
);

-- drops の変更を drop_markers に写す
-- 投稿時に追加、O2で expires_at が変わったら更新、hidden になったら削除する
-- drops の削除（期限切れ・投稿者や運営による削除）は外部キーの連鎖削除で消える
-- security definer: drop_markers には書き込みのポリシーがないため、関数の所有者の権限で書き込む
-- search_path を空にして、名前はすべてスキーマ付きで書く（security definer の関数を安全にするため）
create function public.sync_drop_marker() returns trigger
language plpgsql
security definer
set search_path = ''
as $$
begin
  if tg_op = 'INSERT' and new.status = 'active' then
    insert into public.drop_markers (drop_id, lat, lng, expires_at)
    values (new.id,
            extensions.st_y(new.display_location::extensions.geometry),
            extensions.st_x(new.display_location::extensions.geometry),
            new.expires_at);
  elsif tg_op = 'UPDATE' then
    if new.status <> 'active' then
      delete from public.drop_markers where drop_id = new.id;
    elsif new.expires_at <> old.expires_at then
      update public.drop_markers set expires_at = new.expires_at where drop_id = new.id;
    end if;
  end if;
  return new;
end
$$;

create trigger drops_sync_marker
after insert or update on public.drops
for each row execute function public.sync_drop_marker();

-- ログイン済みの利用者に、寿命が残っている光の粒を全件見せる。書き込みのポリシーは作らない
alter table public.drop_markers enable row level security;

create policy markers_select on public.drop_markers
  for select to authenticated
  using (expires_at > now());

-- Realtimeで配信するのは drop_markers だけ
alter publication supabase_realtime add table public.drop_markers;
