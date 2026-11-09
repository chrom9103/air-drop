-- キャンパスの範囲（DB-03）
-- 置く・拾う・O2を送る前に、利用者の位置がこの範囲内かを ST_Covers で確認する
--キャンパスの形を保存する表を作り、誰が読めるかを決める
create table public.campus (--テーブルを作成する
  id smallint primary key check (id = 1),  -- 1行だけ登録する
  name text not null,
  boundary extensions.geography(MultiPolygon, 4326) not null
);

-- 範囲の判定を速くするための空間インデックス
create index campus_boundary_idx on public.campus using gist (boundary);

-- ログイン済みの利用者は、境界の表示用に全件読める。書き込みのポリシーは作らない
alter table public.campus enable row level security;

create policy campus_select_all on public.campus
  for select to authenticated
  using (true);