create table public.drops (
  id uuid primary key default gen_random_uuid(),
  author_id uuid not null references public.profiles (id) on delete cascade,
  display_name text not null,
  location geography(Point, 4326) not null,
  display_location geography(Point, 4326) not null,
  body_text text check (char_length(body_text) <= 140),
  image_path text,
  audio_path text,
  audio_duration_ms integer check (audio_duration_ms <= 15000),
  status text not null default 'active' check (status in ('active', 'hidden')),
  hidden_at timestamptz,
  created_at timestamptz not null default now(),
  expires_at timestamptz not null default now() + interval '24 hours',
  -- 本文・画像・音声のうち、少なくとも1つは必要
  constraint drops_content_check
    check (body_text is not null or image_path is not null or audio_path is not null),
  -- 音声があるときは長さが必須
  constraint drops_audio_duration_check
    check (audio_path is null or audio_duration_ms is not null)
);

create index drops_location_gist on public.drops using gist (location);
create index drops_author_id_idx on public.drops (author_id);
create index drops_expires_at_idx on public.drops (expires_at);

-- RLSを有効にするだけで、ポリシーは作らない（＝クライアントからは読めない）
alter table public.drops enable row level security;