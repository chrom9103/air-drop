-- DB-08: 直前の位置（偽装の検知用）
-- 置く・拾う・O2を送るときに、前回の位置と時刻から移動速度を計算し、不自然に速ければ断る（BE-08）
-- 1人1行だけで履歴は残さない（行動の追跡に使われないようにするため）。更新は upsert で行う
create table public.user_last_positions (
  user_id uuid primary key references public.profiles (id) on delete cascade,
  location geography(Point, 4326) not null,
  accuracy_m real not null check (accuracy_m >= 0), -- そのときの位置の誤差（m）
  recorded_at timestamptz not null default now()
);

-- RLSを有効にするだけで、ポリシーは作らない（＝クライアントからは読めない）。Realtimeでも配信しない
alter table public.user_last_positions enable row level security;
