-- DB-07: 通報（B4）。運営が F1 で対応する
-- reason の選択肢は未決（DEC-07）のため、値の制約は付けない。決まったら Go 側と合わせて制約を足す
create table public.reports (
  id bigint generated always as identity primary key,
  drop_id uuid not null references public.drops (id) on delete cascade,
  reporter_id uuid not null references public.profiles (id) on delete cascade,
  reason text not null check (btrim(reason) <> ''),
  detail text check (char_length(detail) <= 500 and btrim(detail) <> ''), -- 任意の補足。NULL＝なし
  status text not null default 'open' check (status in ('open', 'dismissed', 'actioned')),
  -- 対応した運営メンバー。運営のアカウントを削除しても通報の記録は残す
  reviewed_by uuid references public.profiles (id) on delete set null,
  reviewed_at timestamptz,
  created_at timestamptz not null default now(),
  -- 同じ人が同じDropを何度も通報できないようにする
  constraint reports_drop_id_reporter_id_key unique (drop_id, reporter_id)
);

-- 通報した人のアカウント削除で連鎖削除するときに使う（drop_id は一意制約のインデックスで足りる）
create index reports_reporter_id_idx on public.reports (reporter_id);

-- RLSを有効にするだけで、ポリシーは作らない（＝クライアントからは読めない）。Realtimeでも配信しない
alter table public.reports enable row level security;
