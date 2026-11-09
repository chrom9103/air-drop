create table public.profiles (
  id uuid primary key references auth.users (id) on delete cascade,
  role text not null default 'user' check (role in ('user', 'admin')),
  nickname text check (char_length(btrim(nickname)) between 1 and 16), -- 前後の空白を除いて1〜16文字
  o2_last_used_at timestamptz,
  guidelines_agreed_at timestamptz,
  suspended_at timestamptz,
  created_at timestamptz not null default now()
);

-- 本人の行だけ読める。書き込み用のポリシーは作らない
alter table public.profiles enable row level security;

create policy profiles_select_own on public.profiles
  for select to authenticated
  using (id = auth.uid());