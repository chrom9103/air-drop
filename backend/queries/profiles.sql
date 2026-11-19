-- name: GetProfile :one
select id, role, nickname, o2_last_used_at, guidelines_agreed_at, suspended_at, created_at
from public.profiles
where id = $1;

-- name: EnsureProfile :exec
-- 認証に成功した利用者の行がなければ作る。すでにあれば何もしない。
insert into public.profiles (id)
values ($1)
on conflict (id) do nothing;

-- name: AgreeGuidelines :one
-- ガイドラインに同意した時刻を入れ、その行を返す。すでに同意していれば、最初に同意した時刻のままにする。
update public.profiles
set guidelines_agreed_at = coalesce(guidelines_agreed_at, now())
where id = $1
returning id, role, nickname, o2_last_used_at, guidelines_agreed_at, suspended_at, created_at;

-- name: UpdateNickname :one
-- ニックネームを変え、その行を返す。過去の Drop の表示名（drops.display_name）は書き換えない。
update public.profiles
set nickname = $2
where id = $1
returning id, role, nickname, o2_last_used_at, guidelines_agreed_at, suspended_at, created_at;
