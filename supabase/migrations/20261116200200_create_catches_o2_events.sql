-- DB-06: 拾った記録（D2の元）と、O2を送った記録

-- 拾った記録。同じDropを何度拾っても1件だけ
-- Dropが削除されると連鎖で消えるので、D2からも自動で消える
create table public.catches (
  user_id uuid not null references public.profiles (id) on delete cascade,
  drop_id uuid not null references public.drops (id) on delete cascade,
  caught_at timestamptz not null default now(),
  primary key (user_id, drop_id)
);

-- Dropの削除で連鎖削除するときに使う（user_id は主キーのインデックスで足りる）
create index catches_drop_id_idx on public.catches (drop_id);

-- RLSを有効にするだけで、ポリシーは作らない（＝クライアントからは読めない）。Realtimeでも配信しない
alter table public.catches enable row level security;

-- O2を送った記録。画面には使わず、不正の調査や利用状況の分析のために残す
-- 同じDropに何度送ってもよいので、一意制約は付けない
create table public.o2_events (
  id bigint generated always as identity primary key,
  user_id uuid not null references public.profiles (id) on delete cascade,
  drop_id uuid not null references public.drops (id) on delete cascade,
  -- 実際に延びた秒数。+3時間（10800秒）が上限で、残り7日の上限で切り捨てたときは少なくなる
  added_seconds integer not null check (added_seconds between 0 and 10800),
  sent_at timestamptz not null default now()
);

-- 利用者・Dropの削除で連鎖削除するときに使う
create index o2_events_user_id_idx on public.o2_events (user_id);
create index o2_events_drop_id_idx on public.o2_events (drop_id);

-- RLSを有効にするだけで、ポリシーは作らない（＝クライアントからは読めない）。Realtimeでも配信しない
alter table public.o2_events enable row level security;
